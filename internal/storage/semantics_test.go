package storage

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/WillScott73/synapse-bridge-mcp/internal/models"
)

type memoryStore struct {
	files map[string][]byte
}

func newMemoryStore() *memoryStore {
	return &memoryStore{files: make(map[string][]byte)}
}

func (m *memoryStore) Bootstrap(context.Context) error { return nil }

func (m *memoryStore) Save(_ context.Context, relPath string, content []byte, _ string) error {
	m.files[filepath.Clean(relPath)] = append([]byte(nil), content...)
	return nil
}

func (m *memoryStore) Append(_ context.Context, relPath string, content []byte, _ string) error {
	m.files[filepath.Clean(relPath)] = append(m.files[filepath.Clean(relPath)], content...)
	return nil
}

func (m *memoryStore) Read(relPath string) ([]byte, error) {
	if data, ok := m.files[filepath.Clean(relPath)]; ok {
		return append([]byte(nil), data...), nil
	}
	return nil, errors.New("not found")
}

func (m *memoryStore) List(relDir string) ([]string, error) {
	prefix := filepath.Clean(relDir) + string(filepath.Separator)
	items := make([]string, 0)
	for path := range m.files {
		if strings.HasPrefix(path, prefix) {
			items = append(items, strings.TrimPrefix(path, prefix))
		}
	}
	sort.Strings(items)
	return items, nil
}

func (m *memoryStore) Search(context.Context, string) (string, error) { return "", nil }

func (m *memoryStore) GetStatus(context.Context) (Status, error) { return Status{}, nil }

func (m *memoryStore) LoadEntity(name string) (*models.GlobalEntity, error) {
	relPath := filepath.Join("global", name+".jsonl")
	data, err := m.Read(relPath)
	if err != nil {
		return nil, err
	}
	entity := &models.GlobalEntity{Name: name}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if i == 0 {
			if err := json.Unmarshal([]byte(line), &entity.Metadata); err != nil {
				return nil, err
			}
			continue
		}
		var fact models.Fact
		if err := json.Unmarshal([]byte(line), &fact); err == nil {
			entity.Facts = append(entity.Facts, fact)
		}
	}
	return entity, nil
}

func TestSuggestLinksUsesNamesAndObservations(t *testing.T) {
	store := newMemoryStore()
	processor := NewProcessor(store)
	ctx := context.Background()

	addEntity(t, store, &models.GlobalEntity{
		Name:     "Caddy",
		Metadata: models.NewMetadata("Caddy", "Proxy"),
		Facts: []models.Fact{
			models.NewFact(models.TypeFact, "Reverse proxy handles HTTPS and SSE streams.", "gemini-3-flash", "willscott73", "home-office-client"),
		},
	})
	addEntity(t, store, &models.GlobalEntity{
		Name:     "SSEHub",
		Metadata: models.NewMetadata("SSEHub", "Stream"),
		Facts: []models.Fact{
			models.NewFact(models.TypeFact, "Handles server-sent events for live updates.", "gemini-3-flash", "willscott73", "home-office-client"),
		},
	})
	addEntity(t, store, &models.GlobalEntity{
		Name:     "Noise",
		Metadata: models.NewMetadata("Noise", "Other"),
		Facts: []models.Fact{
			models.NewFact(models.TypeFact, "Backups only.", "gemini-3-flash", "willscott73", "home-office-client"),
		},
	})

	links, err := processor.SuggestLinks(ctx, "Need server-sent events through the reverse proxy", "MemoryCore")
	if err != nil {
		t.Fatalf("SuggestLinks returned error: %v", err)
	}

	if !contains(links, "Caddy") {
		t.Fatalf("expected Caddy to be suggested, got %v", links)
	}
	if !contains(links, "SSEHub") {
		t.Fatalf("expected SSEHub to be suggested from name/observation overlap, got %v", links)
	}
	if contains(links, "Noise") {
		t.Fatalf("did not expect Noise to be suggested, got %v", links)
	}
}

func TestSuggestLinksUsesEmbeddingsWhenLexicalOverlapIsWeak(t *testing.T) {
	store := newMemoryStore()
	processor := NewProcessorWithEmbedder(store, fakeEmbedder{
		vectors: map[string][]float64{
			"moon":     []float64{1, 0},
			"Alpha":    []float64{1, 0},
			"Beta":     []float64{0, 1},
			"Alpha  ":  []float64{1, 0},
			"Beta  ":   []float64{0, 1},
			"Alpha   ": []float64{1, 0},
		},
	})

	addEntity(t, store, &models.GlobalEntity{
		Name:     "Alpha",
		Metadata: models.NewMetadata("Alpha", "Team"),
	})
	addEntity(t, store, &models.GlobalEntity{
		Name:     "Beta",
		Metadata: models.NewMetadata("Beta", "Team"),
	})

	links, err := processor.SuggestLinks(context.Background(), "moon", "MemoryCore")
	if err != nil {
		t.Fatalf("SuggestLinks returned error: %v", err)
	}
	if !contains(links, "Alpha") {
		t.Fatalf("expected Alpha to be suggested from embeddings, got %v", links)
	}
	if contains(links, "Beta") {
		t.Fatalf("did not expect Beta to be suggested, got %v", links)
	}
}

func TestBuildGraphDataAddsSemanticLinks(t *testing.T) {
	store := newMemoryStore()

	addEntity(t, store, &models.GlobalEntity{
		Name:     "Caddy",
		Metadata: models.NewMetadata("Caddy", "Proxy"),
		Facts: []models.Fact{
			models.NewFact(models.TypeFact, "Reverse proxy handles HTTPS and SSE streams.", "gemini-3-flash", "willscott73", "home-office-client"),
		},
	})
	addEntity(t, store, &models.GlobalEntity{
		Name:     "Traefik",
		Metadata: models.NewMetadata("Traefik", "Proxy"),
		Facts: []models.Fact{
			models.NewFact(models.TypeFact, "Reverse proxy handles ingress and routing.", "gemini-3-flash", "willscott73", "home-office-client"),
		},
	})

	graph, err := BuildGraphData(store)
	if err != nil {
		t.Fatalf("BuildGraphData returned error: %v", err)
	}

	if !hasLink(graph.Links, "Caddy", "Traefik", "semantic_overlap") {
		t.Fatalf("expected semantic_overlap link between Caddy and Traefik, got %#v", graph.Links)
	}
}

type fakeEmbedder struct {
	vectors map[string][]float64
}

func (f fakeEmbedder) Model() string { return "fake" }

func (f fakeEmbedder) EmbedMany(_ context.Context, texts []string) ([][]float64, error) {
	out := make([][]float64, len(texts))
	for i, text := range texts {
		vec, ok := f.vectors[text]
		if !ok {
			trimmed := strings.TrimSpace(text)
			vec, ok = f.vectors[trimmed]
		}
		if !ok {
			lower := strings.ToLower(text)
			switch {
			case strings.Contains(lower, "moon"):
				vec = []float64{1, 0}
			case strings.Contains(lower, "alpha"):
				vec = []float64{1, 0}
			case strings.Contains(lower, "beta"):
				vec = []float64{0, 1}
			default:
				vec = []float64{0, 0}
			}
		}
		out[i] = append([]float64(nil), vec...)
	}
	return out, nil
}

func addEntity(t *testing.T, store *memoryStore, entity *models.GlobalEntity) {
	t.Helper()
	data, err := entity.Serialize()
	if err != nil {
		t.Fatalf("Serialize() failed: %v", err)
	}
	store.files[filepath.Join("global", entity.Name+".jsonl")] = data
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func hasLink(links []GraphLink, source, target, kind string) bool {
	for _, link := range links {
		if link.Source == source && link.Target == target && link.Kind == kind {
			return true
		}
		if link.Source == target && link.Target == source && link.Kind == kind {
			return true
		}
	}
	return false
}
