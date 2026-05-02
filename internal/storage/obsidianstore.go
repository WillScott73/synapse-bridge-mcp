package storage

import (
	"context"
)

// ObsidianStore is a specialized version of LocalStore that assumes an Obsidian vault.
// It uses the same interface but could be extended with Obsidian-specific logic 
// like [[link]] resolution or template management.
type ObsidianStore struct {
	*LocalStore
}

// Ensure ObsidianStore implements the Store interface
var _ Store = (*ObsidianStore)(nil)

func NewObsidianStore(vaultPath string) *ObsidianStore {
	return &ObsidianStore{
		LocalStore: NewLocalStore(vaultPath),
	}
}

func (s *ObsidianStore) Bootstrap(ctx context.Context) error {
	// Obsidian vaults usually already exist, but we ensure the structure matches
	if err := s.LocalStore.Bootstrap(ctx); err != nil {
		return err
	}
	return nil
}
