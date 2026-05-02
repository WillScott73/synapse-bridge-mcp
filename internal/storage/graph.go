package storage

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/WillScott73/synapse-bridge-mcp/internal/models"
	"gopkg.in/yaml.v3"
)

type GraphNode struct {
	ID    string  `json:"id"`
	Group string  `json:"group"`
	Type  string  `json:"type"`
	X     float64 `json:"x,omitempty"`
	Y     float64 `json:"y,omitempty"`
}

type GraphLink struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Value  int    `json:"value"`
	Kind   string `json:"kind"`
}

type GraphData struct {
	Nodes []GraphNode `json:"nodes"`
	Links []GraphLink `json:"links"`
}

func BuildGraphData(store Store) (GraphData, error) {
	entityFiles, err := store.List("global")
	if err != nil {
		return GraphData{}, err
	}
	projectFiles, err := store.List("projects")
	if err != nil {
		return GraphData{}, err
	}

	res := GraphData{
		Nodes: make([]GraphNode, 0),
		Links: make([]GraphLink, 0),
	}

	spread := func(i int) float64 {
		return float64((i*137)%500) - 250.0
	}

	entityKeywords := make(map[string][]string)
	entitySemanticTokens := make(map[string]map[string]struct{})
	entitySemanticPhrases := make(map[string]map[string]struct{})
	linkIndex := make(map[string]int)
	addLink := func(source, target, kind string, value int) {
		key := source + "|" + target + "|" + kind
		linkIndex[key] += value
	}

	i := 0
	for _, f := range entityFiles {
		if !strings.HasSuffix(f, ".jsonl") {
			continue
		}
		name := strings.TrimSuffix(f, ".jsonl")
		entity, err := store.LoadEntity(name)
		if err != nil {
			continue
		}

		res.Nodes = append(res.Nodes, GraphNode{ID: name, Group: "global", Type: entity.Metadata.EntityType, X: spread(i), Y: spread(i + 1)})
		entityKeywords[name] = append([]string(nil), entity.Metadata.Keywords...)
		entitySemanticTokens[name] = entitySemanticSet(entity)
		phraseSeed := strings.Join([]string{
			entity.Name,
			entity.Metadata.EntityType,
			strings.Join(entity.Metadata.Keywords, " "),
			strings.Join(entity.Metadata.RelatedEntities, " "),
			strings.Join(func() []string {
				out := make([]string, 0, len(entity.Facts))
				for _, fact := range entity.Facts {
					out = append(out, fact.Observation)
				}
				return out
			}(), " "),
		}, " ")
		entitySemanticPhrases[name] = semanticPhraseSet(phraseSeed)

		for _, rel := range entity.Metadata.RelatedEntities {
			addLink(name, rel, "declared", 3)
		}
		i++
	}

	keywordToEntities := make(map[string][]string)
	for entityName, keywords := range entityKeywords {
		for _, keyword := range keywords {
			keywordToEntities[strings.ToLower(strings.TrimSpace(keyword))] = append(keywordToEntities[strings.ToLower(strings.TrimSpace(keyword))], entityName)
		}
	}
	for _, entities := range keywordToEntities {
		if len(entities) < 2 {
			continue
		}
		sort.Strings(entities)
		for i := 0; i < len(entities); i++ {
			for j := i + 1; j < len(entities); j++ {
				addLink(entities[i], entities[j], "shared_keyword", 2)
			}
		}
	}

	phraseToEntities := make(map[string][]string)
	for entityName, phrases := range entitySemanticPhrases {
		for phrase := range phrases {
			phraseToEntities[phrase] = append(phraseToEntities[phrase], entityName)
		}
	}
	for _, entities := range phraseToEntities {
		if len(entities) < 2 {
			continue
		}
		sort.Strings(entities)
		for i := 0; i < len(entities); i++ {
			for j := i + 1; j < len(entities); j++ {
				addLink(entities[i], entities[j], "shared_phrase", 3)
			}
		}
	}

	for entityName, tokens := range entitySemanticTokens {
		for otherName, otherTokens := range entitySemanticTokens {
			if otherName <= entityName {
				continue
			}
			score := overlapCount(tokens, otherTokens)
			if score >= 3 {
				addLink(entityName, otherName, "semantic_overlap", score)
			}
		}
	}

	for _, f := range projectFiles {
		if !strings.HasSuffix(f, ".md") {
			continue
		}
		name := strings.TrimSuffix(f, ".md")
		data, err := store.Read(filepath.Join("projects", f))
		if err != nil {
			continue
		}

		parts := strings.SplitN(string(data), "---", 3)
		if len(parts) < 3 {
			continue
		}

		var pm models.ProjectFrontmatter
		if err := yaml.Unmarshal([]byte(parts[1]), &pm); err != nil {
			continue
		}
		if pm.ProjectID == "" {
			pm.ProjectID = name
		}

		res.Nodes = append(res.Nodes, GraphNode{ID: pm.ProjectID, Group: "project", Type: pm.Status, X: spread(i), Y: spread(i + 1)})

		content := parts[2]
		contentTokens := semanticTokenSet(content)
		contentPhrases := semanticPhraseSet(content)
		for entityName, keywords := range entityKeywords {
			match := 0
			for _, k := range keywords {
				if strings.Contains(strings.ToLower(content), strings.ToLower(k)) {
					match++
				}
			}
			match += overlapCount(contentTokens, entitySemanticTokens[entityName])
			match += overlapCount(contentPhrases, entitySemanticPhrases[entityName]) * 2
			if match > 0 {
				addLink(pm.ProjectID, entityName, "project_semantic", match)
			}
		}
		i++
	}

	for key, value := range linkIndex {
		parts := strings.SplitN(key, "|", 3)
		if len(parts) != 3 {
			continue
		}
		res.Links = append(res.Links, GraphLink{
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

	return res, nil
}

func FilterGraphByQuery(graph GraphData, query string) GraphData {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return graph
	}

	nodes := make([]GraphNode, 0)
	include := make(map[string]struct{})
	for _, node := range graph.Nodes {
		if strings.Contains(strings.ToLower(node.ID), q) || strings.Contains(strings.ToLower(node.Type), q) || strings.Contains(strings.ToLower(node.Group), q) {
			nodes = append(nodes, node)
			include[node.ID] = struct{}{}
		}
	}

	links := make([]GraphLink, 0)
	for _, link := range graph.Links {
		_, okSource := include[link.Source]
		_, okTarget := include[link.Target]
		if okSource || okTarget {
			links = append(links, link)
		}
	}

	return GraphData{Nodes: nodes, Links: links}
}
