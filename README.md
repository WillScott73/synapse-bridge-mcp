# Synapse Bridge MCP

Synapse Bridge is a Git-backed MCP memory store for team-shared knowledge. It stores global memory as JSON-L in `/global` and project notes in `/projects`, then exposes the data through an MCP stdio server plus an HTTP dashboard and SSE stream.

## What It Does

- Stores knowledge in a Git repository so every write becomes a commit.
- Uses JSON-L for global memory:
  - line 0 is entity metadata
  - subsequent lines are observations
- Appends new observations by default.
- Writes corrections as explicit superseding records instead of silently deleting history.
- Supports batch graph operations inspired by the Anthropic memory reference server.
- Supports Markdown project notes for human-readable team context.
- Derives semantic links from keyword overlap so the graph stays live.
- Optionally upgrades semantic search and link suggestion with OpenAI embeddings when `OPENAI_API_KEY` is configured.
- Streams filesystem changes to the UI through SSE.

## Memory Model

Global memory entries are append-first and history-preserving.

- `store_global_fact` appends a new observation line.
- `supersede_global_fact` appends a correction record that references the earlier memory and explains what replaces it.
- `map_relationship` amends line 0 metadata when a direct entity relationship needs to be recorded.
- `amend_metadata` repairs line 0 metadata without touching fact history.
- `create_entities` batch-creates or extends graph entities.
- `create_relations` batch-adds relations to entity metadata.
- `add_observations` batch-appends observations to entities.
- `read_graph` returns the current graph snapshot.
- `search_nodes` searches entities, notes, and observations by query.
- `open_nodes` opens named nodes plus their graph context.
- `synapse_migrate_graph` normalizes older files to the current schema.

The important rule is simple:

- facts are not erased
- corrections are appended
- metadata may be repaired

If `OPENAI_API_KEY` is set, Synapse Bridge uses `text-embedding-3-small` by default for semantic ranking. It keeps a local cache under your user cache directory so repeated searches do not re-embed the same text. If no key is present, the server falls back to the heuristic semantic scorer.

Borrowed inspiration, adapted to Synapse Bridge:

- Anthropic memory: keep the graph model, but preserve Git history and use explicit supersedes instead of delete-first memory.
- Obsidian memory: keep project notes in Markdown frontmatter/body so humans can read and graph them directly.
- Mem0: keep extraction and conflict resolution, but write the result as structured, auditable memory with identity mapping.

This gives you an auditable team memory store that behaves well with Git.

## MCP Tools

- `store_global_fact`: add a fact, decision, task, config, or incident to `/global`
- `supersede_global_fact`: append a correction that supersedes a previous memory
- `amend_metadata`: update line 0 only
- `create_entities`: create or extend multiple graph entities in one call
- `create_relations`: create graph relations between entities
- `add_observations`: add multiple observations in one call
- `read_graph`: dump the full graph snapshot
- `search_nodes`: search graph nodes, observations, and notes
- `open_nodes`: open specific nodes and their relationships
- `rebuild_embeddings_cache`: warm the local semantic embedding cache for the current corpus
- `map_relationship`: add a relationship between two entities in metadata
- `recall_knowledge`: search across `/global` and `/projects`
- `remember_project_update`: append a dated note to a project Markdown file
- `synapse_migrate_graph`: backfill older data to the stricter schema

## Runtime Topology

- MCP transport: stdio
- Dashboard/API: `http://127.0.0.1:9091`
- React UI dev server: `http://127.0.0.1:5173`
- The UI connects to the backend through `/api/stream` for SSE updates.

The backend and MCP share one binary, but the HTTP server runs in its own goroutine, so the UI listener does not block MCP traffic.

## Schema

Each observation line uses this structure:

```json
{
  "id": "fact-20260502T120000000000000-...optional...",
  "type": "fact",
  "date": "YYYY-MM-DD",
  "observation": "string",
  "source": "gemini-3-flash",
  "author": "willscott73",
  "profile": "home-office-client",
  "supersedes": "optional-fact-reference"
}
```

The `id` and `supersedes` fields are used for correction tracking. Older files without IDs can still be read, and the migration tool can backfill them.

## Configuration

- `MCP_PROFILE`: host/client profile, for example `blueonion.gemini`
- `SYNAPSE_STORE_TYPE`: `git`, `local`, or `obsidian`
- `SYNAPSE_REPO_URL`: Git remote for the backing repository
- `SYNAPSE_LOCAL_PATH`: local checkout or vault path
- `SYNAPSE_OBSERVATION_PROFILE`: identity mapping for observation attribution
- `SYNAPSE_API_PORT`: HTTP dashboard/API port, default `9091`
- `SYNAPSE_AUTHOR`: explicit author override for writes
- `MCP_CLIENT_SOURCE`: source label written into observation records
- `OPENAI_API_KEY`: enables vector embeddings for search and link suggestions
- `OPENAI_BASE_URL`: optional OpenAI-compatible embeddings endpoint
- `OPENAI_EMBEDDING_MODEL`: defaults to `text-embedding-3-small`
- `OPENAI_EMBEDDING_DIMS`: optional reduced embedding dimension for supported models
- `rebuild_embeddings_cache` is repeatable and only warms the local cache; it does not mutate the Git-backed memory store.

## Development

```bash
go build ./cmd/synapse-bridge-mcp
go test ./...
npm --prefix ui run build
```

Run the backend with the MCP transport on stdio and the dashboard API on `9091`:

```bash
SYNAPSE_STORE_TYPE=git ./synapse-bridge-mcp
```

Run the UI dev server on `5173`:

```bash
npm --prefix ui run dev -- --host 0.0.0.0
```
