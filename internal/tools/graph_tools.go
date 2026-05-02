package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/WillScott73/synapse-bridge-mcp/internal/models"
	"github.com/WillScott73/synapse-bridge-mcp/internal/storage"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"gopkg.in/yaml.v3"
)

type entitySeed struct {
	Name            string   `json:"name"`
	EntityType      string   `json:"entity_type"`
	Observations    []string `json:"observations"`
	RelatedEntities []string `json:"related_entities"`
}

type createEntitiesArgs struct {
	Entities []entitySeed `json:"entities"`
}

type relationSeed struct {
	SourceEntity string `json:"source_entity"`
	TargetEntity string `json:"target_entity"`
	RelationType string `json:"relation_type"`
}

type createRelationsArgs struct {
	Relations []relationSeed `json:"relations"`
}

type observationSeed struct {
	EntityName      string   `json:"entity_name"`
	EntityType      string   `json:"entity_type"`
	ObservationType string   `json:"observation_type"`
	Contents        []string `json:"contents"`
}

type addObservationsArgs struct {
	Observations []observationSeed `json:"observations"`
}

type amendMetadataArgs struct {
	Entity          string   `json:"entity"`
	EntityType      string   `json:"entity_type"`
	Keywords        []string `json:"keywords"`
	RelatedEntities []string `json:"related_entities"`
}

type projectNote struct {
	ProjectID  string `json:"project_id"`
	Author     string `json:"author"`
	Date       string `json:"date"`
	Status     string `json:"status"`
	Confidence string `json:"confidence"`
	Body       string `json:"body"`
}

type searchNodesArgs struct {
	Query string `json:"query"`
}

type openNodesArgs struct {
	Names []string `json:"names"`
}

type graphSearchResult struct {
	Query            string                `json:"query"`
	MatchingGlobal   []models.GlobalEntity `json:"matching_global"`
	MatchingProjects []projectNote         `json:"matching_projects"`
	Graph            storage.GraphData     `json:"graph"`
}

type graphOpenResult struct {
	Globals  []models.GlobalEntity `json:"globals"`
	Projects []projectNote         `json:"projects"`
	Graph    storage.GraphData     `json:"graph"`
}

func (tm *ToolManager) registerAmendMetadata(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("amend_metadata",
		mcp.WithDescription("Repairs Line 0 metadata without touching observation history."),
		mcp.WithString("entity", mcp.Required(), mcp.Description("The entity name")),
		mcp.WithString("entity_type", mcp.Description("The entity type to set or update")),
		mcp.WithArray("keywords", mcp.WithStringItems(), mcp.Description("Keywords to merge into metadata")),
		mcp.WithArray("related_entities", mcp.WithStringItems(), mcp.Description("Related entities to merge into metadata")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args amendMetadataArgs
		if err := request.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if strings.TrimSpace(args.Entity) == "" {
			return mcp.NewToolResultError("entity is required"), nil
		}

		entity, err := tm.store.LoadEntity(args.Entity)
		if err != nil {
			entity = &models.GlobalEntity{
				Name:     args.Entity,
				Metadata: models.NewMetadata(args.Entity, args.EntityType),
			}
		}

		if strings.TrimSpace(args.EntityType) != "" {
			entity.Metadata.EntityType = args.EntityType
		}
		if len(args.Keywords) > 0 {
			entity.Metadata.Keywords = tm.processor.MergeKeywords(entity.Metadata.Keywords, args.Keywords)
		}
		if len(args.RelatedEntities) > 0 {
			entity.Metadata.RelatedEntities = tm.processor.MergeEntities(entity.Metadata.RelatedEntities, args.RelatedEntities)
		}
		entity.Metadata.LastUpdated = time.Now().Format(time.RFC3339)
		entity.Metadata.Name = args.Entity

		data, err := entity.Serialize()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		relPath := filepath.Join("global", args.Entity+".jsonl")
		if err := tm.store.Save(ctx, relPath, data, fmt.Sprintf("Amend metadata: %s", args.Entity)); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("Metadata updated for %s.", args.Entity)), nil
	})
}

func (tm *ToolManager) registerCreateEntities(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("create_entities",
		mcp.WithDescription("Create or extend multiple graph entities in a single batch."),
		mcp.WithArray("entities", mcp.Required(), mcp.Items(map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":        map[string]any{"type": "string"},
				"entity_type": map[string]any{"type": "string"},
				"observations": map[string]any{
					"type":  "array",
					"items": map[string]any{"type": "string"},
				},
				"related_entities": map[string]any{
					"type":  "array",
					"items": map[string]any{"type": "string"},
				},
			},
			"required": []string{"name"},
		})),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args createEntitiesArgs
		if err := request.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if len(args.Entities) == 0 {
			return mcp.NewToolResultError("entities must not be empty"), nil
		}

		created := make([]string, 0, len(args.Entities))
		for _, seed := range args.Entities {
			if strings.TrimSpace(seed.Name) == "" {
				continue
			}
			if len(seed.Observations) == 0 && len(seed.RelatedEntities) > 0 {
				if err := tm.amendMetadata(ctx, seed.Name, seed.EntityType, nil, seed.RelatedEntities); err != nil {
					return mcp.NewToolResultError(err.Error()), nil
				}
				created = append(created, seed.Name)
				continue
			}
			for _, observation := range seed.Observations {
				if err := tm.processor.ProcessAndSave(ctx, seed.Name, observation, seed.EntityType, models.TypeFact, tm.getAuthor(), tm.cfg.ObservationProfile, tm.defaultSource()); err != nil {
					return mcp.NewToolResultError(err.Error()), nil
				}
			}
			if len(seed.RelatedEntities) > 0 {
				if err := tm.amendMetadata(ctx, seed.Name, seed.EntityType, nil, seed.RelatedEntities); err != nil {
					return mcp.NewToolResultError(err.Error()), nil
				}
			}
			created = append(created, seed.Name)
		}

		return mcp.NewToolResultText(fmt.Sprintf("Entities processed: %s", strings.Join(created, ", "))), nil
	})
}

func (tm *ToolManager) registerCreateRelations(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("create_relations",
		mcp.WithDescription("Create graph relations between entities by updating related_entities in metadata."),
		mcp.WithArray("relations", mcp.Required(), mcp.Items(map[string]any{
			"type": "object",
			"properties": map[string]any{
				"source_entity": map[string]any{"type": "string"},
				"target_entity": map[string]any{"type": "string"},
				"relation_type": map[string]any{"type": "string"},
			},
			"required": []string{"source_entity", "target_entity"},
		})),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args createRelationsArgs
		if err := request.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if len(args.Relations) == 0 {
			return mcp.NewToolResultError("relations must not be empty"), nil
		}

		applied := make([]string, 0, len(args.Relations))
		for _, rel := range args.Relations {
			if strings.TrimSpace(rel.SourceEntity) == "" || strings.TrimSpace(rel.TargetEntity) == "" {
				continue
			}
			entity, err := tm.store.LoadEntity(rel.SourceEntity)
			if err != nil {
				entity = &models.GlobalEntity{
					Name:     rel.SourceEntity,
					Metadata: models.NewMetadata(rel.SourceEntity, ""),
				}
			}

			entity.Metadata.RelatedEntities = tm.processor.MergeEntities(entity.Metadata.RelatedEntities, []string{rel.TargetEntity})
			entity.Metadata.Name = rel.SourceEntity
			entity.Metadata.LastUpdated = time.Now().Format(time.RFC3339)

			data, err := entity.Serialize()
			if err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}

			relPath := filepath.Join("global", rel.SourceEntity+".jsonl")
			msg := fmt.Sprintf("Create relation: %s -> %s", rel.SourceEntity, rel.TargetEntity)
			if strings.TrimSpace(rel.RelationType) != "" {
				msg = msg + " (" + rel.RelationType + ")"
			}
			if err := tm.store.Save(ctx, relPath, data, msg); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			applied = append(applied, rel.SourceEntity+"->"+rel.TargetEntity)
		}

		return mcp.NewToolResultText(fmt.Sprintf("Relations applied: %s", strings.Join(applied, ", "))), nil
	})
}

func (tm *ToolManager) registerAddObservations(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("add_observations",
		mcp.WithDescription("Add multiple observations to existing or new entities in a batch."),
		mcp.WithArray("observations", mcp.Required(), mcp.Items(map[string]any{
			"type": "object",
			"properties": map[string]any{
				"entity_name":      map[string]any{"type": "string"},
				"entity_type":      map[string]any{"type": "string"},
				"observation_type": map[string]any{"type": "string"},
				"contents": map[string]any{
					"type":  "array",
					"items": map[string]any{"type": "string"},
				},
			},
			"required": []string{"entity_name", "contents"},
		})),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args addObservationsArgs
		if err := request.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		if len(args.Observations) == 0 {
			return mcp.NewToolResultError("observations must not be empty"), nil
		}

		added := make([]string, 0, len(args.Observations))
		for _, seed := range args.Observations {
			if strings.TrimSpace(seed.EntityName) == "" {
				continue
			}
			obsType := models.TypeFact
			if strings.TrimSpace(seed.ObservationType) != "" {
				obsType = models.ObservationType(seed.ObservationType)
			}
			for _, content := range seed.Contents {
				if err := tm.processor.ProcessAndSave(ctx, seed.EntityName, content, seed.EntityType, obsType, tm.getAuthor(), tm.cfg.ObservationProfile, tm.defaultSource()); err != nil {
					return mcp.NewToolResultError(err.Error()), nil
				}
			}
			added = append(added, seed.EntityName)
		}

		return mcp.NewToolResultText(fmt.Sprintf("Observations added to: %s", strings.Join(added, ", "))), nil
	})
}

func (tm *ToolManager) registerReadGraph(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("read_graph",
		mcp.WithDescription("Read the full graph view of the memory store."),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		graph, err := storage.BuildGraphData(tm.store)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := json.MarshalIndent(graph, "", "  ")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	})
}

func (tm *ToolManager) registerSearchNodes(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("search_nodes",
		mcp.WithDescription("Search the graph for matching entities, observations, and project notes."),
		mcp.WithString("query", mcp.Required(), mcp.Description("Search query")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args searchNodesArgs
		if err := request.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := tm.searchGraph(args.Query, true)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	})
}

func (tm *ToolManager) registerOpenNodes(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("open_nodes",
		mcp.WithDescription("Open specific nodes by name and return their entities, notes, and local relations."),
		mcp.WithArray("names", mcp.Required(), mcp.WithStringItems(), mcp.Description("Node names to open")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args openNodesArgs
		if err := request.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := tm.openGraphNodes(args.Names)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(string(data)), nil
	})
}

func (tm *ToolManager) defaultSource() string {
	source := os.Getenv("MCP_CLIENT_SOURCE")
	if source == "" {
		return "gemini-3-flash"
	}
	return source
}

func (tm *ToolManager) amendMetadata(ctx context.Context, entityName, entityType string, keywords, related []string) error {
	entity, err := tm.store.LoadEntity(entityName)
	if err != nil {
		entity = &models.GlobalEntity{
			Name:     entityName,
			Metadata: models.NewMetadata(entityName, entityType),
		}
	}

	if strings.TrimSpace(entityType) != "" {
		entity.Metadata.EntityType = entityType
	}
	if len(keywords) > 0 {
		entity.Metadata.Keywords = tm.processor.MergeKeywords(entity.Metadata.Keywords, keywords)
	}
	if len(related) > 0 {
		entity.Metadata.RelatedEntities = tm.processor.MergeEntities(entity.Metadata.RelatedEntities, related)
	}
	entity.Metadata.Name = entityName
	entity.Metadata.LastUpdated = time.Now().Format(time.RFC3339)

	data, err := entity.Serialize()
	if err != nil {
		return err
	}
	relPath := filepath.Join("global", entityName+".jsonl")
	return tm.store.Save(ctx, relPath, data, fmt.Sprintf("Amend metadata: %s", entityName))
}

func (tm *ToolManager) searchGraph(query string, includeNeighborhood bool) (graphSearchResult, error) {
	graph, err := storage.BuildGraphData(tm.store)
	if err != nil {
		return graphSearchResult{}, err
	}

	q := strings.ToLower(strings.TrimSpace(query))
	matchingGlobal := make([]models.GlobalEntity, 0)
	matchingProjects := make([]projectNote, 0)
	nameSet := make(map[string]struct{})

	globalFiles, err := tm.store.List("global")
	if err != nil {
		return graphSearchResult{}, err
	}
	for _, file := range globalFiles {
		if !strings.HasSuffix(file, ".jsonl") {
			continue
		}
		name := strings.TrimSuffix(file, ".jsonl")
		entity, err := tm.store.LoadEntity(name)
		if err != nil {
			continue
		}
		if qMatchesEntity(q, entity) {
			matchingGlobal = append(matchingGlobal, *entity)
			nameSet[name] = struct{}{}
		}
	}

	projectFiles, err := tm.store.List("projects")
	if err != nil {
		return graphSearchResult{}, err
	}
	for _, file := range projectFiles {
		if !strings.HasSuffix(file, ".md") {
			continue
		}
		note, err := tm.loadProjectNote(strings.TrimSuffix(file, ".md"))
		if err != nil {
			continue
		}
		if qMatchesProject(q, note) {
			matchingProjects = append(matchingProjects, *note)
			nameSet[note.ProjectID] = struct{}{}
		}
	}

	selectedNames := make([]string, 0, len(nameSet))
	for name := range nameSet {
		selectedNames = append(selectedNames, name)
	}

	graph = filterGraphByNames(graph, selectedNames, includeNeighborhood)

	return graphSearchResult{
		Query:            query,
		MatchingGlobal:   matchingGlobal,
		MatchingProjects: matchingProjects,
		Graph:            graph,
	}, nil
}

func (tm *ToolManager) openGraphNodes(names []string) (graphOpenResult, error) {
	graph, err := storage.BuildGraphData(tm.store)
	if err != nil {
		return graphOpenResult{}, err
	}

	globals := make([]models.GlobalEntity, 0)
	projects := make([]projectNote, 0)
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			continue
		}
		if entity, err := tm.store.LoadEntity(name); err == nil {
			globals = append(globals, *entity)
			continue
		}
		if note, err := tm.loadProjectNote(name); err == nil {
			projects = append(projects, *note)
		}
	}

	graph = filterGraphByNames(graph, names, false)

	return graphOpenResult{
		Globals:  globals,
		Projects: projects,
		Graph:    graph,
	}, nil
}

func filterGraphByNames(graph storage.GraphData, names []string, includeNeighborhood bool) storage.GraphData {
	selected := make(map[string]struct{})
	for _, name := range names {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			selected[strings.ToLower(trimmed)] = struct{}{}
		}
	}

	if includeNeighborhood {
		for _, link := range graph.Links {
			if _, ok := selected[strings.ToLower(link.Source)]; ok {
				selected[strings.ToLower(link.Target)] = struct{}{}
			}
			if _, ok := selected[strings.ToLower(link.Target)]; ok {
				selected[strings.ToLower(link.Source)] = struct{}{}
			}
		}
	}

	nodes := make([]storage.GraphNode, 0)
	for _, node := range graph.Nodes {
		if _, ok := selected[strings.ToLower(node.ID)]; ok {
			nodes = append(nodes, node)
		}
	}

	links := make([]storage.GraphLink, 0)
	for _, link := range graph.Links {
		_, okSource := selected[strings.ToLower(link.Source)]
		_, okTarget := selected[strings.ToLower(link.Target)]
		if okSource && okTarget {
			links = append(links, link)
		}
	}

	return storage.GraphData{Nodes: nodes, Links: links}
}

func qMatchesEntity(query string, entity *models.GlobalEntity) bool {
	if query == "" {
		return true
	}
	if strings.Contains(strings.ToLower(entity.Name), query) || strings.Contains(strings.ToLower(entity.Metadata.EntityType), query) {
		return true
	}
	for _, k := range entity.Metadata.Keywords {
		if strings.Contains(strings.ToLower(k), query) || strings.Contains(query, strings.ToLower(k)) {
			return true
		}
	}
	for _, r := range entity.Metadata.RelatedEntities {
		if strings.Contains(strings.ToLower(r), query) {
			return true
		}
	}
	for _, fact := range entity.Facts {
		if strings.Contains(strings.ToLower(fact.Observation), query) {
			return true
		}
	}
	return false
}

func qMatchesProject(query string, note *projectNote) bool {
	if query == "" {
		return true
	}
	if strings.Contains(strings.ToLower(note.ProjectID), query) || strings.Contains(strings.ToLower(note.Status), query) || strings.Contains(strings.ToLower(note.Author), query) {
		return true
	}
	if strings.Contains(strings.ToLower(note.Body), query) {
		return true
	}
	return false
}

func (tm *ToolManager) loadProjectNote(projectID string) (*projectNote, error) {
	relPath := filepath.Join("projects", projectID+".md")
	data, err := tm.store.Read(relPath)
	if err != nil {
		return nil, err
	}

	parts := strings.SplitN(string(data), "---", 3)
	if len(parts) < 3 {
		return nil, fmt.Errorf("project note %s is missing frontmatter", projectID)
	}

	var fm models.ProjectFrontmatter
	if err := yaml.Unmarshal([]byte(parts[1]), &fm); err != nil {
		return nil, err
	}
	if fm.ProjectID == "" {
		fm.ProjectID = projectID
	}
	return &projectNote{
		ProjectID:  fm.ProjectID,
		Author:     fm.Author,
		Date:       fm.Date,
		Status:     fm.Status,
		Confidence: fm.Confidence,
		Body:       strings.TrimSpace(parts[2]),
	}, nil
}
