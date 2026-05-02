package mcpserver

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/WillScott73/synapse-bridge-mcp/internal/api"
	"github.com/WillScott73/synapse-bridge-mcp/internal/config"
	"github.com/WillScott73/synapse-bridge-mcp/internal/storage"
	"github.com/WillScott73/synapse-bridge-mcp/internal/tools"
	"github.com/fsnotify/fsnotify"
	"github.com/mark3labs/mcp-go/server"
)

func Serve() {
	dashOnly := flag.Bool("dashboard", false, "Start in dashboard-only mode (no MCP)")
	flag.Parse()

	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	var store storage.Store
	switch cfg.StoreType {
	case "local":
		store = storage.NewLocalStore(cfg.LocalPath)
	case "obsidian":
		store = storage.NewObsidianStore(cfg.LocalPath)
	default:
		store = storage.NewGitStore(cfg.RepoURL, cfg.LocalPath, cfg.SSHKeyPath, cfg.KnownHostsPath)
	}

	ctx := context.Background()
	if err := store.Bootstrap(ctx); err != nil {
		log.Fatalf("failed to bootstrap store: %v", err)
	}

	apiPort := os.Getenv("SYNAPSE_API_PORT")
	enableAPI := apiPort == "" || (apiPort != "0" && strings.ToLower(apiPort) != "disabled")
	if apiPort == "" {
		apiPort = "9091"
	}

	var apiServer *api.Server
	if enableAPI {
		// Start API server for dashboard
		apiServer = api.NewServer(cfg, store)
		go func() {
			addr := "0.0.0.0:" + apiPort
			fmt.Fprintf(os.Stderr, "API server starting on %s\n", addr)
			if err := http.ListenAndServe(addr, apiServer.Router()); err != nil {
				fmt.Fprintf(os.Stderr, "API server failed: %v\n", err)
			}
		}()

		// Start FS Watcher for Real-Time Sync
		go startWatcher(cfg.LocalPath, apiServer.Hub())
	} else {
		fmt.Fprintf(os.Stderr, "API server disabled via SYNAPSE_API_PORT=%s\n", apiPort)
	}

	if *dashOnly {
		fmt.Fprintf(os.Stderr, "synapse-bridge-mcp running in Dashboard-only mode\n")
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		return
	}

	s := server.NewMCPServer(
		"synapse-bridge-mcp",
		"1.0.0",
		server.WithInstructions(serverInstructions(cfg)),
		server.WithLogging(),
	)

	tools.Register(s, cfg, store)

	fmt.Fprintf(os.Stderr, "synapse-bridge-mcp MCP server starting with profile %s (store: %s)\n", cfg.Profile, cfg.StoreType)
	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

func serverInstructions(cfg *config.Config) string {
	profile := cfg.Profile
	if strings.TrimSpace(profile) == "" {
		profile = "home-office-client"
	}

	return strings.Join([]string{
		"Synapse Bridge is a Git-backed shared memory MCP server for team-wide knowledge capture.",
		"Global memories are stored as JSONL entities: line 0 is metadata, later lines are observations.",
		"Project notes are Markdown files under /projects and are append-oriented journal entries.",
		"Use store_global_fact or add_observations to append new observations.",
		"Use supersede_global_fact when a memory is wrong; preserve history and append a correction record.",
		"Use amend_metadata only to repair line 0 metadata such as keywords and related_entities.",
		"Use map_relationship or create_relations to add explicit links between entities.",
		"Use create_entities or add_observations for batch ingestion when multiple records arrive together.",
		"Use search_nodes for read-only discovery and open_nodes to inspect specific nodes in detail.",
		"Use rebuild_embeddings_cache when you want to prewarm the local semantic cache after a restart or model change.",
		"Default identity values are author=willscott73 and profile=" + profile + ".",
		"Default source is gemini-3-flash unless the client overrides it.",
		"Never silently delete or rewrite history unless the operator explicitly requests migration or repair.",
	}, "\n")
}

func startWatcher(root string, hub *api.EventHub) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to start fs watcher: %v\n", err)
		return
	}
	defer watcher.Close()

	// Watch /global and /projects
	globalPath := filepath.Join(root, "global")
	projectsPath := filepath.Join(root, "projects")
	if err := os.MkdirAll(globalPath, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create %s: %v\n", globalPath, err)
		return
	}
	if err := os.MkdirAll(projectsPath, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create %s: %v\n", projectsPath, err)
		return
	}

	if err := watcher.Add(globalPath); err != nil {
		fmt.Fprintf(os.Stderr, "failed to watch %s: %v\n", globalPath, err)
	}
	if err := watcher.Add(projectsPath); err != nil {
		fmt.Fprintf(os.Stderr, "failed to watch %s: %v\n", projectsPath, err)
	}

	fmt.Fprintf(os.Stderr, "FS Watcher active on %s and %s\n", globalPath, projectsPath)

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			if event.Op&fsnotify.Write == fsnotify.Write || event.Op&fsnotify.Create == fsnotify.Create {
				// Broadcast update event
				eventType := api.EventEntityUpdate
				if strings.Contains(event.Name, string(filepath.Separator)+"projects"+string(filepath.Separator)) {
					eventType = api.EventProjectUpdate
				}

				hub.Broadcast(api.Event{
					Type: eventType,
					Payload: map[string]string{
						"path": event.Name,
						"name": filepath.Base(event.Name),
					},
				})
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			fmt.Fprintf(os.Stderr, "watcher error: %v\n", err)
		}
	}
}
