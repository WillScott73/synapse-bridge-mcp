package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"sort"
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
	entityFiles, _ := s.store.List("global")
	projectFiles, _ := s.store.List("projects")

	type Node struct {
		ID    string  `json:"id"`
		Group string  `json:"group"`
		Type  string  `json:"type"`
		X     float64 `json:"x,omitempty"`
		Y     float64 `json:"y,omitempty"`
	}
	type Link struct {
		Source string `json:"source"`
		Target string `json:"target"`
		Value  int    `json:"value"`
		Kind   string `json:"kind"`
	}
	type GraphData struct {
		Nodes []Node `json:"nodes"`
		Links []Link `json:"links"`
	}

	res := GraphData{
		Nodes: make([]Node, 0),
		Links: make([]Link, 0),
	}

	// Pseudo-random spread for initial coordinates to prevent singularity
	spread := func(i int) float64 {
		return float64((i*137)%500) - 250.0
	}

	entityKeywords := make(map[string][]string)
	linkIndex := make(map[string]int)
	addLink := func(source, target, kind string, value int) {
		key := source + "|" + target + "|" + kind
		if existing, ok := linkIndex[key]; ok {
			linkIndex[key] = existing + value
		} else {
			linkIndex[key] = value
		}
	}

	i := 0
	for _, f := range entityFiles {
		if !strings.HasSuffix(f, ".jsonl") {
			continue
		}
		name := strings.TrimSuffix(f, ".jsonl")
		entity, err := s.store.LoadEntity(name)
		if err != nil {
			continue
		}

		res.Nodes = append(res.Nodes, Node{ID: name, Group: "global", Type: entity.Metadata.EntityType, X: spread(i), Y: spread(i + 1)})
		entityKeywords[name] = entity.Metadata.Keywords

		for _, rel := range entity.Metadata.RelatedEntities {
			addLink(name, rel, "declared", 3)
		}
		i++
	}

	keywordToEntities := make(map[string][]string)
	for entityName, keywords := range entityKeywords {
		for _, keyword := range keywords {
			keywordToEntities[keyword] = append(keywordToEntities[keyword], entityName)
		}
	}
	for _, entities := range keywordToEntities {
		if len(entities) < 2 {
			continue
		}
		sort.Strings(entities)
		for i := 0; i < len(entities); i++ {
			for j := i + 1; j < len(entities); j++ {
				addLink(entities[i], entities[j], "shared_keyword", 1)
			}
		}
	}

	for _, f := range projectFiles {
		if !strings.HasSuffix(f, ".md") {
			continue
		}
		name := strings.TrimSuffix(f, ".md")
		data, err := s.store.Read(filepath.Join("projects", f))
		if err != nil {
			continue
		}

		parts := strings.SplitN(string(data), "---", 3)
		if len(parts) < 3 {
			continue
		}

		var pm models.ProjectFrontmatter
		yaml.Unmarshal([]byte(parts[1]), &pm)
		if pm.ProjectID == "" {
			pm.ProjectID = name
		}

		res.Nodes = append(res.Nodes, Node{ID: pm.ProjectID, Group: "project", Type: pm.Status, X: spread(i), Y: spread(i + 1)})

		content := strings.ToLower(parts[2])
		for entityName, keywords := range entityKeywords {
			match := 0
			for _, k := range keywords {
				if strings.Contains(content, strings.ToLower(k)) {
					match++
				}
			}
			if match > 0 {
				addLink(pm.ProjectID, entityName, "project_keyword", match)
			}
		}
		i++
	}

	for key, value := range linkIndex {
		parts := strings.SplitN(key, "|", 3)
		if len(parts) != 3 {
			continue
		}
		res.Links = append(res.Links, Link{
			Source: parts[0],
			Target: parts[1],
			Kind:   parts[2],
			Value:  value,
		})
	}
	sort.SliceStable(res.Links, func(i, j int) bool {
		if res.Links[i].Source == res.Links[j].Source {
			if res.Links[i].Target == res.Links[j].Target {
				return res.Links[i].Kind < res.Links[j].Kind
			}
			return res.Links[i].Target < res.Links[j].Target
		}
		return res.Links[i].Source < res.Links[j].Source
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}
