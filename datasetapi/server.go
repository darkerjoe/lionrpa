// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: datasetapi/server
// +----------------------------------------------------------------------
// Package datasetapi serves canonical datasets from the dataset store.
package datasetapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/darkerjoe/lionrpa/dataset"
	"github.com/darkerjoe/lionrpa/netutil"
	"github.com/darkerjoe/lionrpa/ops/mediaarchive"
)

// ConsumerCredential binds one service token to a consumer ID.
type ConsumerCredential struct {
	ID    string
	Token string
}

// Options configures the canonical dataset HTTP API.
type Options struct {
	Store              *dataset.FileStore
	Consumers          []ConsumerCredential
	Logger             *slog.Logger
	AuditPath          string
	RateLimitPerMinute int
	TrustedProxies     []string
	MediaRoot          string
}

// Server serves canonical dataset queries.
type Server struct {
	store          *dataset.FileStore
	credentials    map[[32]byte]string
	logger         *slog.Logger
	limiter        *rateLimiter
	audit          *auditLog
	trustedProxies netutil.TrustedProxies
	mediaRoot      string
}

// New creates a dataset API server.
func New(opts Options) (*Server, error) {
	if opts.Store == nil {
		return nil, errors.New("datasetapi: store is required")
	}
	if len(opts.Consumers) == 0 {
		return nil, errors.New("datasetapi: at least one consumer is required")
	}
	if opts.RateLimitPerMinute < 0 {
		return nil, errors.New("datasetapi: rate limit must not be negative")
	}
	trustedProxies, err := netutil.ParseTrustedProxies(opts.TrustedProxies)
	if err != nil {
		return nil, fmt.Errorf("datasetapi: trusted proxies: %w", err)
	}
	credentials := make(map[[32]byte]string, len(opts.Consumers))
	for _, consumer := range opts.Consumers {
		id := strings.TrimSpace(consumer.ID)
		token := strings.TrimSpace(consumer.Token)
		if id == "" || token == "" {
			return nil, errors.New("datasetapi: each consumer requires id and token")
		}
		credentials[sha256.Sum256([]byte(token))] = id
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	audit, err := openAuditLog(opts.AuditPath)
	if err != nil {
		return nil, fmt.Errorf("datasetapi: open audit log: %w", err)
	}
	return &Server{
		store:          opts.Store,
		credentials:    credentials,
		logger:         opts.Logger,
		limiter:        newRateLimiter(opts.RateLimitPerMinute),
		audit:          audit,
		trustedProxies: trustedProxies,
		mediaRoot:      strings.TrimSpace(opts.MediaRoot),
	}, nil
}

// Close releases the audit log.
func (s *Server) Close() error {
	if s == nil || s.audit == nil {
		return nil
	}
	return s.audit.Close()
}

// Handler returns the HTTP handler. Data endpoints use Bearer
// authentication, per-consumer rate limiting, and optional audit logging.
func (s *Server) Handler() http.Handler {
	data := http.NewServeMux()
	data.HandleFunc("GET /datasets", s.handleDatasets)
	data.HandleFunc("GET /datasets/{dataset}", s.handleDataset)
	data.HandleFunc("GET /datasets/{dataset}/{id}", s.handleItem)
	data.HandleFunc("GET /media", s.handleMediaManifest)
	data.HandleFunc("GET /media/lookup", s.handleMediaLookup)
	data.HandleFunc("GET /media/{sha256}", s.handleMediaObject)
	protected := s.authenticate(s.withAudit(s.rateLimit(data)))
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	root.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.store.Ping(r.Context()); err != nil {
			s.logger.Warn("dataset api readiness check failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status": "not_ready", "error": "dataset store unavailable",
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
	})
	root.Handle("/", protected)
	return root
}

func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		const prefix = "Bearer "
		if !strings.HasPrefix(header, prefix) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
		if token == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		consumer, ok := s.credentials[sha256.Sum256([]byte(token))]
		if !ok || consumer == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r.WithContext(withConsumer(r.Context(), consumer)))
	})
}

func (s *Server) handleDatasets(w http.ResponseWriter, r *http.Request) {
	names := r.URL.Query()["name"]
	if len(names) == 0 {
		s.writeCatalog(w)
		return
	}
	limit, offset, ok := queryWindow(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid limit or offset")
		return
	}
	envelope, status, err := s.query(r.Context(), names, limit, offset)
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, envelope)
}

func (s *Server) handleDataset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("dataset")
	limit, offset, ok := queryWindow(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid limit or offset")
		return
	}
	envelope, status, err := s.query(r.Context(), []string{name}, limit, offset)
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, envelope)
}

func (s *Server) handleItem(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("dataset")
	id := r.PathValue("id")
	ds, err := s.store.GetDataset(r.Context(), name, id)
	if err != nil {
		if errors.Is(err, dataset.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	workflows, _ := s.store.SourceWorkflows(r.Context(), name)
	writeJSON(w, http.StatusOK, dataset.Envelope{
		Contract:    dataset.ContractVersion,
		CollectedAt: time.Now().UTC(),
		Source:      dataset.Source{Mode: "canonical", Workflows: workflows},
		Datasets:    []dataset.Dataset{ds},
	})
}

func (s *Server) loadMediaManifest() (mediaarchive.Manifest, error) {
	if s.mediaRoot == "" {
		return mediaarchive.Manifest{}, errors.New("media archive is not configured")
	}
	return mediaarchive.ReadManifest(filepath.Join(s.mediaRoot, "manifest.json"))
}

func (s *Server) handleMediaManifest(w http.ResponseWriter, _ *http.Request) {
	manifest, err := s.loadMediaManifest()
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, manifest)
}

func (s *Server) handleMediaLookup(w http.ResponseWriter, r *http.Request) {
	rawURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if rawURL == "" {
		writeError(w, http.StatusBadRequest, "url is required")
		return
	}
	manifest, err := s.loadMediaManifest()
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	object, ok := manifest.Objects[rawURL]
	if !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	writeJSON(w, http.StatusOK, object)
}

func (s *Server) handleMediaObject(w http.ResponseWriter, r *http.Request) {
	digest := strings.ToLower(strings.TrimSpace(r.PathValue("sha256")))
	if len(digest) != 64 {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	if _, err := hex.DecodeString(digest); err != nil {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	manifest, err := s.loadMediaManifest()
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	var object mediaarchive.Object
	found := false
	for _, candidate := range manifest.Objects {
		if strings.EqualFold(candidate.SHA256, digest) {
			object = candidate
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	path := filepath.Join(s.mediaRoot, filepath.FromSlash(object.Path))
	relative, err := filepath.Rel(s.mediaRoot, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusNotFound, "media not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "media read failed")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "media read failed")
		return
	}
	if object.ContentType != "" {
		w.Header().Set("Content-Type", object.ContentType)
	}
	w.Header().Set("Content-Disposition", "inline")
	http.ServeContent(w, r, filepath.Base(path), info.ModTime(), file)
}

func (s *Server) query(ctx context.Context, names []string, limit, offset int) (dataset.Envelope, int, error) {
	datasets := make([]dataset.Dataset, 0, len(names))
	workflowSet := map[string]bool{}
	seen := map[string]bool{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			return dataset.Envelope{}, http.StatusBadRequest, errors.New("dataset name is required")
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		ds, err := s.store.List(ctx, name, limit, offset)
		if err != nil {
			return dataset.Envelope{}, http.StatusNotFound, err
		}
		datasets = append(datasets, ds)
		workflows, _ := s.store.SourceWorkflows(ctx, name)
		for _, workflow := range workflows {
			workflowSet[workflow] = true
		}
	}
	workflows := make([]string, 0, len(workflowSet))
	for workflow := range workflowSet {
		workflows = append(workflows, workflow)
	}
	sort.Strings(workflows)
	return dataset.Envelope{
		Contract:    dataset.ContractVersion,
		CollectedAt: time.Now().UTC(),
		Source:      dataset.Source{Mode: "canonical", Workflows: workflows},
		Datasets:    datasets,
	}, http.StatusOK, nil
}

func (s *Server) writeCatalog(w http.ResponseWriter) {
	defs := s.store.Definitions()
	names := s.store.Names()
	type definitionView struct {
		Dataset       string          `json:"dataset"`
		SchemaVersion string          `json:"schema_version"`
		Schema        json.RawMessage `json:"schema"`
	}
	views := make([]definitionView, 0, len(names))
	for _, name := range names {
		def := defs[name]
		views = append(views, definitionView{
			Dataset:       def.Name,
			SchemaVersion: def.SchemaVersion,
			Schema:        def.Schema,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contract":     dataset.ContractVersion,
		"collected_at": time.Now().UTC(),
		"datasets":     views,
	})
}

func queryWindow(r *http.Request) (int, int, bool) {
	limit := 200
	offset := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 1000 {
			return 0, 0, false
		}
		limit = value
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return 0, 0, false
		}
		offset = value
	}
	return limit, offset, true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}
