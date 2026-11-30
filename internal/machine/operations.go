package machine

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/internal/storage"
	"github.com/MosetiReagan/runstead/pkg/api"
)

var ErrOperationNotFound = errors.New("operation not found")

func validOperationKey(key string) bool {
	bytes, err := hex.DecodeString(key)
	return err == nil && len(bytes) == 32
}

func (s *Store) operationPath(id, key string) string {
	return filepath.Join(s.root, "operations", id, key+".json")
}

func (s *Store) Operation(ctx context.Context, id, keyHash string) (api.Operation, error) {
	var op api.Operation
	if !security.ID(id) || !validOperationKey(keyHash) {
		return op, ErrOperationNotFound
	}
	data, err := os.ReadFile(s.operationPath(id, keyHash))
	if errors.Is(err, os.ErrNotExist) {
		return op, ErrOperationNotFound
	}
	if err != nil {
		return op, err
	}
	if err := json.Unmarshal(data, &op); err != nil {
		return op, err
	}
	if op.KeyHash != keyHash {
		return op, errors.New("operation record key mismatch")
	}
	return op, nil
}

func (s *Store) SaveOperation(ctx context.Context, id string, op api.Operation) error {
	if !security.ID(id) || !validOperationKey(op.KeyHash) || !security.ID(op.ID) ||
		(op.Status != "SUCCEEDED" && op.Status != "FAILED") {
		return errors.New("invalid completed operation")
	}
	dir := filepath.Dir(s.operationPath(id, op.KeyHash))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// The parent entries must survive a crash along with the operation file.
	if err := storage.SyncDirectory(s.root); err != nil {
		return err
	}
	if err := storage.SyncDirectory(filepath.Dir(dir)); err != nil {
		return err
	}
	data, err := json.Marshal(op)
	if err != nil {
		return err
	}
	return storage.WritePrivateFile(s.operationPath(id, op.KeyHash), data)
}

func (s *Store) Operations(ctx context.Context, id string, limit int) ([]api.Operation, error) {
	result := []api.Operation{}
	if !security.ID(id) || limit < 1 || limit > 500 {
		return nil, errors.New("invalid operation history request")
	}
	entries, err := os.ReadDir(filepath.Dir(s.operationPath(id, "")))
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		key, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok {
			continue
		}
		op, err := s.Operation(ctx, id, key)
		if err != nil {
			return nil, err
		}
		op.KeyHash = ""
		result = append(result, op)
	}
	slices.SortFunc(result, func(a, b api.Operation) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	return result[:min(limit, len(result))], nil
}
