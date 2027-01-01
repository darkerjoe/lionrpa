// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: ops/mediaarchive
// +----------------------------------------------------------------------
// Package mediaarchive archives remote media referenced by canonical
// datasets into a content-addressed directory under the dataset store.
package mediaarchive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// ManifestVersion identifies the archive manifest format.
	ManifestVersion = "lionrpa.media-archive/v1"
	// DefaultMaxBytes is the per-file download limit.
	DefaultMaxBytes int64 = 512 << 20
	// DefaultRequestTimeout bounds one download.
	DefaultRequestTimeout = 2 * time.Minute
)

// Options configures one archive run.
type Options struct {
	StoreRoot      string
	Datasets       []string
	DryRun         bool
	Refresh        bool
	Limit          int
	MaxBytes       int64
	RequestTimeout time.Duration
	AllowPrivate   bool
	Prune          bool
}

// Report summarizes one archive run.
type Report struct {
	ScannedDatasets   int
	ScannedItems      int
	MediaReferences   int
	UniqueURLs        int
	Archived          int
	Reused            int
	WouldArchive      int
	WouldReuse        int
	Skipped           int
	Failed            int
	Bytes             int64
	DryRun            bool
	PrunedEntries     int
	PrunedFiles       int
	WouldPruneEntries int
	WouldPruneFiles   int
	Errors            []string
}

// Object describes one archived URL.
type Object struct {
	URL          string    `json:"url"`
	SHA256       string    `json:"sha256"`
	Path         string    `json:"path"`
	Size         int64     `json:"size"`
	ContentType  string    `json:"content_type"`
	FetchedAt    time.Time `json:"fetched_at"`
	ReferencedBy []string  `json:"referenced_by,omitempty"`
}

// Failure records a URL that could not be archived.
type Failure struct {
	URL         string    `json:"url"`
	Error       string    `json:"error"`
	AttemptedAt time.Time `json:"attempted_at"`
}

// Manifest is the persisted archive index.
type Manifest struct {
	Version   string             `json:"version"`
	UpdatedAt time.Time          `json:"updated_at"`
	Objects   map[string]Object  `json:"objects"`
	Failures  map[string]Failure `json:"failures,omitempty"`
}

type archiveRecord struct {
	Dataset string         `json:"dataset"`
	ID      string         `json:"id"`
	Item    map[string]any `json:"item"`
}

// Run scans canonical datasets and archives referenced media URLs.
func Run(ctx context.Context, opts Options) (Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(opts.StoreRoot) == "" {
		return Report{}, errors.New("mediaarchive: store root is required")
	}
	storeRoot, err := filepath.Abs(opts.StoreRoot)
	if err != nil {
		return Report{}, fmt.Errorf("mediaarchive: resolve store root: %w", err)
	}
	if info, err := os.Stat(storeRoot); err != nil || !info.IsDir() {
		return Report{}, errors.New("mediaarchive: store root is not a directory")
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	if opts.RequestTimeout <= 0 {
		opts.RequestTimeout = DefaultRequestTimeout
	}
	if opts.Limit < 0 {
		return Report{}, errors.New("mediaarchive: limit must not be negative")
	}
	if opts.Prune && len(opts.Datasets) > 0 {
		return Report{}, errors.New("mediaarchive: prune requires a full store scan")
	}
	if opts.Prune && opts.Refresh {
		return Report{}, errors.New("mediaarchive: prune cannot be combined with refresh")
	}
	if opts.Prune && opts.Limit > 0 {
		return Report{}, errors.New("mediaarchive: prune cannot be combined with limit")
	}
	mediaRoot := filepath.Join(storeRoot, ".media")
	manifestPath := filepath.Join(mediaRoot, "manifest.json")
	manifest, err := loadManifest(manifestPath)
	if err != nil {
		return Report{}, err
	}
	refs, report, err := scanStore(storeRoot, opts.Datasets)
	if err != nil {
		return report, err
	}
	if opts.Prune && report.ScannedDatasets == 0 {
		return report, errors.New("mediaarchive: prune refuses an empty canonical store")
	}
	report.DryRun = opts.DryRun
	urls := make([]string, 0, len(refs))
	for rawURL := range refs {
		urls = append(urls, rawURL)
	}
	sort.Strings(urls)
	report.UniqueURLs = len(urls)
	if opts.Prune {
		if opts.DryRun {
			_, entries, files, pruneErr := pruneArchive(manifest, refs, mediaRoot, true)
			if pruneErr != nil {
				return report, pruneErr
			}
			report.WouldPruneEntries = entries
			report.WouldPruneFiles = files
			return report, nil
		}
		pruned, entries, files, pruneErr := pruneArchive(manifest, refs, mediaRoot, false)
		if pruneErr != nil {
			return report, pruneErr
		}
		manifest = pruned
		report.PrunedEntries = entries
		report.PrunedFiles = files
		manifest.Version = ManifestVersion
		manifest.UpdatedAt = time.Now().UTC()
		if err := writeManifest(manifestPath, manifest); err != nil {
			return report, err
		}
		return report, nil
	}
	if opts.DryRun {
		for _, rawURL := range urls {
			if opts.Limit > 0 && report.WouldArchive+report.WouldReuse >= opts.Limit {
				report.Skipped++
				continue
			}
			if object, ok := manifest.Objects[rawURL]; ok && !opts.Refresh {
				if fileExists(filepath.Join(mediaRoot, filepath.FromSlash(object.Path))) {
					report.WouldReuse++
					continue
				}
			}
			report.WouldArchive++
		}
		return report, nil
	}
	client := newHTTPClient(opts.RequestTimeout, opts.AllowPrivate)
	if err := ensureDir(mediaRoot); err != nil {
		return report, err
	}
	if err := ensureDir(filepath.Join(mediaRoot, "objects")); err != nil {
		return report, err
	}
	processed := 0
	for _, rawURL := range urls {
		if opts.Limit > 0 && processed >= opts.Limit {
			report.Skipped++
			continue
		}
		processed++
		if object, ok := manifest.Objects[rawURL]; ok && !opts.Refresh {
			if fileExists(filepath.Join(mediaRoot, filepath.FromSlash(object.Path))) {
				object.ReferencedBy = referenceList(refs[rawURL])
				manifest.Objects[rawURL] = object
				report.Reused++
				continue
			}
		}
		object, downloadErr := archiveURL(ctx, client, rawURL, mediaRoot, opts.MaxBytes)
		if downloadErr != nil {
			report.Failed++
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %v", rawURL, downloadErr))
			manifest.Failures[rawURL] = Failure{
				URL: rawURL, Error: downloadErr.Error(), AttemptedAt: time.Now().UTC(),
			}
			continue
		}
		object.ReferencedBy = referenceList(refs[rawURL])
		manifest.Objects[rawURL] = object
		delete(manifest.Failures, rawURL)
		report.Archived++
		report.Bytes += object.Size
	}
	manifest.Version = ManifestVersion
	manifest.UpdatedAt = time.Now().UTC()
	if err := writeManifest(manifestPath, manifest); err != nil {
		return report, err
	}
	return report, nil
}

func pruneArchive(manifest Manifest, refs map[string]map[string]bool, mediaRoot string, dryRun bool) (Manifest, int, int, error) {
	entries := 0
	for rawURL := range manifest.Objects {
		if refs[rawURL] == nil {
			delete(manifest.Objects, rawURL)
			entries++
		}
	}
	for rawURL := range manifest.Failures {
		if refs[rawURL] == nil {
			delete(manifest.Failures, rawURL)
			entries++
		}
	}
	referenced := make(map[string]bool, len(manifest.Objects))
	for _, object := range manifest.Objects {
		referenced[filepath.FromSlash(object.Path)] = true
	}
	files := 0
	objectsDir := filepath.Join(mediaRoot, "objects")
	err := filepath.Walk(objectsDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if info.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(mediaRoot, path)
		if err != nil {
			return err
		}
		if referenced[relative] {
			return nil
		}
		files++
		if dryRun {
			return nil
		}
		return os.Remove(path)
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return manifest, entries, files, err
	}
	return manifest, entries, files, nil
}

func scanStore(storeRoot string, filters []string) (map[string]map[string]bool, Report, error) {
	allowed := make(map[string]bool)
	for _, name := range filters {
		name = strings.TrimSpace(name)
		if name != "" {
			allowed[name] = true
		}
	}
	entries, err := os.ReadDir(storeRoot)
	if err != nil {
		return nil, Report{}, fmt.Errorf("mediaarchive: read store root: %w", err)
	}
	refs := make(map[string]map[string]bool)
	var report Report
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		datasetName := entry.Name()
		if len(allowed) > 0 && !allowed[datasetName] {
			continue
		}
		report.ScannedDatasets++
		files, err := os.ReadDir(filepath.Join(storeRoot, datasetName))
		if err != nil {
			return refs, report, fmt.Errorf("mediaarchive: read dataset %s: %w", datasetName, err)
		}
		for _, file := range files {
			if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(storeRoot, datasetName, file.Name()))
			if err != nil {
				report.Errors = append(report.Errors, fmt.Sprintf("%s/%s: %v", datasetName, file.Name(), err))
				continue
			}
			var record archiveRecord
			if err := json.Unmarshal(raw, &record); err != nil {
				report.Errors = append(report.Errors, fmt.Sprintf("%s/%s: decode: %v", datasetName, file.Name(), err))
				continue
			}
			if record.Item == nil {
				continue
			}
			report.ScannedItems++
			itemID := strings.TrimSpace(record.ID)
			if itemID == "" {
				if value, ok := record.Item["id"].(string); ok {
					itemID = strings.TrimSpace(value)
				}
			}
			ref := datasetName + ":" + itemID
			collectMediaURLs(record.Item, nil, ref, refs)
		}
	}
	report.MediaReferences = 0
	for _, sourceRefs := range refs {
		report.MediaReferences += len(sourceRefs)
	}
	return refs, report, nil
}

func collectMediaURLs(value any, path []string, ref string, refs map[string]map[string]bool) {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			switch {
			case key == "cover_url" || key == "avatar_url" || key == "image_url" || key == "merchant_logo" || key == "logo":
				if raw, ok := child.(string); ok {
					addMediaURL(refs, raw, ref)
				}
			case key == "url" && (containsPath(path, "video") || containsPath(path, "images")):
				if raw, ok := child.(string); ok {
					addMediaURL(refs, raw, ref)
				}
			case key == "backup_urls" && containsPath(path, "video"):
				if values, ok := child.([]any); ok {
					for _, item := range values {
						if raw, ok := item.(string); ok {
							addMediaURL(refs, raw, ref)
						}
					}
				}
			}
			collectMediaURLs(child, append(path, key), ref, refs)
		}
	case []any:
		for _, child := range typed {
			collectMediaURLs(child, path, ref, refs)
		}
	}
}

func addMediaURL(refs map[string]map[string]bool, raw, ref string) {
	raw = strings.TrimSpace(raw)
	if !isHTTPURL(raw) {
		return
	}
	if refs[raw] == nil {
		refs[raw] = make(map[string]bool)
	}
	refs[raw][ref] = true
}

func containsPath(path []string, key string) bool {
	for _, part := range path {
		if part == key {
			return true
		}
	}
	return false
}

func isHTTPURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

func referenceList(refs map[string]bool) []string {
	result := make([]string, 0, len(refs))
	for ref := range refs {
		result = append(result, ref)
	}
	sort.Strings(result)
	return result
}

// ReadManifest reads an archive manifest. A missing manifest yields an empty
// manifest with the current version.
func ReadManifest(path string) (Manifest, error) {
	return loadManifest(path)
}

func loadManifest(path string) (Manifest, error) {
	manifest := Manifest{
		Version:  ManifestVersion,
		Objects:  make(map[string]Object),
		Failures: make(map[string]Failure),
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return manifest, nil
		}
		return Manifest{}, fmt.Errorf("mediaarchive: read manifest: %w", err)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return manifest, nil
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("mediaarchive: decode manifest: %w", err)
	}
	if manifest.Objects == nil {
		manifest.Objects = make(map[string]Object)
	}
	if manifest.Failures == nil {
		manifest.Failures = make(map[string]Failure)
	}
	if manifest.Version != ManifestVersion {
		return Manifest{}, fmt.Errorf("mediaarchive: unsupported manifest version %q", manifest.Version)
	}
	return manifest, nil
}

func writeManifest(path string, manifest Manifest) error {
	if manifest.Objects == nil {
		manifest.Objects = make(map[string]Object)
	}
	if manifest.Failures == nil {
		manifest.Failures = make(map[string]Failure)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("mediaarchive: encode manifest: %w", err)
	}
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".manifest-*.tmp")
	if err != nil {
		return fmt.Errorf("mediaarchive: create manifest temp: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("mediaarchive: write manifest: %w", err)
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempName, path); err != nil {
		return fmt.Errorf("mediaarchive: replace manifest: %w", err)
	}
	return nil
}

func archiveURL(ctx context.Context, client *http.Client, rawURL, mediaRoot string, maxBytes int64) (Object, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return Object{}, errors.New("invalid http(s) URL")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Object{}, err
	}
	request.Header.Set("User-Agent", "LionRPA-MediaArchive/1.0")
	response, err := client.Do(request)
	if err != nil {
		return Object{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return Object{}, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	contentType := strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0])
	if strings.EqualFold(contentType, "text/html") {
		return Object{}, errors.New("refusing to archive text/html")
	}
	if response.ContentLength > maxBytes {
		return Object{}, fmt.Errorf("content length %d exceeds %d", response.ContentLength, maxBytes)
	}
	tempDir := filepath.Join(mediaRoot, "tmp")
	if err := ensureDir(tempDir); err != nil {
		return Object{}, err
	}
	temp, err := os.CreateTemp(tempDir, "media-*.tmp")
	if err != nil {
		return Object{}, err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	hash := sha256.New()
	limited := io.LimitReader(response.Body, maxBytes+1)
	size, err := io.Copy(io.MultiWriter(temp, hash), limited)
	if err != nil {
		_ = temp.Close()
		return Object{}, err
	}
	if size > maxBytes {
		_ = temp.Close()
		return Object{}, fmt.Errorf("download exceeds %d bytes", maxBytes)
	}
	if err := temp.Close(); err != nil {
		return Object{}, err
	}
	if contentType == "" {
		contentType = detectContentType(tempName)
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	extension := extensionFor(contentType, parsed.Path)
	relativePath := filepath.ToSlash(filepath.Join("objects", digest+extension))
	finalPath := filepath.Join(mediaRoot, filepath.FromSlash(relativePath))
	if fileExists(finalPath) {
		if err := os.Remove(tempName); err != nil {
			return Object{}, err
		}
	} else if err := os.Rename(tempName, finalPath); err != nil {
		return Object{}, err
	}
	return Object{
		URL: rawURL, SHA256: digest, Path: relativePath, Size: size,
		ContentType: contentType, FetchedAt: time.Now().UTC(),
	}, nil
}

func detectContentType(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	buffer := make([]byte, 512)
	n, _ := file.Read(buffer)
	return http.DetectContentType(buffer[:n])
}

func extensionFor(contentType, urlPath string) string {
	switch {
	case strings.HasPrefix(contentType, "image/jpeg"), strings.HasPrefix(contentType, "image/jpg"), strings.HasPrefix(contentType, "image/pjpeg"):
		return ".jpg"
	case strings.HasPrefix(contentType, "image/png"):
		return ".png"
	case strings.HasPrefix(contentType, "image/webp"):
		return ".webp"
	case strings.HasPrefix(contentType, "image/gif"):
		return ".gif"
	case strings.HasPrefix(contentType, "image/avif"):
		return ".avif"
	case strings.HasPrefix(contentType, "video/mp4"):
		return ".mp4"
	case strings.HasPrefix(contentType, "video/webm"):
		return ".webm"
	case strings.HasPrefix(contentType, "video/quicktime"):
		return ".mov"
	}
	extension := strings.ToLower(filepath.Ext(urlPath))
	switch extension {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".mp4", ".webm", ".mov":
		if extension == ".jpeg" {
			return ".jpg"
		}
		return extension
	}
	return ".bin"
}

func newHTTPClient(timeout time.Duration, allowPrivate bool) *http.Client {
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           safeDialContext(dialer, allowPrivate),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          8,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

func safeDialContext(dialer *net.Dialer, allowPrivate bool) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if allowPrivate {
			return dialer.DialContext(ctx, network, address)
		}
		addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		var lastErr error
		for _, candidate := range addresses {
			if !isPublicIP(candidate.IP) {
				continue
			}
			connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(candidate.IP.String(), port))
			if err == nil {
				return connection, nil
			}
			lastErr = err
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("refusing to connect to non-public address for %s", host)
	}
}

func isPublicIP(ip net.IP) bool {
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return false
	}
	return true
}

func ensureDir(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return fmt.Errorf("mediaarchive: create %s: %w", path, err)
	}
	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
