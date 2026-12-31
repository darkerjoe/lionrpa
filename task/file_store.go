// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: task/file_store
// +----------------------------------------------------------------------
package task

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	taskDirName    = "tasks"
	taskIDPrefix   = "task-"
	randomBytes    = 16
	lockPath       = taskDirName + "/.lock"
	lockStaleAfter = 30 * time.Second
	lockRetry      = 10 * time.Millisecond
)

var taskIDPattern = regexp.MustCompile(`^task-[0-9a-f]{32}$`)

// FileStore persists tasks as JSON files under <root>/tasks.
//
// It is safe for concurrent use within one process. Cross-process claiming is
// intentionally not claimed by this first version; run one worker per queue
// until file locking is added.
type FileStore struct {
	root *os.Root
	dir  string
	mu   sync.Mutex
}

// NewFileStore opens or creates a file-backed task queue at root.
func NewFileStore(rootDir string) (*FileStore, error) {
	rootDir = strings.TrimSpace(rootDir)
	if rootDir == "" {
		return nil, fmt.Errorf("%w: store root is required", ErrInvalid)
	}
	if err := os.MkdirAll(rootDir, 0o700); err != nil {
		return nil, fmt.Errorf("create task store: %w", err)
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, fmt.Errorf("open task store root: %w", err)
	}
	if err := root.Mkdir(taskDirName, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		_ = root.Close()
		return nil, fmt.Errorf("create tasks directory: %w", err)
	}
	info, err := root.Stat(taskDirName)
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("stat tasks directory: %w", err)
	}
	if !info.IsDir() {
		_ = root.Close()
		return nil, fmt.Errorf("create tasks directory: %w", ErrInvalid)
	}
	return &FileStore{root: root, dir: rootDir}, nil
}

// Close closes the rooted directory handle.
func (s *FileStore) Close() error {
	if s == nil || s.root == nil {
		return nil
	}
	return s.root.Close()
}

// Ping verifies that the task queue root is still accessible.
func (s *FileStore) Ping(ctx context.Context) error {
	if err := ctxErr(ctx); err != nil {
		return err
	}
	if s == nil || s.root == nil {
		return fmt.Errorf("%w: task store is not initialized", ErrInvalid)
	}
	if _, err := s.root.Stat(taskDirName); err != nil {
		return fmt.Errorf("task store is not ready: %w", err)
	}
	return nil
}

// Enqueue creates a pending task.
func (s *FileStore) Enqueue(ctx context.Context, input NewTask) (Task, error) {
	if err := ctxErr(ctx); err != nil {
		return Task{}, err
	}
	if strings.TrimSpace(input.Workflow) == "" {
		return Task{}, fmt.Errorf("%w: workflow is required", ErrInvalid)
	}
	if len(input.Input) > 0 && !json.Valid(input.Input) {
		return Task{}, fmt.Errorf("%w: input must be valid JSON", ErrInvalid)
	}
	maxAttempts := input.MaxAttempts
	if maxAttempts == 0 {
		maxAttempts = 1
	}
	if maxAttempts < 0 {
		return Task{}, fmt.Errorf("%w: max_attempts must not be negative", ErrInvalid)
	}
	now := time.Now().UTC()
	runAfter := input.RunAfter
	if runAfter.IsZero() {
		runAfter = now
	}
	runAfter = runAfter.UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	for attempt := 0; attempt < 4; attempt++ {
		id, err := newTaskID()
		if err != nil {
			return Task{}, err
		}
		task := Task{
			ID:          id,
			ConsumerID:  input.ConsumerID,
			Workflow:    input.Workflow,
			Input:       append(json.RawMessage(nil), input.Input...),
			Priority:    input.Priority,
			Status:      StatusPending,
			MaxAttempts: maxAttempts,
			RunAfter:    runAfter,
			CreatedAt:   now,
			UpdatedAt:   now,
			Events: []Event{{
				At: now, Type: "enqueued", Status: StatusPending,
			}},
		}
		path := taskPath(id)
		if _, err := s.root.Stat(path); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return Task{}, fmt.Errorf("stat task file: %w", err)
		}
		tempName, err := newTempName()
		if err != nil {
			return Task{}, err
		}
		tempPath := taskDirName + "/" + tempName
		file, err := s.root.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return Task{}, fmt.Errorf("create temp task file: %w", err)
		}
		writeErr := writeJSON(file, task)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			_ = s.root.Remove(tempPath)
			return Task{}, errors.Join(writeErr, closeErr)
		}
		if err := os.Rename(filepath.Join(s.dir, tempPath), filepath.Join(s.dir, path)); err != nil {
			_ = s.root.Remove(tempPath)
			return Task{}, fmt.Errorf("publish task file: %w", err)
		}
		return task, nil
	}
	return Task{}, fmt.Errorf("%w: unable to allocate task ID", ErrInvalid)
}

// Get returns one task.
func (s *FileStore) Get(ctx context.Context, id string) (Task, error) {
	if err := ctxErr(ctx); err != nil {
		return Task{}, err
	}
	if !taskIDPattern.MatchString(id) {
		return Task{}, fmt.Errorf("%w: invalid task ID", ErrInvalid)
	}
	return s.readLocked(id)
}

// List returns all tasks ordered by creation time.
func (s *FileStore) List(ctx context.Context) ([]Task, error) {
	if err := ctxErr(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listLocked()
}

// Claim leases one due pending task, or an expired running task.
func (s *FileStore) Claim(ctx context.Context, owner string, lease time.Duration) (Task, bool, error) {
	if err := ctxErr(ctx); err != nil {
		return Task{}, false, err
	}
	if strings.TrimSpace(owner) == "" || lease <= 0 {
		return Task{}, false, fmt.Errorf("%w: owner and positive lease are required", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.acquireLock(ctx)
	if err != nil {
		return Task{}, false, err
	}
	defer unlock()
	tasks, err := s.listLocked()
	if err != nil {
		return Task{}, false, err
	}
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].Priority != tasks[j].Priority {
			return tasks[i].Priority > tasks[j].Priority
		}
		if !tasks[i].RunAfter.Equal(tasks[j].RunAfter) {
			return tasks[i].RunAfter.Before(tasks[j].RunAfter)
		}
		return tasks[i].CreatedAt.Before(tasks[j].CreatedAt)
	})
	now := time.Now().UTC()
	for _, item := range tasks {
		duePending := item.Status == StatusPending && (item.RunAfter.IsZero() || !item.RunAfter.After(now))
		expiredLease := item.Status == StatusRunning && !item.LeaseUntil.After(now)
		if !duePending && !expiredLease {
			continue
		}
		item.Status = StatusRunning
		item.Attempts++
		item.LeaseOwner = owner
		item.LeaseUntil = now.Add(lease)
		item.UpdatedAt = now
		if item.StartedAt == nil {
			item.StartedAt = &now
		}
		item.Events = append(item.Events, Event{
			At: now, Type: "claimed", Status: StatusRunning, Attempts: item.Attempts,
		})
		if err := s.writeLocked(item); err != nil {
			return Task{}, false, err
		}
		return item, true, nil
	}
	return Task{}, false, nil
}

// Cancel transitions a pending or needs_human task to cancelled.
func (s *FileStore) Cancel(ctx context.Context, id string) (Task, error) {
	if err := ctxErr(ctx); err != nil {
		return Task{}, err
	}
	if !taskIDPattern.MatchString(id) {
		return Task{}, fmt.Errorf("%w: invalid task ID", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.acquireLock(ctx)
	if err != nil {
		return Task{}, err
	}
	defer unlock()
	item, err := s.readLocked(id)
	if err != nil {
		return Task{}, err
	}
	if item.Status != StatusPending && item.Status != StatusNeedsHuman {
		return Task{}, fmt.Errorf("%w: status %s", ErrNotCancellable, item.Status)
	}
	now := time.Now().UTC()
	item.Status = StatusCancelled
	item.FinishedAt = &now
	item.LeaseOwner = ""
	item.LeaseUntil = time.Time{}
	item.Error = "cancelled"
	item.UpdatedAt = now
	item.Events = append(item.Events, Event{
		At: now, Type: "cancelled", Status: StatusCancelled, Attempts: item.Attempts,
	})
	if err := s.writeLocked(item); err != nil {
		return Task{}, err
	}
	return item, nil
}

// Resume requeues a needs_human task with a fresh attempt budget.
func (s *FileStore) Resume(ctx context.Context, id string) (Task, error) {
	if err := ctxErr(ctx); err != nil {
		return Task{}, err
	}
	if !taskIDPattern.MatchString(id) {
		return Task{}, fmt.Errorf("%w: invalid task ID", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.acquireLock(ctx)
	if err != nil {
		return Task{}, err
	}
	defer unlock()
	item, err := s.readLocked(id)
	if err != nil {
		return Task{}, err
	}
	if item.Status != StatusNeedsHuman {
		return Task{}, fmt.Errorf("%w: status %s", ErrNotResumable, item.Status)
	}
	now := time.Now().UTC()
	item.Status = StatusPending
	item.Attempts = 0
	item.RunAfter = now
	item.LeaseOwner = ""
	item.LeaseUntil = time.Time{}
	item.FinishedAt = nil
	item.Error = ""
	item.UpdatedAt = now
	item.Events = append(item.Events, Event{
		At: now, Type: "resumed", Status: StatusPending, Attempts: 0,
	})
	if err := s.writeLocked(item); err != nil {
		return Task{}, err
	}
	return item, nil
}

// acquireLock serializes Claim/Update/Cancel/Resume across processes using a lock file.
func (s *FileStore) acquireLock(ctx context.Context) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		file, err := s.root.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_ = file.Close()
			return func() { _ = s.root.Remove(lockPath) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("acquire task lock: %w", err)
		}
		if info, statErr := s.root.Stat(lockPath); statErr == nil && time.Since(info.ModTime()) > lockStaleAfter {
			_ = s.root.Remove(lockPath)
			continue
		}
		timer := time.NewTimer(lockRetry)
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

// Update writes a task. It preserves CreatedAt and rejects invalid transitions
// only at the validation level; the worker owns lifecycle decisions.
func (s *FileStore) Update(ctx context.Context, input Task) (Task, error) {
	if err := ctxErr(ctx); err != nil {
		return Task{}, err
	}
	if !taskIDPattern.MatchString(input.ID) {
		return Task{}, fmt.Errorf("%w: invalid task ID", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.acquireLock(ctx)
	if err != nil {
		return Task{}, err
	}
	defer unlock()
	current, err := s.readLocked(input.ID)
	if err != nil {
		return Task{}, err
	}
	now := time.Now().UTC()
	input.CreatedAt = current.CreatedAt
	input.UpdatedAt = now
	input.Events = current.Events
	if input.Status != current.Status {
		input.Events = append(input.Events, Event{
			At: now, Type: string(input.Status), Status: input.Status, Attempts: input.Attempts, Message: input.Error,
		})
	}
	if err := validateTask(input); err != nil {
		return Task{}, err
	}
	if err := s.writeLocked(input); err != nil {
		return Task{}, err
	}
	return input, nil
}

func (s *FileStore) readLocked(id string) (Task, error) {
	raw, err := fs.ReadFile(s.root.FS(), taskPath(id))
	if errors.Is(err, fs.ErrNotExist) {
		return Task{}, ErrNotFound
	}
	if err != nil {
		return Task{}, fmt.Errorf("read task: %w", err)
	}
	var item Task
	if err := json.Unmarshal(raw, &item); err != nil {
		return Task{}, fmt.Errorf("decode task: %w", err)
	}
	if item.ID != id {
		return Task{}, fmt.Errorf("%w: task ID mismatch", ErrInvalid)
	}
	if err := validateTask(item); err != nil {
		return Task{}, err
	}
	return item, nil
}

func (s *FileStore) listLocked() ([]Task, error) {
	entries, err := fs.ReadDir(s.root.FS(), taskDirName)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	items := make([]Task, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		item, err := s.readLocked(id)
		if err != nil {
			return nil, fmt.Errorf("read task %s: %w", id, err)
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.Before(items[j].CreatedAt) })
	return items, nil
}

func (s *FileStore) writeLocked(item Task) error {
	raw, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		return fmt.Errorf("encode task: %w", err)
	}
	tempName, err := newTempName()
	if err != nil {
		return err
	}
	tempPath := taskDirName + "/" + tempName
	file, err := s.root.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create temp task file: %w", err)
	}
	writeErr := writeBytes(file, raw)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = s.root.Remove(tempPath)
		return errors.Join(writeErr, closeErr)
	}
	if err := os.Rename(filepath.Join(s.dir, tempPath), filepath.Join(s.dir, taskPath(item.ID))); err != nil {
		_ = s.root.Remove(tempPath)
		return fmt.Errorf("replace task file: %w", err)
	}
	return nil
}

func validateTask(item Task) error {
	if !taskIDPattern.MatchString(item.ID) {
		return fmt.Errorf("%w: invalid task ID", ErrInvalid)
	}
	if strings.TrimSpace(item.Workflow) == "" {
		return fmt.Errorf("%w: workflow is required", ErrInvalid)
	}
	if len(item.Input) > 0 && !json.Valid(item.Input) {
		return fmt.Errorf("%w: input must be valid JSON", ErrInvalid)
	}
	if item.MaxAttempts <= 0 || item.Attempts < 0 {
		return fmt.Errorf("%w: invalid attempt counters", ErrInvalid)
	}
	switch item.Status {
	case StatusPending, StatusRunning, StatusSucceeded, StatusFailed, StatusNeedsHuman, StatusCancelled:
	default:
		return fmt.Errorf("%w: invalid status %q", ErrInvalid, item.Status)
	}
	return nil
}

func taskPath(id string) string {
	return taskDirName + "/" + id + ".json"
}

func newTaskID() (string, error) {
	var raw [randomBytes]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate task ID: %w", err)
	}
	return taskIDPrefix + hex.EncodeToString(raw[:]), nil
}

func newTempName() (string, error) {
	var raw [randomBytes]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate temp task name: %w", err)
	}
	return "tmp-" + hex.EncodeToString(raw[:]), nil
}

func writeJSON(file *os.File, item Task) error {
	raw, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		return fmt.Errorf("encode task: %w", err)
	}
	return writeBytes(file, raw)
}

func writeBytes(file *os.File, raw []byte) error {
	if _, err := file.Write(raw); err != nil {
		return fmt.Errorf("write task file: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync task file: %w", err)
	}
	return nil
}

func ctxErr(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}
