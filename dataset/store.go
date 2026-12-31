// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/store
// +----------------------------------------------------------------------
package dataset

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	lockStaleAfter = 30 * time.Second
	maxSources     = 50
)

// ErrNotFound reports a missing canonical item.
var ErrNotFound = errors.New("dataset: item not found")

// FileStore stores canonical items as one JSON file per entity and merges
// non-null observation fields into existing records.
type FileStore struct {
	root       string
	defs       map[string]Definition
	validators map[string]*jsonschema.Schema
}

// record is the on-disk canonical item plus provenance.
type record struct {
	Name          string         `json:"dataset"`
	SchemaVersion string         `json:"schema_version"`
	ID            string         `json:"id"`
	Item          map[string]any `json:"item"`
	Sources       []Source       `json:"sources,omitempty"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// OpenFileStore opens the canonical dataset store rooted at root.
func OpenFileStore(root string, defs map[string]Definition) (*FileStore, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, errors.New("dataset: store root is required")
	}
	if len(defs) == 0 {
		defs = DefinitionsV1()
	}
	validators := make(map[string]*jsonschema.Schema, len(defs))
	for name, def := range defs {
		if strings.TrimSpace(name) == "" || def.SchemaVersion == "" || def.Normalize == nil || def.MissingFields == nil {
			return nil, fmt.Errorf("dataset: invalid definition for %q", name)
		}
		validator, err := compileSchema(def.Schema)
		if err != nil {
			return nil, fmt.Errorf("dataset: compile schema for %s: %w", name, err)
		}
		validators[name] = validator
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("dataset: create store root: %w", err)
	}
	return &FileStore{root: root, defs: defs, validators: validators}, nil
}

func normalizeJSONMap(item map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(item)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var normalized map[string]any
	if err := decoder.Decode(&normalized); err != nil {
		return nil, err
	}
	return normalized, nil
}

func compileSchema(raw json.RawMessage) (*jsonschema.Schema, error) {
	var document any
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("lionrpa-dataset.json", document); err != nil {
		return nil, err
	}
	return compiler.Compile("lionrpa-dataset.json")
}

// Ping verifies that the canonical store root is still accessible.
func (s *FileStore) Ping(ctx context.Context) error {
	if s == nil || strings.TrimSpace(s.root) == "" {
		return errors.New("dataset: store is not initialized")
	}
	if ctx != nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
	}
	info, err := os.Stat(s.root)
	if err != nil {
		return fmt.Errorf("dataset: store root is not ready: %w", err)
	}
	if !info.IsDir() {
		return errors.New("dataset: store root is not a directory")
	}
	return nil
}

// Names returns the configured dataset names in deterministic order.
func (s *FileStore) Names() []string {
	names := make([]string, 0, len(s.defs))
	for name := range s.defs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Definitions returns the configured dataset definitions.
func (s *FileStore) Definitions() map[string]Definition {
	result := make(map[string]Definition, len(s.defs))
	for name, def := range s.defs {
		result[name] = def
	}
	return result
}

// Upsert merges an observation envelope into canonical records.
func (s *FileStore) Upsert(ctx context.Context, env Envelope) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if env.Contract == "" {
		env.Contract = ContractVersion
	}
	if env.Contract != ContractVersion {
		return fmt.Errorf("dataset: unsupported contract %q", env.Contract)
	}
	if env.CollectedAt.IsZero() {
		env.CollectedAt = time.Now().UTC()
	}
	for _, dataset := range env.Datasets {
		def, ok := s.defs[dataset.Name]
		if !ok {
			return fmt.Errorf("dataset: unknown dataset %q", dataset.Name)
		}
		if dataset.SchemaVersion != "" && dataset.SchemaVersion != def.SchemaVersion {
			return fmt.Errorf("dataset: %s schema version %q, want %q", dataset.Name, dataset.SchemaVersion, def.SchemaVersion)
		}
		for _, item := range dataset.Items {
			id, _ := item["id"].(string)
			if strings.TrimSpace(id) == "" {
				return fmt.Errorf("dataset: %s item is missing id", dataset.Name)
			}
			if err := s.upsertItem(ctx, def, env.Source, id, item, env.CollectedAt); err != nil {
				return err
			}
		}
		if err := s.updateSourceCoverage(ctx, dataset.Name, sourceWorkflow(env.Source), dataset.Coverage.Total, dataset.Coverage.Truncated, env.CollectedAt); err != nil {
			return err
		}
	}
	return nil
}

func (s *FileStore) upsertItem(ctx context.Context, def Definition, source Source, id string, incoming map[string]any, observedAt time.Time) error {
	path := s.itemPath(def.Name, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("dataset: create dataset directory: %w", err)
	}
	release, err := acquireLock(ctx, path+".lock")
	if err != nil {
		return err
	}
	defer release()

	existing := record{
		Name:          def.Name,
		SchemaVersion: def.SchemaVersion,
		ID:            id,
		Item:          map[string]any{},
	}
	data, readErr := os.ReadFile(path)
	if readErr == nil {
		if err := json.Unmarshal(data, &existing); err != nil {
			return fmt.Errorf("dataset: decode %s: %w", path, err)
		}
		if existing.Item == nil {
			existing.Item = map[string]any{}
		}
	} else if !errors.Is(readErr, fs.ErrNotExist) {
		return fmt.Errorf("dataset: read %s: %w", path, readErr)
	}
	existing.Name = def.Name
	existing.SchemaVersion = def.SchemaVersion
	existing.Item = MergeItem(existing.Item, incoming)
	existing.Item = def.Normalize(existing.Item)
	normalized, err := normalizeJSONMap(existing.Item)
	if err != nil {
		return fmt.Errorf("dataset: normalize %s item %q: %w", def.Name, id, err)
	}
	existing.Item = normalized
	if validator := s.validators[def.Name]; validator != nil {
		if err := validator.Validate(existing.Item); err != nil {
			return fmt.Errorf("dataset: %s item %q violates schema: %w", def.Name, id, err)
		}
	}
	existing.Sources = appendSource(existing.Sources, source)
	existing.UpdatedAt = observedAt.UTC()
	return writeRecord(path, existing)
}

// IngestWorkflow projects one workflow output and merges it into the store.
// Workflows without a collection projection are a no-op.
func (s *FileStore) IngestWorkflow(ctx context.Context, workflow string, input, output json.RawMessage) error {
	env, err := ProjectWorkflow(workflow, input, output)
	if errors.Is(err, ErrUnsupportedWorkflow) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.Upsert(ctx, env)
}

// Get returns one canonical item.
func (s *FileStore) Get(ctx context.Context, datasetName, id string) (map[string]any, error) {
	if _, ok := s.defs[datasetName]; !ok {
		return nil, fmt.Errorf("dataset: unknown dataset %q", datasetName)
	}
	if ctx != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
	}
	rec, err := s.readRecord(s.itemPath(datasetName, id))
	if err != nil {
		return nil, err
	}
	rec.Item = s.defs[datasetName].Normalize(rec.Item)
	return rec.Item, nil
}

// GetDataset returns one canonical item with its computed coverage.
func (s *FileStore) GetDataset(ctx context.Context, datasetName, id string) (Dataset, error) {
	def, ok := s.defs[datasetName]
	if !ok {
		return Dataset{}, fmt.Errorf("dataset: unknown dataset %q", datasetName)
	}
	item, err := s.Get(ctx, datasetName, id)
	if err != nil {
		return Dataset{}, err
	}
	item = def.Normalize(item)
	missing := def.MissingFields(item)
	if missing == nil {
		missing = []string{}
	}
	sort.Strings(missing)
	total := 1
	return Dataset{
		Name:          def.Name,
		SchemaVersion: def.SchemaVersion,
		Items:         []map[string]any{item},
		Coverage: Coverage{
			Returned:      1,
			Total:         &total,
			Complete:      len(missing) == 0,
			MissingFields: missing,
		},
	}, nil
}

// List returns canonical items and computed coverage for one dataset.
func (s *FileStore) List(ctx context.Context, datasetName string, limit, offset int) (Dataset, error) {
	def, ok := s.defs[datasetName]
	if !ok {
		return Dataset{}, fmt.Errorf("dataset: unknown dataset %q", datasetName)
	}
	if limit < 0 || offset < 0 {
		return Dataset{}, errors.New("dataset: limit and offset must not be negative")
	}
	dir := s.datasetDir(datasetName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return emptyDataset(def), nil
		}
		return Dataset{}, fmt.Errorf("dataset: list %s: %w", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	total := len(names)
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	items := make([]map[string]any, 0, end-offset)
	var missing []string
	missingSet := map[string]bool{}
	for _, name := range names[offset:end] {
		if ctx != nil {
			select {
			case <-ctx.Done():
				return Dataset{}, ctx.Err()
			default:
			}
		}
		rec, err := s.readRecord(filepath.Join(dir, name))
		if err != nil {
			return Dataset{}, err
		}
		rec.Item = def.Normalize(rec.Item)
		items = append(items, rec.Item)
		for _, field := range def.MissingFields(rec.Item) {
			if !missingSet[field] {
				missingSet[field] = true
				missing = append(missing, field)
			}
		}
	}
	sort.Strings(missing)
	sourceTruncated, sourceTotal, err := s.sourceTruncation(datasetName)
	if err != nil {
		return Dataset{}, err
	}
	truncated := end-offset < total || sourceTruncated
	totalValue := total
	if sourceTotal != nil && *sourceTotal > totalValue {
		totalValue = *sourceTotal
	}
	dataset := Dataset{
		Name:          def.Name,
		SchemaVersion: def.SchemaVersion,
		Items:         items,
		Coverage: Coverage{
			Returned:      len(items),
			Total:         &totalValue,
			Truncated:     truncated,
			Complete:      !truncated && len(missing) == 0,
			MissingFields: missing,
		},
	}
	return dataset, nil
}

// SourceWorkflows returns the distinct workflows that contributed to a dataset.
func (s *FileStore) SourceWorkflows(ctx context.Context, datasetName string) ([]string, error) {
	def, ok := s.defs[datasetName]
	if !ok {
		return nil, fmt.Errorf("dataset: unknown dataset %q", datasetName)
	}
	_ = def
	dir := s.datasetDir(datasetName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return []string{}, nil
		}
		return nil, err
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if ctx != nil {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			default:
			}
		}
		rec, err := s.readRecord(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		for _, source := range rec.Sources {
			if source.Workflow != "" {
				seen[source.Workflow] = true
			}
			for _, workflow := range source.Workflows {
				if workflow != "" {
					seen[workflow] = true
				}
			}
		}
	}
	workflows := make([]string, 0, len(seen))
	for workflow := range seen {
		workflows = append(workflows, workflow)
	}
	sort.Strings(workflows)
	return workflows, nil
}

func emptyDataset(def Definition) Dataset {
	total := 0
	return Dataset{
		Name:          def.Name,
		SchemaVersion: def.SchemaVersion,
		Items:         []map[string]any{},
		Coverage: Coverage{
			Returned:      0,
			Total:         &total,
			Truncated:     false,
			Complete:      true,
			MissingFields: []string{},
		},
	}
}

func (s *FileStore) datasetDir(datasetName string) string {
	return filepath.Join(s.root, datasetName)
}

func (s *FileStore) itemPath(datasetName, id string) string {
	return filepath.Join(s.datasetDir(datasetName), url.QueryEscape(id)+".json")
}

func (s *FileStore) readRecord(path string) (record, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return record{}, ErrNotFound
		}
		return record{}, fmt.Errorf("dataset: read %s: %w", path, err)
	}
	var rec record
	if err := json.Unmarshal(data, &rec); err != nil {
		return record{}, fmt.Errorf("dataset: decode %s: %w", path, err)
	}
	if rec.Item == nil {
		rec.Item = map[string]any{}
	}
	return rec, nil
}

func writeRecord(path string, rec record) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return fmt.Errorf("dataset: encode %s: %w", path, err)
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".dataset-*.tmp")
	if err != nil {
		return fmt.Errorf("dataset: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("dataset: write temp file: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("dataset: chmod temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("dataset: close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("dataset: replace %s: %w", path, err)
	}
	return nil
}

func appendSource(sources []Source, source Source) []Source {
	if source.Workflow == "" && source.WorkflowVersion == "" && len(source.Workflows) == 0 &&
		source.Platform == "" && source.AccountID == "" && source.Mode == "" && source.SourceURL == "" {
		return sources
	}
	key, _ := json.Marshal(source)
	for _, existing := range sources {
		existingKey, _ := json.Marshal(existing)
		if string(existingKey) == string(key) {
			return sources
		}
	}
	sources = append(sources, source)
	if len(sources) > maxSources {
		sources = sources[len(sources)-maxSources:]
	}
	return sources
}

func acquireLock(ctx context.Context, path string) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("dataset: create lock directory: %w", err)
	}
	for {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_ = file.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("dataset: acquire lock: %w", err)
		}
		if info, statErr := os.Stat(path); statErr == nil && time.Since(info.ModTime()) > lockStaleAfter {
			_ = os.Remove(path)
			continue
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
