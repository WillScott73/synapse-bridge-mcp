package storage

import (
	"context"
	"github.com/WillScott73/synapse-bridge-mcp/internal/models"
)

// Store defines the interface for a knowledge backing store.
type Store interface {
	// Bootstrap initializes the store (e.g., git clone).
	Bootstrap(ctx context.Context) error

	// Save writes content to a relative path and persists it (e.g., commit and push).
	Save(ctx context.Context, relPath string, content []byte, message string) error

	// Append writes a single JSONL record to an existing or new file using append semantics.
	Append(ctx context.Context, relPath string, content []byte, message string) error

	// Read retrieves the raw content from a relative path.
	Read(relPath string) ([]byte, error)

	// List returns the names of all non-directory files in a relative path.
	List(relDir string) ([]string, error)

	// Search performs a content-based search across the store.
	Search(ctx context.Context, query string) (string, error)

	// GetStatus returns the operational status of the store.
	GetStatus(ctx context.Context) (Status, error)

	// LoadEntity parses a JSONL entity from the store.
	LoadEntity(name string) (*models.GlobalEntity, error)
}
