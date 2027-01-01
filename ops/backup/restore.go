// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: ops/backup/restore
// +----------------------------------------------------------------------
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

// RestoreOptions configures Restore.
type RestoreOptions struct {
	Sources   Sources
	BackupDir string
	Force     bool
	Now       func() time.Time
}

type restoreFilePlan struct {
	root   string
	source string
	target string
	file   File
}

type targetPlan struct {
	target string
	old    string
}

// Restore verifies a backup and restores its roots. Without Force, existing
// non-empty targets are rejected. With Force, existing targets are renamed to
// <target>.pre-restore-<timestamp> before the backup is installed.
func Restore(ctx context.Context, opts RestoreOptions) (Manifest, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	backupDir := strings.TrimSpace(opts.BackupDir)
	if backupDir == "" {
		return Manifest{}, errors.New("restore: backup directory is required")
	}
	absBackup, err := filepath.Abs(backupDir)
	if err != nil {
		return Manifest{}, fmt.Errorf("restore: resolve backup directory: %w", err)
	}
	manifest, err := readManifest(filepath.Join(absBackup, "manifest.json"))
	if err != nil {
		return Manifest{}, err
	}
	defs, err := rootDefs(restoreSources(opts.Sources))
	if err != nil {
		return Manifest{}, err
	}
	defMap := make(map[string]rootDef, len(defs))
	for _, def := range defs {
		defMap[def.name] = def
	}
	if err := validateRootOverlaps(defs); err != nil {
		return Manifest{}, err
	}
	rootSet := make(map[string]Root, len(manifest.Roots))
	for _, root := range manifest.Roots {
		if _, ok := rootSet[root.Name]; ok {
			return Manifest{}, fmt.Errorf("restore: duplicate root %q in manifest", root.Name)
		}
		def, ok := defMap[root.Name]
		if !ok {
			return Manifest{}, fmt.Errorf("restore: config has no target for root %q", root.Name)
		}
		if def.kind != root.Kind {
			return Manifest{}, fmt.Errorf("restore: root %q kind %q does not match config %q", root.Name, root.Kind, def.kind)
		}
		rootSet[root.Name] = root
	}
	for _, def := range defs {
		if def.kind == kindDirectory && pathWithin(absBackup, def.target) {
			return Manifest{}, fmt.Errorf("restore: backup directory is inside target root %s", def.name)
		}
	}

	filePlans := make([]restoreFilePlan, 0, len(manifest.Files))
	targetFiles := make(map[string]bool, len(manifest.Files))
	fileCounts := make(map[string]int, len(manifest.Roots))
	for _, file := range manifest.Files {
		def, ok := defMap[file.Root]
		if !ok {
			return Manifest{}, fmt.Errorf("restore: file root %q is not configured", file.Root)
		}
		if _, ok := rootSet[file.Root]; !ok {
			return Manifest{}, fmt.Errorf("restore: file root %q is not declared in manifest", file.Root)
		}
		var source, target string
		switch def.kind {
		case kindDirectory:
			if err := safeRelative(file.Path, false); err != nil {
				return Manifest{}, fmt.Errorf("restore: invalid file path %q: %w", file.Path, err)
			}
			source = filepath.Join(absBackup, def.backupPath, filepath.FromSlash(file.Path))
			target = filepath.Join(def.target, filepath.FromSlash(file.Path))
		case kindFile:
			if file.Path != "" {
				return Manifest{}, fmt.Errorf("restore: file root %q must use an empty file path", def.name)
			}
			source = filepath.Join(absBackup, def.backupPath)
			target = def.target
		}
		if err := verifyFile(source, file); err != nil {
			return Manifest{}, fmt.Errorf("restore: verify %s/%s: %w", file.Root, file.Path, err)
		}
		if targetFiles[target] {
			return Manifest{}, fmt.Errorf("restore: duplicate target %s", target)
		}
		targetFiles[target] = true
		filePlans = append(filePlans, restoreFilePlan{root: file.Root, source: source, target: target, file: file})
		fileCounts[file.Root]++
	}
	for _, root := range manifest.Roots {
		if root.Kind == kindFile && fileCounts[root.Name] != 1 {
			return Manifest{}, fmt.Errorf("restore: file root %q must contain exactly one file", root.Name)
		}
	}

	now := time.Now().UTC
	if opts.Now != nil {
		now = opts.Now
	}
	stamp := now().UTC().Format("20060102T150405Z")
	targets := make(map[string]targetPlan, len(manifest.Roots))
	targetSet := make(map[string]bool, len(manifest.Roots))
	for _, root := range manifest.Roots {
		def := defMap[root.Name]
		if targetSet[def.target] {
			return Manifest{}, fmt.Errorf("restore: duplicate target root %s", def.target)
		}
		targetSet[def.target] = true
		info, err := os.Lstat(def.target)
		if errors.Is(err, fs.ErrNotExist) {
			targets[root.Name] = targetPlan{target: def.target}
			continue
		}
		if err != nil {
			return Manifest{}, fmt.Errorf("restore: stat target %s: %w", def.target, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return Manifest{}, fmt.Errorf("restore: target %s is a symlink", def.target)
		}
		if opts.Force {
			old, err := uniqueRestorePath(def.target, stamp)
			if err != nil {
				return Manifest{}, err
			}
			targets[root.Name] = targetPlan{target: def.target, old: old}
			continue
		}
		if def.kind == kindFile {
			return Manifest{}, fmt.Errorf("restore: target %s already exists; use -force to replace it", def.target)
		}
		if info.IsDir() {
			empty, err := isEmptyDir(def.target)
			if err != nil {
				return Manifest{}, err
			}
			if empty {
				targets[root.Name] = targetPlan{target: def.target}
				continue
			}
		}
		return Manifest{}, fmt.Errorf("restore: target %s is not empty; use -force to replace it", def.target)
	}

	moved := make([]targetPlan, 0, len(targets))
	for _, plan := range targets {
		if plan.old == "" {
			continue
		}
		if err := os.Rename(plan.target, plan.old); err != nil {
			return Manifest{}, errors.Join(
				fmt.Errorf("restore: move target %s aside: %w", plan.target, err),
				rollbackPlans(moved),
			)
		}
		moved = append(moved, plan)
	}

	if err := restoreFiles(ctx, manifest, defMap, filePlans); err != nil {
		return Manifest{}, errors.Join(err, rollbackPlans(allPlans(targets)))
	}
	if err := applyRootOwnerships(manifest, defMap); err != nil {
		return Manifest{}, errors.Join(err, rollbackPlans(allPlans(targets)))
	}
	return manifest, nil
}

func applyRootOwnerships(manifest Manifest, defMap map[string]rootDef) error {
	for _, root := range manifest.Roots {
		if root.UID == nil || root.GID == nil {
			continue
		}
		def, ok := defMap[root.Name]
		if !ok {
			return fmt.Errorf("restore: no target for ownership root %q", root.Name)
		}
		if err := applyOwnership(def.target, *root.UID, *root.GID); err != nil {
			return fmt.Errorf("restore: apply ownership for %s: %w", root.Name, err)
		}
	}
	return nil
}

func restoreFiles(ctx context.Context, manifest Manifest, defMap map[string]rootDef, filePlans []restoreFilePlan) error {
	for _, root := range manifest.Roots {
		def := defMap[root.Name]
		if def.kind == kindDirectory {
			if err := os.MkdirAll(def.target, 0o700); err != nil {
				return fmt.Errorf("restore: create target %s: %w", def.target, err)
			}
		}
	}
	for _, plan := range filePlans {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(plan.target), 0o700); err != nil {
			return fmt.Errorf("restore: create directory for %s: %w", plan.target, err)
		}
		size, digest, err := copyAndHash(plan.source, plan.target)
		if err != nil {
			return fmt.Errorf("restore: copy %s: %w", plan.target, err)
		}
		if size != plan.file.Size || digest != plan.file.SHA256 {
			return fmt.Errorf("restore: copied file %s failed verification", plan.target)
		}
		mode := fs.FileMode(plan.file.Mode)
		if mode == 0 {
			mode = 0o600
		}
		if err := os.Chmod(plan.target, mode); err != nil {
			return fmt.Errorf("restore: chmod %s: %w", plan.target, err)
		}
		if !plan.file.ModTime.IsZero() {
			if err := os.Chtimes(plan.target, plan.file.ModTime, plan.file.ModTime); err != nil {
				return fmt.Errorf("restore: set modtime %s: %w", plan.target, err)
			}
		}
	}
	return nil
}

func readManifest(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("restore: read manifest: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("restore: decode manifest: %w", err)
	}
	if manifest.Version != Version {
		return Manifest{}, fmt.Errorf("restore: unsupported manifest version %q", manifest.Version)
	}
	return manifest, nil
}

func verifyFile(path string, file File) error {
	input, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	hasher := sha256.New()
	size, err := io.Copy(hasher, input)
	if err != nil {
		return err
	}
	if size != file.Size {
		return fmt.Errorf("size %d, want %d", size, file.Size)
	}
	if got := hex.EncodeToString(hasher.Sum(nil)); got != file.SHA256 {
		return fmt.Errorf("sha256 %s, want %s", got, file.SHA256)
	}
	return nil
}

func restoreSources(s Sources) Sources {
	// A backup manifest declares whether browser profiles were included.
	// Restore follows the manifest rather than the backup-time skip flag.
	s.SkipBrowser = false
	return s
}

func safeRelative(path string, allowEmpty bool) error {
	if path == "" {
		if allowEmpty {
			return nil
		}
		return errors.New("path is empty")
	}
	if filepath.IsAbs(path) || filepath.VolumeName(path) != "" {
		return errors.New("path must be relative")
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return errors.New("path escapes root")
	}
	return nil
}

func uniqueRestorePath(target, stamp string) (string, error) {
	for i := 0; i < 1000; i++ {
		candidate := target + ".pre-restore-" + stamp
		if i > 0 {
			candidate = fmt.Sprintf("%s-%d", candidate, i)
		}
		if _, err := os.Lstat(candidate); errors.Is(err, fs.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", fmt.Errorf("restore: stat old target %s: %w", candidate, err)
		}
	}
	return "", fmt.Errorf("restore: unable to allocate pre-restore path for %s", target)
}

func isEmptyDir(path string) (bool, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

func allPlans(targets map[string]targetPlan) []targetPlan {
	plans := make([]targetPlan, 0, len(targets))
	for _, plan := range targets {
		plans = append(plans, plan)
	}
	return plans
}

func rollbackPlans(plans []targetPlan) error {
	var errs []error
	for _, plan := range plans {
		if err := os.RemoveAll(plan.target); err != nil {
			errs = append(errs, fmt.Errorf("restore rollback remove %s: %w", plan.target, err))
		}
		if plan.old != "" {
			if err := os.Rename(plan.old, plan.target); err != nil {
				errs = append(errs, fmt.Errorf("restore rollback move %s back: %w", plan.old, err))
			}
		}
	}
	return errors.Join(errs...)
}
