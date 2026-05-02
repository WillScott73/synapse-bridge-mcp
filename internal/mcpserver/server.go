package mcpserver

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/WillScott73/synapse-bridge-mcp/internal/config"
	"github.com/WillScott73/synapse-bridge-mcp/internal/gitstore"
	"github.com/WillScott73/synapse-bridge-mcp/internal/tools"
	"github.com/mark3labs/mcp-go/server"
)

func Serve() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	store := gitstore.NewGitStore(cfg.RepoURL, cfg.LocalPath, cfg.SSHKeyPath, cfg.KnownHostsPath)
	
	ctx := context.Background()
	if err := store.Bootstrap(ctx); err != nil {
		log.Fatalf("failed to bootstrap git store: %v", err)
	}

	s := server.NewMCPServer(
		"synapse-bridge-mcp",
		"1.0.0",
		server.WithLogging(),
	)

	tools.Register(s, cfg, store)

	fmt.Fprintf(os.Stderr, "synapse-bridge-mcp MCP server starting with profile %s\n", cfg.Profile)
	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
