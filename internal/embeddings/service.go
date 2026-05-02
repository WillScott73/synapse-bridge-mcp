package embeddings

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ErrUnavailable = errors.New("embeddings are unavailable")

type Embedder interface {
	EmbedMany(ctx context.Context, texts []string) ([][]float64, error)
	Model() string
}

type Service struct {
	provider Embedder
	cache    *cacheStore
	model    string
}

func NewFromEnv() *Service {
	apiKey := strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	if apiKey == "" {
		return nil
	}

	model := strings.TrimSpace(os.Getenv("OPENAI_EMBEDDING_MODEL"))
	if model == "" {
		model = "text-embedding-3-small"
	}

	baseURL := strings.TrimSpace(os.Getenv("OPENAI_BASE_URL"))
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}

	var dimensions *int
	if raw := strings.TrimSpace(os.Getenv("OPENAI_EMBEDDING_DIMS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			dimensions = &n
		}
	}

	cache, err := newCacheStore()
	if err != nil {
		cache = &cacheStore{path: defaultCachePath(), entries: make(map[string][]float64)}
	}

	return &Service{
		provider: &openAIProvider{
			apiKey:     apiKey,
			baseURL:    baseURL,
			model:      model,
			dimensions: dimensions,
			client: &http.Client{
				Timeout: 30 * time.Second,
			},
		},
		cache: cache,
		model: model,
	}
}

func (s *Service) Model() string {
	if s == nil || s.provider == nil {
		return ""
	}
	return s.model
}

func (s *Service) EmbedMany(ctx context.Context, texts []string) ([][]float64, error) {
	if s == nil || s.provider == nil {
		return nil, ErrUnavailable
	}
	if len(texts) == 0 {
		return [][]float64{}, nil
	}

	results := make([][]float64, len(texts))
	type pending struct {
		key  string
		text string
		idxs []int
	}

	pendingByKey := make(map[string]*pending)
	for i, text := range texts {
		key := s.cacheKey(text)
		if vec, ok := s.cache.Get(key); ok {
			results[i] = vec
			continue
		}
		if existing, ok := pendingByKey[key]; ok {
			existing.idxs = append(existing.idxs, i)
			continue
		}
		pendingByKey[key] = &pending{
			key:  key,
			text: text,
			idxs: []int{i},
		}
	}

	if len(pendingByKey) > 0 {
		pending := make([]*pending, 0, len(pendingByKey))
		inputs := make([]string, 0, len(pendingByKey))
		for _, item := range pendingByKey {
			pending = append(pending, item)
			inputs = append(inputs, item.text)
		}

		vectors, err := s.provider.EmbedMany(ctx, inputs)
		if err != nil {
			return nil, err
		}
		if len(vectors) != len(inputs) {
			return nil, fmt.Errorf("embedding provider returned %d vectors for %d inputs", len(vectors), len(inputs))
		}

		cacheUpdates := make(map[string][]float64, len(pending))
		for i, item := range pending {
			vec := vectors[i]
			cacheUpdates[item.key] = vec
			for _, idx := range item.idxs {
				results[idx] = vec
			}
		}
		_ = s.cache.SetMany(cacheUpdates)
	}

	return results, nil
}

func (s *Service) Similarities(ctx context.Context, query string, candidates []string) ([]float64, error) {
	if s == nil || s.provider == nil {
		return nil, ErrUnavailable
	}
	inputs := make([]string, 0, len(candidates)+1)
	inputs = append(inputs, query)
	inputs = append(inputs, candidates...)
	vectors, err := s.EmbedMany(ctx, inputs)
	if err != nil {
		return nil, err
	}
	if len(vectors) == 0 {
		return nil, nil
	}

	queryVec := vectors[0]
	scores := make([]float64, 0, len(candidates))
	for _, vec := range vectors[1:] {
		scores = append(scores, CosineSimilarity(queryVec, vec))
	}
	return scores, nil
}

func (s *Service) cacheKey(text string) string {
	sum := sha256.Sum256([]byte(s.model + "\n" + strings.TrimSpace(text)))
	return hex.EncodeToString(sum[:])
}

type cacheStore struct {
	mu      sync.Mutex
	path    string
	entries map[string][]float64
}

type cacheFile struct {
	Entries map[string][]float64 `json:"entries"`
}

func newCacheStore() (*cacheStore, error) {
	path := defaultCachePath()
	c := &cacheStore{
		path:    path,
		entries: make(map[string][]float64),
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}
		return c, err
	}

	var file cacheFile
	if err := json.Unmarshal(data, &file); err != nil {
		return c, err
	}
	if file.Entries != nil {
		c.entries = file.Entries
	}
	return c, nil
}

func defaultCachePath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "synapse-bridge-mcp", "embeddings-cache.json")
}

func (c *cacheStore) Get(key string) ([]float64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	vec, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	return append([]float64(nil), vec...), true
}

func (c *cacheStore) SetMany(entries map[string][]float64) error {
	if c == nil || len(entries) == 0 {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string][]float64)
	}
	for key, vec := range entries {
		c.entries[key] = append([]float64(nil), vec...)
	}

	if err := os.MkdirAll(filepath.Dir(c.path), 0755); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(cacheFile{Entries: c.entries}, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, payload, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

type openAIProvider struct {
	apiKey     string
	baseURL    string
	model      string
	dimensions *int
	client     *http.Client
}

func (p *openAIProvider) Model() string {
	return p.model
}

func (p *openAIProvider) EmbedMany(ctx context.Context, texts []string) ([][]float64, error) {
	if len(texts) == 0 {
		return [][]float64{}, nil
	}
	reqBody := map[string]any{
		"model":           p.model,
		"input":           texts,
		"encoding_format": "float",
		"dimensions":      nil,
		"user":            nil,
	}
	if p.dimensions != nil {
		reqBody["dimensions"] = *p.dimensions
	} else {
		delete(reqBody, "dimensions")
	}
	delete(reqBody, "user")

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	endpoint := strings.TrimRight(p.baseURL, "/") + "/v1/embeddings"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("openai embeddings request failed: %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}

	vectors := make([][]float64, len(out.Data))
	for _, item := range out.Data {
		if item.Index < 0 || item.Index >= len(vectors) {
			continue
		}
		vectors[item.Index] = item.Embedding
	}
	return vectors, nil
}

func CosineSimilarity(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	var dot, magA, magB float64
	for i := 0; i < n; i++ {
		dot += a[i] * b[i]
		magA += a[i] * a[i]
		magB += b[i] * b[i]
	}
	if magA == 0 || magB == 0 {
		return 0
	}
	return dot / (math.Sqrt(magA) * math.Sqrt(magB))
}
