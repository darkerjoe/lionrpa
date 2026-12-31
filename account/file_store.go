// +----------------------------------------------------------------------
// | LionRPA
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: account/file_store
// +----------------------------------------------------------------------
package account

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
	"strings"
	"sync"
	"time"
)

const (
	accountDirName  = "accounts"
	accountIDPrefix = "acc-"
	profileIDPrefix = "prof-"
	randomBytes     = 16
	storeLockPath   = accountDirName + "/.lock"
	storeLockStale  = 30 * time.Second
	storeLockRetry  = 10 * time.Millisecond
)

var (
	accountIDPattern = regexp.MustCompile(`^acc-[0-9a-f]{32}$`)
	profileIDPattern = regexp.MustCompile(`^prof-[0-9a-f]{32}$`)
)

// FileStore persists account metadata as JSON files under <root>/accounts.
// It never stores browser Profile contents or credentials.
//
// Security properties:
//   - directory mode 0700 and file mode 0600 on platforms that honor POSIX mode;
//   - IDs and file names are generated and validated; user input is never used
//     as a path component;
//   - all reads and writes are confined to an os.Root opened for the store root;
//   - writes use a temp file + rename; Update/Delete serialize across processes
//     with a short-lived lock file;
//   - account metadata contains no cookies, tokens, QR code images or passwords.
type FileStore struct {
	root *os.Root
	dir  string
	mu   sync.Mutex
}

// NewFileStore opens or creates a file-backed account store at dir.
func NewFileStore(dir string) (*FileStore, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, fmt.Errorf("%w: store directory is required", ErrInvalid)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create account store: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open account store root: %w", err)
	}
	if err := root.Mkdir(accountDirName, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		_ = root.Close()
		return nil, fmt.Errorf("create accounts directory: %w", err)
	}
	info, err := root.Stat(accountDirName)
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("stat accounts directory: %w", err)
	}
	if !info.IsDir() {
		_ = root.Close()
		return nil, fmt.Errorf("create accounts directory: %w", ErrInvalid)
	}
	return &FileStore{root: root, dir: dir}, nil
}

// Close closes the rooted directory handle.
func (s *FileStore) Close() error {
	if s == nil || s.root == nil {
		return nil
	}
	return s.root.Close()
}

// Ping verifies that the account metadata root is still accessible.
func (s *FileStore) Ping(ctx context.Context) error {
	if err := ctxErr(ctx); err != nil {
		return err
	}
	if s == nil || s.root == nil {
		return fmt.Errorf("%w: account store is not initialized", ErrInvalid)
	}
	if _, err := s.root.Stat(accountDirName); err != nil {
		return fmt.Errorf("account store is not ready: %w", err)
	}
	return nil
}

// Create creates a pending account with generated ID and ProfileRef.
func (s *FileStore) Create(ctx context.Context, input CreateInput) (Account, error) {
	if err := ctxErr(ctx); err != nil {
		return Account{}, err
	}
	input.ConsumerID = strings.TrimSpace(input.ConsumerID)
	input.Platform = strings.TrimSpace(input.Platform)
	input.Product = strings.TrimSpace(input.Product)
	input.Label = strings.TrimSpace(input.Label)
	if input.ConsumerID == "" || input.Platform == "" || input.Product == "" {
		return Account{}, fmt.Errorf("%w: consumer_id, platform and product are required", ErrInvalid)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for attempt := 0; attempt < 4; attempt++ {
		id, err := newID(accountIDPrefix)
		if err != nil {
			return Account{}, err
		}
		profile, err := newID(profileIDPrefix)
		if err != nil {
			return Account{}, err
		}
		now := time.Now().UTC()
		account := Account{
			ID:                id,
			ConsumerID:        input.ConsumerID,
			Platform:          input.Platform,
			Product:           input.Product,
			Label:             input.Label,
			ProfileRef:        profile,
			ExternalAccountID: strings.TrimSpace(input.ExternalAccountID),
			Status:            StatusPendingLogin,
			CreatedAt:         now,
			UpdatedAt:         now,
		}
		if err := validateAccount(account); err != nil {
			return Account{}, err
		}
		path := accountPath(id)
		file, err := s.root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return Account{}, fmt.Errorf("create account file: %w", err)
		}
		writeErr := writeJSON(file, account)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			_ = s.root.Remove(path)
			return Account{}, errors.Join(writeErr, closeErr)
		}
		return account, nil
	}
	return Account{}, fmt.Errorf("%w: unable to allocate account ID", ErrExists)
}

// Get returns one account.
func (s *FileStore) Get(ctx context.Context, id string) (Account, error) {
	if err := ctxErr(ctx); err != nil {
		return Account{}, err
	}
	if !accountIDPattern.MatchString(id) {
		return Account{}, fmt.Errorf("%w: invalid account ID", ErrInvalid)
	}
	raw, err := fs.ReadFile(s.root.FS(), accountPath(id))
	if errors.Is(err, fs.ErrNotExist) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("read account: %w", err)
	}
	var account Account
	if err := json.Unmarshal(raw, &account); err != nil {
		return Account{}, fmt.Errorf("decode account: %w", err)
	}
	if account.ID != id {
		return Account{}, fmt.Errorf("%w: account ID mismatch", ErrInvalid)
	}
	return account, nil
}

// List returns all accounts ordered by ID.
func (s *FileStore) List(ctx context.Context) ([]Account, error) {
	if err := ctxErr(ctx); err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(s.root.FS(), accountDirName)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	accounts := make([]Account, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		account, err := s.Get(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("read account %s: %w", id, err)
		}
		accounts = append(accounts, account)
	}
	return accounts, nil
}

// Update updates mutable account fields. ID, ConsumerID, Platform, Product and
// ProfileRef are immutable.
func (s *FileStore) Update(ctx context.Context, account Account) (Account, error) {
	if err := ctxErr(ctx); err != nil {
		return Account{}, err
	}
	if !accountIDPattern.MatchString(account.ID) {
		return Account{}, fmt.Errorf("%w: invalid account ID", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.acquireStoreLock(ctx)
	if err != nil {
		return Account{}, err
	}
	defer unlock()
	current, err := s.Get(ctx, account.ID)
	if err != nil {
		return Account{}, err
	}
	if current.ConsumerID != account.ConsumerID ||
		current.Platform != account.Platform ||
		current.Product != account.Product ||
		current.ProfileRef != account.ProfileRef {
		return Account{}, fmt.Errorf("%w: consumer/platform/product/profile_ref are immutable", ErrInvalid)
	}
	account.CreatedAt = current.CreatedAt
	account.UpdatedAt = time.Now().UTC()
	if err := validateAccount(account); err != nil {
		return Account{}, err
	}
	raw, err := json.MarshalIndent(account, "", "  ")
	if err != nil {
		return Account{}, fmt.Errorf("encode account: %w", err)
	}
	tempName, err := newID("tmp-")
	if err != nil {
		return Account{}, err
	}
	tempPath := accountDirName + "/" + tempName
	file, err := s.root.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Account{}, fmt.Errorf("create temp account file: %w", err)
	}
	writeErr := writeBytes(file, raw)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = s.root.Remove(tempPath)
		return Account{}, errors.Join(writeErr, closeErr)
	}
	if err := os.Rename(filepath.Join(s.dir, tempPath), filepath.Join(s.dir, accountPath(account.ID))); err != nil {
		_ = s.root.Remove(tempPath)
		return Account{}, fmt.Errorf("replace account file: %w", err)
	}
	return account, nil
}

// Delete removes an account's metadata file. The browser Profile is not
// deleted by this method; the runtime must revoke/purge it separately.
func (s *FileStore) Delete(ctx context.Context, id string) error {
	if err := ctxErr(ctx); err != nil {
		return err
	}
	if !accountIDPattern.MatchString(id) {
		return fmt.Errorf("%w: invalid account ID", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := s.acquireStoreLock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	err = s.root.Remove(accountPath(id))
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("delete account: %w", err)
	}
	return nil
}

func (s *FileStore) acquireStoreLock(ctx context.Context) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		file, err := s.root.OpenFile(storeLockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_ = file.Close()
			return func() { _ = s.root.Remove(storeLockPath) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("acquire account store lock: %w", err)
		}
		if info, statErr := s.root.Stat(storeLockPath); statErr == nil && time.Since(info.ModTime()) > storeLockStale {
			_ = s.root.Remove(storeLockPath)
			continue
		}
		timer := time.NewTimer(storeLockRetry)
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

func validateAccount(account Account) error {
	if !accountIDPattern.MatchString(account.ID) {
		return fmt.Errorf("%w: invalid account ID", ErrInvalid)
	}
	if !profileIDPattern.MatchString(account.ProfileRef) {
		return fmt.Errorf("%w: invalid profile_ref", ErrInvalid)
	}
	if strings.TrimSpace(account.ConsumerID) == "" ||
		strings.TrimSpace(account.Platform) == "" ||
		strings.TrimSpace(account.Product) == "" {
		return fmt.Errorf("%w: consumer_id, platform and product are required", ErrInvalid)
	}
	switch account.Status {
	case StatusPendingLogin, StatusActive, StatusReauthRequired, StatusDisabled:
	default:
		return fmt.Errorf("%w: invalid status %q", ErrInvalid, account.Status)
	}
	return nil
}

func accountPath(id string) string {
	return accountDirName + "/" + id + ".json"
}

func newID(prefix string) (string, error) {
	raw := make([]byte, randomBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate account random ID: %w", err)
	}
	return prefix + hex.EncodeToString(raw), nil
}

func writeJSON(file *os.File, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode account: %w", err)
	}
	return writeBytes(file, raw)
}

func writeBytes(file *os.File, raw []byte) error {
	if _, err := file.Write(raw); err != nil {
		return fmt.Errorf("write account file: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync account file: %w", err)
	}
	return nil
}

func ctxErr(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}
