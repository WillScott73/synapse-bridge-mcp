package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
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
		mcp.WithTitleAnnotation("Amend metadata"),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithSchemaAdditionalProperties(false),
		mcp.WithString("entity", mcp.Required(), mcp.Description("The entity name")),
		mcp.WithString("entity_type", mcp.Description("The entity type to set or update.")),
		mcp.WithArray("keywords", mcp.WithStringItems(), mcp.Description("Keywords to merge into metadata.")),
		mcp.WithArray("related_entities", mcp.WithStringItems(), mcp.Description("Related entities to merge into metadata.")),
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
		mcp.WithTitleAnnotation("Create entities"),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithSchemaAdditionalProperties(false),
		mcp.WithArray("entities", mcp.Required(), mcp.Items(map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{
					"type":        "string",
					"description": "The entity name to create or extend.",
				},
				"entity_type": map[string]any{
					"type":        "string",
					"description": "Optional entity type, such as Platform or Tool.",
				},
				"observations": map[string]any{
					"type":        "array",
					"description": "Optional observations to append to the entity.",
					"items": map[string]any{
						"type":        "string",
						"description": "One observation line to append.",
					},
				},
				"related_entities": map[string]any{
					"type":        "array",
					"description": "Optional related entities to merge into metadata.",
					"items": map[string]any{
						"type":        "string",
						"description": "The related entity name.",
					},
				},
			},
			"required":             []string{"name"},
			"additionalProperties": false,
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
		mcp.WithTitleAnnotation("Create relations"),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithSchemaAdditionalProperties(false),
		mcp.WithArray("relations", mcp.Required(), mcp.Items(map[string]any{
			"type": "object",
			"properties": map[string]any{
				"source_entity": map[string]any{
					"type":        "string",
					"description": "The source entity name.",
				},
				"target_entity": map[string]any{
					"type":        "string",
					"description": "The target entity name.",
				},
				"relation_type": map[string]any{
					"type":        "string",
					"description": "Optional label for the relation.",
				},
			},
			"required":             []string{"source_entity", "target_entity"},
			"additionalProperties": false,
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
		mcp.WithTitleAnnotation("Add observations"),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithSchemaAdditionalProperties(false),
		mcp.WithArray("observations", mcp.Required(), mcp.Items(map[string]any{
			"type": "object",
			"properties": map[string]any{
				"entity_name": map[string]any{
					"type":        "string",
					"description": "The entity name to write to.",
				},
				"entity_type": map[string]any{
					"type":        "string",
					"description": "Optional entity type for creation or repair.",
				},
				"observation_type": map[string]any{
					"type":        "string",
					"description": "Observation type: fact, decision, task, config, or incident.",
				},
				"contents": map[string]any{
					"type":        "array",
					"description": "The observation lines to append.",
					"items": map[string]any{
						"type":        "string",
						"description": "One observation line.",
					},
				},
			},
			"required":             []string{"entity_name", "contents"},
			"additionalProperties": false,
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
		mcp.WithTitleAnnotation("Read graph"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithSchemaAdditionalProperties(false),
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

func (tm *ToolManager) registerRebuildEmbeddingsCache(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("rebuild_embeddings_cache",
		mcp.WithDescription("Warm the local semantic embedding cache for global entities and project notes."),
		mcp.WithTitleAnnotation("Rebuild embeddings cache"),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithOpenWorldHintAnnotation(false),
		mcp.WithSchemaAdditionalProperties(false),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		texts, err := tm.embeddingCorpusTexts()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		count, err := tm.processor.WarmEmbeddingTexts(ctx, texts)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("Warmed embeddings for %d unique texts.", count)), nil
	})
}

func (tm *ToolManager) registerSearchNodes(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("search_nodes",
		mcp.WithDescription("Search the graph for matching entities, observations, and project notes."),
		mcp.WithTitleAnnotation("Search nodes"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithSchemaAdditionalProperties(false),
		mcp.WithString("query", mcp.Required(), mcp.Description("Search query")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args searchNodesArgs
		if err := request.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result, err := tm.searchGraph(ctx, args.Query, true)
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
		mcp.WithTitleAnnotation("Open nodes"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithSchemaAdditionalProperties(false),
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

func (tm *ToolManager) searchGraph(ctx context.Context, query string, includeNeighborhood bool) (graphSearchResult, error) {
	graph, err := storage.BuildGraphData(tm.store)
	if err != nil {
		return graphSearchResult{}, err
	}

	q := strings.TrimSpace(query)
	type scoredGlobal struct {
		entity models.GlobalEntity
		score  float64
		text   string
	}
	type scoredProject struct {
		note  projectNote
		score float64
		text  string
	}
	globals := make([]scoredGlobal, 0)
	projects := make([]scoredProject, 0)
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
		text := storage.EntitySemanticText(entity)
		score := float64(storage.TextSemanticScore(q, text))
		globals = append(globals, scoredGlobal{entity: *entity, score: score, text: text})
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
		text := projectSemanticText(note)
		score := float64(storage.TextSemanticScore(q, text))
		projects = append(projects, scoredProject{note: *note, score: score, text: text})
	}

	globalTexts := make([]string, 0, len(globals))
	for _, item := range globals {
		globalTexts = append(globalTexts, item.text)
	}
	projectTexts := make([]string, 0, len(projects))
	for _, item := range projects {
		projectTexts = append(projectTexts, item.text)
	}

	if q != "" {
		if scores, err := tm.processor.SemanticSimilarityScores(ctx, q, globalTexts); err == nil && len(scores) == len(globals) {
			for i := range globals {
				globals[i].score = globals[i].score*0.7 + scores[i]*4
			}
		}
	}
	if q != "" {
		if scores, err := tm.processor.SemanticSimilarityScores(ctx, q, projectTexts); err == nil && len(scores) == len(projects) {
			for i := range projects {
				projects[i].score = projects[i].score*0.7 + scores[i]*4
			}
		}
	}

	sort.SliceStable(globals, func(i, j int) bool {
		if globals[i].score == globals[j].score {
			return globals[i].entity.Name < globals[j].entity.Name
		}
		return globals[i].score > globals[j].score
	})
	sort.SliceStable(projects, func(i, j int) bool {
		if projects[i].score == projects[j].score {
			return projects[i].note.ProjectID < projects[j].note.ProjectID
		}
		return projects[i].score > projects[j].score
	})

	matchingGlobal := make([]models.GlobalEntity, 0, len(globals))
	matchingProjects := make([]projectNote, 0, len(projects))
	for _, item := range globals {
		if item.score <= 0 {
			continue
		}
		matchingGlobal = append(matchingGlobal, item.entity)
		nameSet[item.entity.Name] = struct{}{}
	}
	for _, item := range projects {
		if item.score <= 0 {
			continue
		}
		matchingProjects = append(matchingProjects, item.note)
		nameSet[item.note.ProjectID] = struct{}{}
	}

	if len(nameSet) == 0 && q != "" {
		for _, item := range globals {
			nameSet[item.entity.Name] = struct{}{}
			break
		}
		for _, item := range projects {
			nameSet[item.note.ProjectID] = struct{}{}
			break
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
	return storage.TextSemanticScore(query, storage.EntitySemanticText(entity)) >= 4
}

func qMatchesProject(query string, note *projectNote) bool {
	if query == "" {
		return true
	}
	return storage.TextSemanticScore(query, projectSemanticText(note)) >= 3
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

func (tm *ToolManager) embeddingCorpusTexts() ([]string, error) {
	texts := make([]string, 0)

	globalFiles, err := tm.store.List("global")
	if err != nil {
		return nil, err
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
		texts = append(texts, storage.EntitySemanticText(entity))
	}

	projectFiles, err := tm.store.List("projects")
	if err != nil {
		return nil, err
	}
	for _, file := range projectFiles {
		if !strings.HasSuffix(file, ".md") {
			continue
		}
		note, err := tm.loadProjectNote(strings.TrimSuffix(file, ".md"))
		if err != nil {
			continue
		}
		texts = append(texts, projectSemanticText(note))
	}

	return texts, nil
}

func projectSemanticText(note *projectNote) string {
	if note == nil {
		return ""
	}
	return strings.Join([]string{
		note.ProjectID,
		note.Author,
		note.Status,
		note.Confidence,
		note.Body,
	}, " ")
}
