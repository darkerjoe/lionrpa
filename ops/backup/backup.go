// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: ops/backup
// +----------------------------------------------------------------------
// Package backup creates and restores verified offline snapshots of LionRPA
// data stores. Backups contain credentials through browser Profiles, so the
// destination must be on encrypted, access-controlled storage.
package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// Version is the backup manifest version.
	Version = "lionrpa.backup/v1"

	kindDirectory = "directory"
	kindFile      = "file"
)

// Sources locates the data roots to back up or restore.
type Sources struct {
	AccountRoot  string
	TasksRoot    string
	DatasetsRoot string
	BrowserRoot  string
	AuditPath    string
	SkipBrowser  bool
}

// Root is one logical backup root.
type Root struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	BackupPath string `json:"backup_path"`
	Files      int    `json:"files"`
	Skipped    int    `json:"skipped"`
	UID        *int   `json:"uid,omitempty"`
	GID        *int   `json:"gid,omitempty"`
}

// File is one backed-up regular file.
type File struct {
	Root    string    `json:"root"`
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	SHA256  string    `json:"sha256"`
	Mode    uint32    `json:"mode"`
	ModTime time.Time `json:"mod_time"`
}

// Manifest describes one backup snapshot.
type Manifest struct {
	Version   string    `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	Roots     []Root    `json:"roots"`
	Files     []File    `json:"files"`
	Warnings  []string  `json:"warnings,omitempty"`
}

// Options configures Create.
type Options struct {
	Sources Sources
	Output  string
	Now     func() time.Time
}

type rootDef struct {
	name       string
	kind       string
	source     string
	target     string
	backupPath string
}

// Create writes a new backup directory and returns its manifest.
func Create(ctx context.Context, opts Options) (Manifest, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	roots, err := rootDefs(opts.Sources)
	if err != nil {
		return Manifest{}, err
	}
	if err := requireBackupRoots(roots, opts.Sources.SkipBrowser); err != nil {
		return Manifest{}, err
	}
	output := strings.TrimSpace(opts.Output)
	if output == "" {
		return Manifest{}, errors.New("backup: output directory is required")
	}
	absOutput, err := filepath.Abs(output)
	if err != nil {
		return Manifest{}, fmt.Errorf("backup: resolve output: %w", err)
	}
	if err := validateRootOverlaps(roots); err != nil {
		return Manifest{}, err
	}
	for _, root := range roots {
		if pathWithin(absOutput, root.source) {
			return Manifest{}, fmt.Errorf("backup: output %s is inside source root %s", output, root.name)
		}
	}
	if err := os.MkdirAll(filepath.Dir(absOutput), 0o700); err != nil {
		return Manifest{}, fmt.Errorf("backup: create output parent: %w", err)
	}
	if err := os.Mkdir(absOutput, 0o700); err != nil {
		return Manifest{}, fmt.Errorf("backup: create output directory: %w", err)
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(absOutput)
		}
	}()

	now := time.Now().UTC
	if opts.Now != nil {
		now = opts.Now
	}
	manifest := Manifest{
		Version: Version, CreatedAt: now().UTC(),
		Roots: make([]Root, 0, len(roots)), Files: make([]File, 0, 128),
	}
	for _, root := range roots {
		if err := ctx.Err(); err != nil {
			return Manifest{}, err
		}
		info, err := os.Stat(root.source)
		if err != nil {
			if root.kind == kindFile && errors.Is(err, fs.ErrNotExist) {
				manifest.Warnings = append(manifest.Warnings, root.name+" source does not exist; skipped")
				continue
			}
			return Manifest{}, fmt.Errorf("backup: stat %s: %w", root.source, err)
		}
		entry := Root{Name: root.name, Kind: root.kind, BackupPath: root.backupPath}
		uid, gid, hasOwner, err := rootOwnership(root.source, info)
		if err != nil {
			return Manifest{}, fmt.Errorf("backup: read owner of %s: %w", root.source, err)
		}
		if hasOwner {
			entry.UID = &uid
			entry.GID = &gid
		}
		switch root.kind {
		case kindDirectory:
			if !info.IsDir() {
				return Manifest{}, fmt.Errorf("backup: %s is not a directory", root.source)
			}
			files, skipped, err := backupDirectory(ctx, absOutput, root, &manifest)
			if err != nil {
				return Manifest{}, err
			}
			entry.Files, entry.Skipped = files, skipped
		case kindFile:
			if !info.Mode().IsRegular() {
				return Manifest{}, fmt.Errorf("backup: %s is not a regular file", root.source)
			}
			backupFile := filepath.Join(absOutput, root.backupPath)
			if err := os.MkdirAll(filepath.Dir(backupFile), 0o700); err != nil {
				return Manifest{}, fmt.Errorf("backup: create audit directory: %w", err)
			}
			size, digest, err := copyAndHash(root.source, backupFile)
			if err != nil {
				return Manifest{}, fmt.Errorf("backup: copy %s: %w", root.source, err)
			}
			manifest.Files = append(manifest.Files, File{
				Root: root.name, Path: "", Size: size, SHA256: digest,
				Mode: uint32(info.Mode().Perm()), ModTime: info.ModTime().UTC(),
			})
			entry.Files = 1
		default:
			return Manifest{}, fmt.Errorf("backup: unsupported root kind %q", root.kind)
		}
		manifest.Roots = append(manifest.Roots, entry)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Manifest{}, fmt.Errorf("backup: encode manifest: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(filepath.Join(absOutput, "manifest.json"), data, 0o600); err != nil {
		return Manifest{}, fmt.Errorf("backup: write manifest: %w", err)
	}
	success = true
	return manifest, nil
}

func backupDirectory(ctx context.Context, output string, root rootDef, manifest *Manifest) (int, int, error) {
	backupRoot := filepath.Join(output, root.backupPath)
	if err := os.MkdirAll(backupRoot, 0o700); err != nil {
		return 0, 0, fmt.Errorf("backup: create %s: %w", root.backupPath, err)
	}
	files, skipped := 0, 0
	err := filepath.WalkDir(root.source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(root.source, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if rel == "." {
				return nil
			}
			return os.MkdirAll(filepath.Join(backupRoot, rel), 0o700)
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			skipped++
			return nil
		}
		if skipFile(entry.Name()) {
			skipped++
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		destination := filepath.Join(backupRoot, rel)
		size, digest, err := copyAndHash(path, destination)
		if err != nil {
			return fmt.Errorf("copy %s: %w", path, err)
		}
		manifest.Files = append(manifest.Files, File{
			Root: root.name, Path: filepath.ToSlash(rel), Size: size, SHA256: digest,
			Mode: uint32(info.Mode().Perm()), ModTime: info.ModTime().UTC(),
		})
		files++
		return nil
	})
	if err != nil {
		return 0, 0, fmt.Errorf("backup: walk %s: %w", root.source, err)
	}
	return files, skipped, nil
}

func copyAndHash(source, destination string) (int64, string, error) {
	input, err := os.Open(source)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = input.Close() }()
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, "", err
	}
	hasher := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(output, hasher), input)
	closeErr := output.Close()
	if copyErr != nil {
		_ = os.Remove(destination)
		return 0, "", copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destination)
		return 0, "", closeErr
	}
	return size, hex.EncodeToString(hasher.Sum(nil)), nil
}

func skipFile(name string) bool {
	if name == ".lock" || strings.HasSuffix(name, ".lock") {
		return true
	}
	if strings.HasPrefix(name, "tmp-") {
		return true
	}
	if strings.HasPrefix(name, ".dataset-") && strings.HasSuffix(name, ".tmp") {
		return true
	}
	switch name {
	case "SingletonLock", "SingletonCookie", "SingletonSocket", "lockfile":
		return true
	}
	return false
}

func rootDefs(s Sources) ([]rootDef, error) {
	var roots []rootDef
	if strings.TrimSpace(s.AccountRoot) != "" {
		roots = append(roots, rootDef{
			name: "accounts", kind: kindDirectory,
			source: filepath.Join(s.AccountRoot, "accounts"), target: filepath.Join(s.AccountRoot, "accounts"), backupPath: "accounts",
		})
	}
	if strings.TrimSpace(s.TasksRoot) != "" {
		roots = append(roots, rootDef{
			name: "tasks", kind: kindDirectory,
			source: filepath.Join(s.TasksRoot, "tasks"), target: filepath.Join(s.TasksRoot, "tasks"), backupPath: "tasks",
		})
	}
	if strings.TrimSpace(s.DatasetsRoot) != "" {
		roots = append(roots, rootDef{name: "datasets", kind: kindDirectory, source: s.DatasetsRoot, target: s.DatasetsRoot, backupPath: "datasets"})
	}
	if !s.SkipBrowser && strings.TrimSpace(s.BrowserRoot) != "" {
		roots = append(roots, rootDef{name: "browser", kind: kindDirectory, source: s.BrowserRoot, target: s.BrowserRoot, backupPath: "browser"})
	}
	if strings.TrimSpace(s.AuditPath) != "" {
		roots = append(roots, rootDef{
			name: "audit", kind: kindFile, source: s.AuditPath, target: s.AuditPath,
			backupPath: filepath.Join("audit", filepath.Base(s.AuditPath)),
		})
	}
	return roots, nil
}

func requireBackupRoots(roots []rootDef, skipBrowser bool) error {
	names := make(map[string]bool, len(roots))
	for _, root := range roots {
		names[root.name] = true
	}
	for _, required := range []string{"accounts", "tasks", "datasets"} {
		if !names[required] {
			return fmt.Errorf("backup: required root %s is not configured", required)
		}
	}
	if !skipBrowser && !names["browser"] {
		return errors.New("backup: browser root is not configured")
	}
	return nil
}

func validateRootOverlaps(roots []rootDef) error {
	for i := 0; i < len(roots); i++ {
		for j := i + 1; j < len(roots); j++ {
			if roots[i].kind == kindDirectory && pathWithin(roots[j].source, roots[i].source) {
				return fmt.Errorf("backup: %s source is inside %s source", roots[j].name, roots[i].name)
			}
			if roots[j].kind == kindDirectory && pathWithin(roots[i].source, roots[j].source) {
				return fmt.Errorf("backup: %s source is inside %s source", roots[i].name, roots[j].name)
			}
		}
	}
	return nil
}

func pathWithin(child, parent string) bool {
	childAbs, err := filepath.Abs(child)
	if err != nil {
		return false
	}
	parentAbs, err := filepath.Abs(parent)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(parentAbs, childAbs)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
