package storage

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/WillScott73/synapse-bridge-mcp/internal/models"
)

type GitStore struct {
	mu             sync.Mutex
	RepoURL        string
	LocalPath      string
	SSHKeyPath     string
	KnownHostsPath string
}

// Ensure GitStore implements the Store interface
var _ Store = (*GitStore)(nil)

func NewGitStore(repoURL, localPath, sshKeyPath, knownHostsPath string) *GitStore {
	return &GitStore{
		RepoURL:        repoURL,
		LocalPath:      localPath,
		SSHKeyPath:     sshKeyPath,
		KnownHostsPath: knownHostsPath,
	}
}

func (s *GitStore) gitCmd(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = s.LocalPath
	cmd.Env = os.Environ()
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0")
	if s.SSHKeyPath != "" && (strings.HasPrefix(s.RepoURL, "ssh://") || strings.HasPrefix(s.RepoURL, "git@")) {
		sshCmd := fmt.Sprintf(
			"ssh -i %s -o UserKnownHostsFile=%s -o BatchMode=yes -o StrictHostKeyChecking=yes",
			strconv.Quote(s.SSHKeyPath),
			strconv.Quote(s.KnownHostsPath),
		)
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_SSH_COMMAND=%s", sshCmd))
	}
	return cmd
}

func (s *GitStore) Bootstrap(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := os.Stat(s.LocalPath); os.IsNotExist(err) {
		parent := filepath.Dir(s.LocalPath)
		if err := os.MkdirAll(parent, 0755); err != nil {
			return err
		}
		// Need to run clone outside LocalPath
		cmd := exec.CommandContext(ctx, "git", "clone", s.RepoURL, s.LocalPath)
		cmd.Env = os.Environ()
		cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0")
		if s.SSHKeyPath != "" && (strings.HasPrefix(s.RepoURL, "ssh://") || strings.HasPrefix(s.RepoURL, "git@")) {
			sshCmd := fmt.Sprintf(
				"ssh -i %s -o UserKnownHostsFile=%s -o BatchMode=yes -o StrictHostKeyChecking=yes",
				strconv.Quote(s.SSHKeyPath),
				strconv.Quote(s.KnownHostsPath),
			)
			cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_SSH_COMMAND=%s", sshCmd))
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git clone failed: %v, output: %s", err, string(out))
		}
	}
	return nil
}

func (s *GitStore) Append(ctx context.Context, relPath string, content []byte, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if out, err := s.gitCmd(ctx, "pull", "--rebase", "--autostash").CombinedOutput(); err != nil {
		return fmt.Errorf("git pull failed: %v, output: %s", err, string(out))
	}

	fullPath := filepath.Join(s.LocalPath, relPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return err
	}

	f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	if _, err := f.Write(content); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	if out, err := s.gitCmd(ctx, "add", relPath).CombinedOutput(); err != nil {
		return fmt.Errorf("git add failed: %v, output: %s", err, string(out))
	}

	if out, err := s.gitCmd(ctx, "commit", "-m", message).CombinedOutput(); err != nil {
		if !strings.Contains(string(out), "nothing to commit") {
			return fmt.Errorf("git commit failed: %v, output: %s", err, string(out))
		}
	} else {
		if out, err := s.gitCmd(ctx, "push").CombinedOutput(); err != nil {
			return fmt.Errorf("git push failed: %v, output: %s", err, string(out))
		}
	}

	return nil
}

func (s *GitStore) Save(ctx context.Context, relPath string, content []byte, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 1. Pull rebase autostash
	if out, err := s.gitCmd(ctx, "pull", "--rebase", "--autostash").CombinedOutput(); err != nil {
		return fmt.Errorf("git pull failed: %v, output: %s", err, string(out))
	}

	// 2. Write file
	fullPath := filepath.Join(s.LocalPath, relPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(fullPath, content, 0644); err != nil {
		return err
	}

	// 3. Add, commit, push
	if out, err := s.gitCmd(ctx, "add", ".").CombinedOutput(); err != nil {
		return fmt.Errorf("git add failed: %v, output: %s", err, string(out))
	}

	// Commit might fail if there are no changes, check for that
	commitCmd := s.gitCmd(ctx, "commit", "-m", message)
	if out, err := commitCmd.CombinedOutput(); err != nil {
		if !strings.Contains(string(out), "nothing to commit") {
			return fmt.Errorf("git commit failed: %v, output: %s", err, string(out))
		}
	} else {
		// Only push if commit succeeded
		if out, err := s.gitCmd(ctx, "push").CombinedOutput(); err != nil {
			return fmt.Errorf("git push failed: %v, output: %s", err, string(out))
		}
	}

	return nil
}

func (s *GitStore) Read(relPath string) ([]byte, error) {
	fullPath := filepath.Join(s.LocalPath, relPath)
	return os.ReadFile(fullPath)
}

func (s *GitStore) List(relDir string) ([]string, error) {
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

func (s *GitStore) Search(ctx context.Context, query string) (string, error) {
	// Simple grep search
	cmd := exec.CommandContext(ctx, "grep", "-r", "-i", query, ".")
	cmd.Dir = s.LocalPath
	out, err := cmd.CombinedOutput()
	if err != nil {
		// grep returns exit code 1 if no matches, which is not an error for us
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return "No matches found.", nil
		}
		return "", err
	}
	return string(out), nil
}

func (s *GitStore) LoadEntity(name string) (*models.GlobalEntity, error) {
	return LoadEntityCommon(s, name)
}
