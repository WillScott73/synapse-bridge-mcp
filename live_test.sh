#!/bin/bash
set -e

BINARY="./synapse-bridge-mcp"
TEST_DIR="/tmp/synapse-test-vault"
rm -rf "$TEST_DIR"
mkdir -p "$TEST_DIR"

export SYNAPSE_STORE_TYPE="local"
export SYNAPSE_LOCAL_PATH="$TEST_DIR"
export MCP_PROFILE="blueonion.gemini"

function call_tool() {
  local method=$1
  local args=$2
  echo "Testing tool: $method with args: $args"
  echo "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"$method\",\"arguments\":$args}}" | $BINARY 2>/dev/null | jq .
  echo "----------------------------------------"
}

echo "Starting Live Systematic Test..."

# 1. Test Global Fact Storage
call_tool "store_global_fact" '{"entity":"MCP","observation":"Model Context Protocol is a standard for AI-Tool communication.","entity_type":"Protocol"}'
call_tool "store_global_fact" '{"entity":"MCP","observation":"It supports resources, prompts, and tools."}'

# 2. Test Project Update (also triggers keyword suggestion)
call_tool "remember_project_update" '{"project_id":"synapse-bridge","content":"Implemented the storage abstraction and tested with local backend. Mentions MCP.","status":"active"}'

# 3. Test Relationship Mapping
call_tool "map_relationship" '{"source_entity":"MCP","target_entity":"synapse-bridge"}'

# 4. Test Knowledge Recall
call_tool "recall_knowledge" '{"query":"Protocol"}'

# 5. Verify File Contents
echo "Verifying file structure on disk..."
ls -R "$TEST_DIR"
echo "--- Global Entity Content ---"
cat "$TEST_DIR/global/MCP.json"
echo "--- Project Note Content ---"
cat "$TEST_DIR/projects/synapse-bridge.md"
