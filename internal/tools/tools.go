package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/WillScott73/synapse-bridge-mcp/internal/config"
	"github.com/WillScott73/synapse-bridge-mcp/internal/models"
	"github.com/WillScott73/synapse-bridge-mcp/internal/storage"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"gopkg.in/yaml.v3"
)

type ToolManager struct {
	cfg       *config.Config
	store     storage.Store
	processor *storage.Processor
}

func Register(s *server.MCPServer, cfg *config.Config, store storage.Store) {
	tm := &ToolManager{
		cfg:       cfg,
		store:     store,
		processor: storage.NewProcessor(store),
	}
	tm.registerRememberProjectUpdate(s)
	tm.registerStoreGlobalFact(s)
	tm.registerSupersedeGlobalFact(s)
	tm.registerAmendMetadata(s)
	tm.registerCreateEntities(s)
	tm.registerCreateRelations(s)
	tm.registerAddObservations(s)
	tm.registerReadGraph(s)
	tm.registerSearchNodes(s)
	tm.registerOpenNodes(s)
	tm.registerRebuildEmbeddingsCache(s)
	tm.registerRecallKnowledge(s)
	tm.registerMapRelationship(s)
	tm.registerMigrateGraph(s)
}

func (tm *ToolManager) wordCount(s string) int {
	return len(strings.Fields(s))
}

func (tm *ToolManager) getAuthor() string {
	if author := os.Getenv("SYNAPSE_AUTHOR"); author != "" {
		return author
	}
	return "willscott73"
}

func (tm *ToolManager) splitFrontmatter(content string) (string, string) {
	if !strings.HasPrefix(content, "---") {
		return "", content
	}
	parts := strings.SplitN(content, "---", 3)
	if len(parts) < 3 {
		return "", content
	}
	return parts[1], parts[2]
}

func (tm *ToolManager) registerRememberProjectUpdate(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("remember_project_update",
		mcp.WithDescription("Appends a dated entry to a project's Markdown file in /projects."),
		mcp.WithTitleAnnotation("Remember project update"),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithSchemaAdditionalProperties(false),
		mcp.WithString("project_id", mcp.Required(), mcp.Description("The ID of the project")),
		mcp.WithString("content", mcp.Required(), mcp.Description("The content to append")),
		mcp.WithString("status", mcp.Description("Current project status; defaults to active.")),
		mcp.WithString("confidence", mcp.Description("Confidence level; defaults to high.")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		projectID, _ := args["project_id"].(string)
		content, _ := args["content"].(string)
		status, _ := args["status"].(string)
		confidence, _ := args["confidence"].(string)

		if status == "" {
			status = "active"
		}
		if confidence == "" {
			confidence = "high"
		}

		relPath := filepath.Join("projects", projectID+".md")
		var fm models.ProjectFrontmatter
		var body string

		existing, err := tm.store.Read(relPath)
		if err == nil {
			fmStr, b := tm.splitFrontmatter(string(existing))
			yaml.Unmarshal([]byte(fmStr), &fm)
			body = b
		}

		fm.ProjectID = projectID
		fm.Author = tm.getAuthor()
		fm.Date = time.Now().Format("2006-01-02")
		fm.Status = status
		fm.Confidence = confidence

		entry := fmt.Sprintf("\n\n## %s - %s\n%s", fm.Date, fm.Author, content)
		newBody := strings.TrimSpace(body) + entry

		if tm.wordCount(newBody) > 5000 {
			return mcp.NewToolResultError("File exceeds word limit."), nil
		}

		fmBytes, _ := yaml.Marshal(fm)
		fullContent := fmt.Sprintf("---\n%s---\n%s\n", string(fmBytes), newBody)

		err = tm.store.Save(ctx, relPath, []byte(fullContent), fmt.Sprintf("Project update: %s", projectID))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Project update saved to %s.", relPath)), nil
	})
}

func (tm *ToolManager) registerStoreGlobalFact(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("store_global_fact",
		mcp.WithDescription("Appends an observation to a JSONL entity in /global using the semantic processor."),
		mcp.WithTitleAnnotation("Store global fact"),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithSchemaAdditionalProperties(false),
		mcp.WithString("entity", mcp.Required(), mcp.Description("The entity name")),
		mcp.WithString("observation", mcp.Required(), mcp.Description("The new observation")),
		mcp.WithString("entity_type", mcp.Description("Type of entity (for example Platform or Tool).")),
		mcp.WithString("observation_type", mcp.Description("Observation type: fact, decision, task, config, or incident.")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		entityName, _ := args["entity"].(string)
		observation, _ := args["observation"].(string)
		entityType, _ := args["entity_type"].(string)
		obsTypeStr, _ := args["observation_type"].(string)

		obsType := models.TypeFact
		if obsTypeStr != "" {
			obsType = models.ObservationType(obsTypeStr)
		}

		source := os.Getenv("MCP_CLIENT_SOURCE")
		if source == "" {
			source = "gemini-3-flash"
		}

		err := tm.processor.ProcessAndSave(ctx, entityName, observation, entityType, obsType, tm.getAuthor(), tm.cfg.ObservationProfile, source)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Global %s stored for %s.", string(obsType), entityName)), nil
	})
}

func (tm *ToolManager) registerSupersedeGlobalFact(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("supersede_global_fact",
		mcp.WithDescription("Appends a correction record that supersedes an earlier global memory without deleting history."),
		mcp.WithTitleAnnotation("Supersede global fact"),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithSchemaAdditionalProperties(false),
		mcp.WithString("entity", mcp.Required(), mcp.Description("The entity name")),
		mcp.WithString("correction", mcp.Required(), mcp.Description("The corrected statement or explanation")),
		mcp.WithString("target_fact_id", mcp.Description("ID of the fact to supersede, when available.")),
		mcp.WithString("target_observation", mcp.Description("Original observation text to supersede when an ID is unavailable.")),
		mcp.WithString("replacement", mcp.Description("Optional replacement text to preserve the new truth explicitly.")),
		mcp.WithString("entity_type", mcp.Description("Type of entity (for example Platform or Tool).")),
		mcp.WithString("observation_type", mcp.Description("Observation type for the correction: fact, decision, task, config, or incident.")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		entityName, _ := args["entity"].(string)
		correction, _ := args["correction"].(string)
		targetFactID, _ := args["target_fact_id"].(string)
		targetObservation, _ := args["target_observation"].(string)
		replacement, _ := args["replacement"].(string)
		entityType, _ := args["entity_type"].(string)
		obsTypeStr, _ := args["observation_type"].(string)

		if entityName == "" {
			return mcp.NewToolResultError("entity is required"), nil
		}
		if correction == "" {
			return mcp.NewToolResultError("correction is required"), nil
		}
		if targetFactID == "" && targetObservation == "" {
			return mcp.NewToolResultError("either target_fact_id or target_observation is required"), nil
		}

		obsType := models.TypeDecision
		if obsTypeStr != "" {
			obsType = models.ObservationType(obsTypeStr)
		}

		source := os.Getenv("MCP_CLIENT_SOURCE")
		if source == "" {
			source = "gemini-3-flash"
		}

		if err := tm.processor.SupersedeFact(ctx, entityName, targetFactID, targetObservation, correction, replacement, entityType, tm.getAuthor(), tm.cfg.ObservationProfile, source, obsType); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Correction saved for %s.", entityName)), nil
	})
}

func (tm *ToolManager) registerRecallKnowledge(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("recall_knowledge",
		mcp.WithDescription("Search for knowledge across /global and /projects."),
		mcp.WithTitleAnnotation("Recall knowledge"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithSchemaAdditionalProperties(false),
		mcp.WithString("query", mcp.Required(), mcp.Description("The search query")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		query, _ := args["query"].(string)

		res, err := tm.store.Search(ctx, query)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(res), nil
	})
}

func (tm *ToolManager) registerMapRelationship(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("map_relationship",
		mcp.WithDescription("Links two global entities in the metadata line."),
		mcp.WithTitleAnnotation("Map relationship"),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithSchemaAdditionalProperties(false),
		mcp.WithString("source_entity", mcp.Required(), mcp.Description("The source entity")),
		mcp.WithString("target_entity", mcp.Required(), mcp.Description("The target entity")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		source, _ := args["source_entity"].(string)
		target, _ := args["target_entity"].(string)

		entity, err := tm.store.LoadEntity(source)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		entity.Metadata.RelatedEntities = tm.processor.MergeKeywords(entity.Metadata.RelatedEntities, []string{target})
		entity.Metadata.LastUpdated = time.Now().Format(time.RFC3339)

		data, err := entity.Serialize()
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		relPath := filepath.Join("global", source+".jsonl")
		err = tm.store.Save(ctx, relPath, data, fmt.Sprintf("Map relationship: %s -> %s", source, target))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(fmt.Sprintf("Mapped relationship: %s is now related to %s.", source, target)), nil
	})
}

func (tm *ToolManager) registerMigrateGraph(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("synapse_migrate_graph",
		mcp.WithDescription("Retroactive migration to new strict JSON-L contract and schema."),
		mcp.WithTitleAnnotation("Migrate graph"),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithSchemaAdditionalProperties(false),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		entities, err := tm.store.List("global")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		source := os.Getenv("MCP_CLIENT_SOURCE")
		if source == "" {
			source = "gemini-3-flash"
		}

		for _, e := range entities {
			name := strings.TrimSuffix(e, ".jsonl")
			entity, err := tm.store.LoadEntity(name)
			if err != nil {
				continue
			}

			var rawFactsText []string
			// Update old facts to new schema if needed
			for i, f := range entity.Facts {
				if f.ID == "" {
					entity.Facts[i].ID = models.NewFact(models.TypeFact, "", source, "migration", tm.cfg.ObservationProfile).ID
				}
				if f.Author == "" {
					entity.Facts[i].Author = "willscott73"
				}
				if f.Type == "" {
					entity.Facts[i].Type = models.TypeFact
				}
				if f.Profile == "" {
					entity.Facts[i].Profile = tm.cfg.Profile
				}
				if f.Source == "" || f.Source != source {
					entity.Facts[i].Source = source
				}
				rawFactsText = append(rawFactsText, f.Observation)
			}

			combinedText := strings.Join(rawFactsText, " ")
			entity.Metadata.Keywords = tm.processor.ExtractKeywords(combinedText)
			entity.Metadata.Name = name

			suggested, _ := tm.processor.SuggestLinks(ctx, combinedText, name)
			entity.Metadata.RelatedEntities = tm.processor.MergeKeywords(entity.Metadata.RelatedEntities, suggested)

			data, err := entity.Serialize()
			if err != nil {
				continue
			}
			relPath := filepath.Join("global", e)
			tm.store.Save(ctx, relPath, data, "Migration: Strict contract refactor")
		}

		return mcp.NewToolResultText("Migration complete. All entities updated to new schema."), nil
	})
}
