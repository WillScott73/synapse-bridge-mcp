package models

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ObservationType defines the valid types for facts
type ObservationType string

const (
	TypeFact     ObservationType = "fact"
	TypeDecision ObservationType = "decision"
	TypeTask     ObservationType = "task"
	TypeConfig   ObservationType = "config"
	TypeIncident ObservationType = "incident"
)

// ProjectFrontmatter defines the YAML/JSON frontmatter for files in /projects
type ProjectFrontmatter struct {
	ProjectID  string `yaml:"project_id" json:"project_id"`
	Author     string `yaml:"author"     json:"author"`
	Date       string `yaml:"date"       json:"date"`
	Status     string `yaml:"status"     json:"status"`
	Confidence string `yaml:"confidence" json:"confidence"`
}

// GlobalMetadata defines the metadata structure for JSONL entities (Line Zero)
type GlobalMetadata struct {
	Type            string   `json:"type"` // Always "metadata"
	Name            string   `json:"name"`
	EntityType      string   `json:"entity_type"`
	Keywords        []string `json:"keywords"`
	LastUpdated     string   `json:"last_updated"`
	RelatedEntities []string `json:"related_entities"`
}

// GlobalEntity defines the full structure of an entity for API consumption.
type GlobalEntity struct {
	Name     string         `json:"name"`
	Metadata GlobalMetadata `json:"metadata"`
	Facts    []Fact         `json:"facts"`
}

// Fact defines a single observation in the Knowledge Graph (Subsequent lines)
type Fact struct {
	ID          string          `json:"id,omitempty"`
	Type        ObservationType `json:"type"`
	Date        string          `json:"date"`
	Observation string          `json:"observation"`
	Source      string          `json:"source"`
	Author      string          `json:"author"`
	Profile     string          `json:"profile"`
	Supersedes  string          `json:"supersedes,omitempty"`
}

func NewMetadata(name, entityType string) GlobalMetadata {
	return GlobalMetadata{
		Type:            "metadata",
		Name:            name,
		EntityType:      entityType,
		Keywords:        []string{},
		LastUpdated:     time.Now().Format("2006-01-02"),
		RelatedEntities: []string{},
	}
}

func NewFact(obsType ObservationType, observation, source, author, profile string) Fact {
	return Fact{
		ID:          newFactID(),
		Type:        obsType,
		Date:        time.Now().Format("2006-01-02"),
		Observation: observation,
		Source:      source,
		Author:      author,
		Profile:     profile,
	}
}

func newFactID() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("fact-%s", time.Now().UTC().Format("20060102T150405.000000000"))
	}
	return fmt.Sprintf("fact-%s-%s", time.Now().UTC().Format("20060102T150405.000000000"), hex.EncodeToString(raw[:]))
}

// Serialize converts the entity to the strict JSONL format
func (e *GlobalEntity) Serialize() ([]byte, error) {
	metaBytes, err := json.Marshal(e.Metadata)
	if err != nil {
		return nil, err
	}
	
	lines := []string{string(metaBytes)}
	for _, f := range e.Facts {
		fBytes, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		lines = append(lines, string(fBytes))
	}
	
	return []byte(strings.Join(lines, "\n") + "\n"), nil
}
