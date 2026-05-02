# synapse-bridge-mcp

A Go-based MCP server for managing shared memory via a git-backed repository.

## Features

- **Protocol-agnostic GitStore**: Supports both SSH and HTTPS repositories.
- **Profile-based SSH Authentication**: Automatically uses the correct SSH key based on the `MCP_PROFILE` environment variable.
- **Automated Git Operations**: Handles `pull --rebase --autostash`, `add`, `commit`, and `push` automatically on save.
- **Thread-safe**: Uses mutexes to prevent git index locking.
- **Memory Categories**: Maps directly to the `agent-memory` vault structure:
    - `synapse_capture_session`: Write to `00_Inbox/AI Captures/`
    - `synapse_store_device_fact`: Write to `10_Memory/Devices/`
    - `synapse_store_project_decision`: Write to `10_Memory/Projects/`
    - `synapse_store_user_preference`: Write to `10_Memory/Preferences/`
    - `synapse_store_procedure`: Write to `10_Memory/Procedures/`
    - `synapse_search_memory`: Global search across the vault.
    - `synapse_read_memory`: Read a specific memory note.
    - `synapse_list_memory`: List notes in a category.

## Configuration

- `MCP_PROFILE`: The host/client profile to use (e.g., `blueonion.gemini`). Defaults to `blueonion.gemini`.
- `SYNAPSE_REPO_URL`: (Optional) Override the default repository URL.
- `MCP_CLIENT`: (Optional) The client name for frontmatter attribution. Defaults to `gemini`.

## Profile Logic

The server constructs the private key path based on the profile:
`~/.config/synapse-core/keys/<host>/<client>/id_ed25519`

And uses the shared known hosts file:
`~/.config/synapse-core/known_hosts`

## Development

```bash
# Build
go build ./cmd/synapse-bridge-mcp

# Run
./synapse-bridge-mcp
```
