package storage

import (
	"context"
	"strings"
	"time"
)

// Status represents the operational status of the store
type Status struct {
	LastSync time.Time `json:"last_sync"`
	HeadHash string    `json:"head_hash"`
}

// GetStatus returns the current status of the Git repository
func (s *GitStore) GetStatus(ctx context.Context) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var status Status
	
	// Get last sync time (last pull)
	// For now we'll use the current time if we can't find a better way, 
	// but normally we'd track this in the struct.
	// Actually, let's just get the last commit time of HEAD
	cmd := s.gitCmd(ctx, "log", "-1", "--format=%cI")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(string(out)))
		if parseErr == nil {
			status.LastSync = t
		}
	}

	// Get HEAD hash
	cmd = s.gitCmd(ctx, "rev-parse", "HEAD")
	out, err = cmd.CombinedOutput()
	if err == nil {
		status.HeadHash = strings.TrimSpace(string(out))
	}

	return status, nil
}

// GetStatus for LocalStore (minimal info)
func (s *LocalStore) GetStatus(ctx context.Context) (Status, error) {
	return Status{
		LastSync: time.Now(),
		HeadHash: "local-mode",
	}, nil
}
