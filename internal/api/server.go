package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/WillScott73/synapse-bridge-mcp/internal/api/ui"
	"github.com/WillScott73/synapse-bridge-mcp/internal/config"
	"github.com/WillScott73/synapse-bridge-mcp/internal/models"
	"github.com/WillScott73/synapse-bridge-mcp/internal/storage"
	"gopkg.in/yaml.v3"
)

type Server struct {
	cfg   *config.Config
	store storage.Store
	hub   *EventHub
}

func NewServer(cfg *config.Config, store storage.Store) *Server {
	hub := NewEventHub()
	go hub.Run()
	return &Server{
		cfg:   cfg,
		store: store,
		hub:   hub,
	}
}

func (s *Server) Hub() *EventHub {
	return s.hub
}

func (s *Server) Router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/entities", s.handleEntities)
	mux.HandleFunc("/api/projects", s.handleProjects)
	mux.HandleFunc("/api/graph", s.handleGraph)
	mux.HandleFunc("/api/stream", s.handleStream)

	// Serve static UI assets
	mux.Handle("/", ui.Handler())

	return mux
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.store.GetStatus(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	res := map[string]interface{}{
		"profile":             s.cfg.Profile,
		"observation_profile": s.cfg.ObservationProfile,
		"last_sync":           status.LastSync,
		"head_hash":           status.HeadHash,
		"store":               s.cfg.StoreType,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func (s *Server) handleEntities(w http.ResponseWriter, r *http.Request) {
	files, err := s.store.List("global")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var entities []models.GlobalEntity
	for _, f := range files {
		if !strings.HasSuffix(f, ".jsonl") {
			continue
		}
		name := strings.TrimSuffix(f, ".jsonl")
		entity, err := s.store.LoadEntity(name)
		if err != nil {
			continue
		}
		entities = append(entities, *entity)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entities)
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	files, err := s.store.List("projects")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var projects []models.ProjectFrontmatter
	for _, f := range files {
		if !strings.HasSuffix(f, ".md") {
			continue
		}
		data, err := s.store.Read(filepath.Join("projects", f))
		if err != nil {
			continue
		}

		// Extract frontmatter
		parts := strings.SplitN(string(data), "---", 3)
		if len(parts) < 3 {
			continue
		}

		var pm models.ProjectFrontmatter
		if err := yaml.Unmarshal([]byte(parts[1]), &pm); err == nil {
			if pm.ProjectID == "" {
				pm.ProjectID = strings.TrimSuffix(f, ".md")
			}
			projects = append(projects, pm)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(projects)
}

func (s *Server) handleGraph(w http.ResponseWriter, r *http.Request) {
	res, err := storage.BuildGraphData(s.store)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}
