package storage

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/WillScott73/synapse-bridge-mcp/internal/models"
)

type LocalStore struct {
	mu        sync.Mutex
	LocalPath string
}

// Ensure LocalStore implements the Store interface
var _ Store = (*LocalStore)(nil)

func NewLocalStore(localPath string) *LocalStore {
	return &LocalStore{
		LocalPath: localPath,
	}
}

func (s *LocalStore) Bootstrap(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return os.MkdirAll(s.LocalPath, 0755)
}

func (s *LocalStore) Save(ctx context.Context, relPath string, content []byte, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fullPath := filepath.Join(s.LocalPath, relPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return err
	}
	return os.WriteFile(fullPath, content, 0644)
}

func (s *LocalStore) Append(ctx context.Context, relPath string, content []byte, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fullPath := filepath.Join(s.LocalPath, relPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return err
	}

	f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = f.Write(content)
	return err
}

func (s *LocalStore) Read(relPath string) ([]byte, error) {
	fullPath := filepath.Join(s.LocalPath, relPath)
	return os.ReadFile(fullPath)
}

func (s *LocalStore) List(relDir string) ([]string, error) {
	fullDir := filepath.Join(s.LocalPath, relDir)
	entries, err := os.ReadDir(fullDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() {
			files = append(files, entry.Name())
		}
	}
	return files, nil
}

func (s *LocalStore) Search(ctx context.Context, query string) (string, error) {
	cmd := exec.CommandContext(ctx, "grep", "-r", "-i", query, ".")
	cmd.Dir = s.LocalPath
	out, err := cmd.CombinedOutput()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return "No matches found.", nil
		}
		return "", err
	}
	return string(out), nil
}

func (s *LocalStore) LoadEntity(name string) (*models.GlobalEntity, error) {
	return LoadEntityCommon(s, name)
}
