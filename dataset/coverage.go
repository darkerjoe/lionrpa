// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: dataset/coverage
// +----------------------------------------------------------------------
package dataset

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type sourceCoverage struct {
	Truncated bool      `json:"truncated"`
	Total     *int      `json:"total,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

type datasetMeta struct {
	Dataset string                    `json:"dataset"`
	Sources map[string]sourceCoverage `json:"sources,omitempty"`
}

func sourceWorkflow(source Source) string {
	if strings.TrimSpace(source.Workflow) != "" {
		return source.Workflow
	}
	if len(source.Workflows) == 1 {
		return source.Workflows[0]
	}
	return "unknown"
}

func (s *FileStore) metaPath(datasetName string) string {
	return filepath.Join(s.root, ".meta", datasetName+".json")
}

func (s *FileStore) readDatasetMeta(datasetName string) (datasetMeta, error) {
	meta := datasetMeta{Dataset: datasetName, Sources: map[string]sourceCoverage{}}
	data, err := os.ReadFile(s.metaPath(datasetName))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return meta, nil
		}
		return meta, err
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return meta, err
	}
	if meta.Sources == nil {
		meta.Sources = map[string]sourceCoverage{}
	}
	return meta, nil
}

func (s *FileStore) updateSourceCoverage(ctx context.Context, datasetName, workflow string, total *int, truncated bool, observedAt time.Time) error {
	if workflow == "" {
		workflow = "unknown"
	}
	if err := os.MkdirAll(filepath.Dir(s.metaPath(datasetName)), 0o700); err != nil {
		return fmt.Errorf("dataset: create metadata directory: %w", err)
	}
	release, err := acquireLock(ctx, s.metaPath(datasetName)+".lock")
	if err != nil {
		return err
	}
	defer release()
	meta, err := s.readDatasetMeta(datasetName)
	if err != nil {
		return fmt.Errorf("dataset: read coverage metadata: %w", err)
	}
	if !truncated {
		delete(meta.Sources, workflow)
	} else {
		entry := sourceCoverage{Truncated: true, UpdatedAt: observedAt.UTC()}
		if total != nil {
			value := *total
			entry.Total = &value
		}
		meta.Sources[workflow] = entry
	}
	return writeJSONFile(s.metaPath(datasetName), meta)
}

func (s *FileStore) sourceTruncation(datasetName string) (bool, *int, error) {
	meta, err := s.readDatasetMeta(datasetName)
	if err != nil {
		return false, nil, err
	}
	if len(meta.Sources) == 0 {
		return false, nil, nil
	}
	var total *int
	for _, source := range meta.Sources {
		if !source.Truncated {
			continue
		}
		if source.Total != nil && (total == nil || *source.Total > *total) {
			value := *source.Total
			total = &value
		}
	}
	return true, total, nil
}

func writeJSONFile(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".dataset-meta-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
