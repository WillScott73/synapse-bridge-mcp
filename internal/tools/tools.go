package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/WillScott73/synapse-bridge-mcp/internal/config"
	"github.com/WillScott73/synapse-bridge-mcp/internal/gitstore"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func Register(s *server.MCPServer, cfg *config.Config, store *gitstore.GitStore) {
	registerCapture(s, cfg, store)
	registerStoreDeviceFact(s, cfg, store)
	registerStoreProjectDecision(s, cfg, store)
	registerStoreUserPreference(s, cfg, store)
	registerStoreProcedure(s, cfg, store)
	registerSearch(s, cfg, store)
	registerRead(s, cfg, store)
	registerList(s, cfg, store)
}

func createMemoryContent(content, entity, memoryKind string, tags []string) string {
	now := time.Now().Format("2006-01-02")
	source := os.Getenv("MCP_CLIENT")
	if source == "" {
		source = "gemini"
	}

	res := "---\n"
	res += "type: memory\n"
	res += "domain: homelab\n"
	res += fmt.Sprintf("entity: %s\n", entity)
	res += fmt.Sprintf("memory_kind: %s\n", memoryKind)
	res += "tags:\n"
	for _, tag := range tags {
		res += fmt.Sprintf("  - %s\n", tag)
	}
	res += fmt.Sprintf("updated: %s\n", now)
	res += "source:\n"
	res += fmt.Sprintf("  - %s\n", source)
	res += "confidence: high\n"
	res += "---\n\n"
	res += content
	return res
}

func registerCapture(s *server.MCPServer, cfg *config.Config, store *gitstore.GitStore) {
	s.AddTool(mcp.NewTool("synapse_capture_session",
		mcp.WithDescription("Capture raw findings, working notes, or temporary discoveries into the inbox."),
		mcp.WithString("topic", mcp.Required(), mcp.Description("Brief topic for the filename")),
		mcp.WithString("content", mcp.Required(), mcp.Description("The content to capture")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		topic, _ := args["topic"].(string)
		content, _ := args["content"].(string)

		now := time.Now().Format("2006-01-02")
		filename := fmt.Sprintf("%s-%s-%s-%s.md", now, "gemini", cfg.Host, topic)
		relPath := filepath.Join("00_Inbox", "AI Captures", filename)

		err := store.Save(ctx, relPath, []byte(content), fmt.Sprintf("Capture session: %s", topic))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Session captured to %s", relPath)), nil
	})
}

func registerStoreDeviceFact(s *server.MCPServer, cfg *config.Config, store *gitstore.GitStore) {
	s.AddTool(mcp.NewTool("synapse_store_device_fact",
		mcp.WithDescription("Store a durable fact about a device."),
		mcp.WithString("name", mcp.Required(), mcp.Description("Name of the note (e.g. blueonion.md)")),
		mcp.WithString("content", mcp.Required(), mcp.Description("The fact content")),
		mcp.WithString("entity", mcp.Required(), mcp.Description("The device hostname")),
		mcp.WithArray("tags", mcp.Description("Additional tags"), mcp.WithStringItems()),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		name, _ := args["name"].(string)
		content, _ := args["content"].(string)
		entity, _ := args["entity"].(string)
		
		var tags []string
		if t, ok := args["tags"].([]interface{}); ok {
			for _, val := range t {
				if tag, ok := val.(string); ok {
					tags = append(tags, tag)
				}
			}
		}
		if !strings.HasSuffix(name, ".md") {
			name += ".md"
		}

		fullContent := createMemoryContent(content, entity, "device_fact", tags)
		relPath := filepath.Join("10_Memory", "Devices", name)

		err := store.Save(ctx, relPath, []byte(fullContent), fmt.Sprintf("Update device fact: %s", name))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Device fact stored to %s", relPath)), nil
	})
}

func registerStoreProjectDecision(s *server.MCPServer, cfg *config.Config, store *gitstore.GitStore) {
	s.AddTool(mcp.NewTool("synapse_store_project_decision",
		mcp.WithDescription("Store a durable decision about a project."),
		mcp.WithString("name", mcp.Required(), mcp.Description("Name of the note")),
		mcp.WithString("content", mcp.Required(), mcp.Description("The decision content")),
		mcp.WithString("entity", mcp.Required(), mcp.Description("The project name")),
		mcp.WithArray("tags", mcp.Description("Additional tags"), mcp.WithStringItems()),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		name, _ := args["name"].(string)
		content, _ := args["content"].(string)
		entity, _ := args["entity"].(string)
		
		var tags []string
		if t, ok := args["tags"].([]interface{}); ok {
			for _, val := range t {
				if tag, ok := val.(string); ok {
					tags = append(tags, tag)
				}
			}
		}
		if !strings.HasSuffix(name, ".md") {
			name += ".md"
		}

		fullContent := createMemoryContent(content, entity, "project_decision", tags)
		relPath := filepath.Join("10_Memory", "Projects", name)

		err := store.Save(ctx, relPath, []byte(fullContent), fmt.Sprintf("Update project decision: %s", name))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Project decision stored to %s", relPath)), nil
	})
}

func registerStoreUserPreference(s *server.MCPServer, cfg *config.Config, store *gitstore.GitStore) {
	s.AddTool(mcp.NewTool("synapse_store_user_preference",
		mcp.WithDescription("Store a durable user preference."),
		mcp.WithString("name", mcp.Required(), mcp.Description("Name of the note")),
		mcp.WithString("content", mcp.Required(), mcp.Description("The preference content")),
		mcp.WithArray("tags", mcp.Description("Additional tags"), mcp.WithStringItems()),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		name, _ := args["name"].(string)
		content, _ := args["content"].(string)
		
		var tags []string
		if t, ok := args["tags"].([]interface{}); ok {
			for _, val := range t {
				if tag, ok := val.(string); ok {
					tags = append(tags, tag)
				}
			}
		}
		if !strings.HasSuffix(name, ".md") {
			name += ".md"
		}

		fullContent := createMemoryContent(content, "user", "user_preference", tags)
		relPath := filepath.Join("10_Memory", "Preferences", name)

		err := store.Save(ctx, relPath, []byte(fullContent), fmt.Sprintf("Update user preference: %s", name))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("User preference stored to %s", relPath)), nil
	})
}

func registerStoreProcedure(s *server.MCPServer, cfg *config.Config, store *gitstore.GitStore) {
	s.AddTool(mcp.NewTool("synapse_store_procedure",
		mcp.WithDescription("Store a durable procedure or known-good steps."),
		mcp.WithString("name", mcp.Required(), mcp.Description("Name of the note")),
		mcp.WithString("content", mcp.Required(), mcp.Description("The procedure content")),
		mcp.WithArray("tags", mcp.Description("Additional tags"), mcp.WithStringItems()),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		name, _ := args["name"].(string)
		content, _ := args["content"].(string)
		
		var tags []string
		if t, ok := args["tags"].([]interface{}); ok {
			for _, val := range t {
				if tag, ok := val.(string); ok {
					tags = append(tags, tag)
				}
			}
		}
		if !strings.HasSuffix(name, ".md") {
			name += ".md"
		}

		fullContent := createMemoryContent(content, "common", "procedure", tags)
		relPath := filepath.Join("10_Memory", "Procedures", name)

		err := store.Save(ctx, relPath, []byte(fullContent), fmt.Sprintf("Update procedure: %s", name))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Procedure stored to %s", relPath)), nil
	})
}

func registerSearch(s *server.MCPServer, cfg *config.Config, store *gitstore.GitStore) {
	s.AddTool(mcp.NewTool("synapse_search_memory",
		mcp.WithDescription("Search for memory notes by content."),
		mcp.WithString("query", mcp.Required(), mcp.Description("The search query")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		query, _ := args["query"].(string)

		res, err := store.Search(ctx, query)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(res), nil
	})
}

func registerRead(s *server.MCPServer, cfg *config.Config, store *gitstore.GitStore) {
	s.AddTool(mcp.NewTool("synapse_read_memory",
		mcp.WithDescription("Read the content of a specific memory note."),
		mcp.WithString("path", mcp.Required(), mcp.Description("Relative path to the note (e.g. 10_Memory/Devices/blueonion.md)")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		path, _ := args["path"].(string)

		content, err := store.Read(path)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(string(content)), nil
	})
}

func registerList(s *server.MCPServer, cfg *config.Config, store *gitstore.GitStore) {
	s.AddTool(mcp.NewTool("synapse_list_memory",
		mcp.WithDescription("List memory notes in a specific subdirectory."),
		mcp.WithString("directory", mcp.Required(), mcp.Description("Relative path to the directory (e.g. 10_Memory/Devices)")),
	), func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := request.GetArguments()
		dir, _ := args["directory"].(string)

		files, err := store.List(dir)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		if len(files) == 0 {
			return mcp.NewToolResultText("No files found."), nil
		}

		res := fmt.Sprintf("Found %d files in %s:\n", len(files), dir)
		for i, f := range files {
			res += fmt.Sprintf("%d. %s\n", i+1, f)
		}
		return mcp.NewToolResultText(res), nil
	})
}
