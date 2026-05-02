#!/bin/bash
set -e

BINARY="./synapse-bridge-mcp"
export SYNAPSE_STORE_TYPE="git"
export MCP_PROFILE="blueonion.gemini"

function call_tool() {
  local method=$1
  local args=$2
  echo "Executing $method..."
  echo "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"$method\",\"arguments\":$args}}" | $BINARY > /dev/null 2>&1
}

echo "Generating Global Entities..."
call_tool "store_global_fact" '{"entity":"Proxmox","observation":"Open-source server virtualization management platform based on QEMU/KVM and LXC.","entity_type":"Platform"}'
call_tool "store_global_fact" '{"entity":"Tailscale","observation":"Zero config VPN that creates a secure mesh network between your devices.","entity_type":"Network"}'
call_tool "store_global_fact" '{"entity":"Pi-hole","observation":"Network-wide ad blocking via DNS sinkholing.","entity_type":"Tool"}'
call_tool "store_global_fact" '{"entity":"Gotify","observation":"Self-hosted server for sending and receiving push notifications.","entity_type":"Service"}'
call_tool "store_global_fact" '{"entity":"N8N","observation":"Extendable workflow automation tool that lets you connect anything.","entity_type":"Automation"}'
call_tool "store_global_fact" '{"entity":"Paperless-ngx","observation":"Document management system that transforms your physical documents into a searchable online archive.","entity_type":"App"}'
call_tool "store_global_fact" '{"entity":"Navidrome","observation":"Modern music server and streamer compatible with Subsonic/Airsonic.","entity_type":"Media"}'
call_tool "store_global_fact" '{"entity":"TDarr","observation":"Distributed transcoder system for automating media library processing.","entity_type":"Tool"}'
call_tool "store_global_fact" '{"entity":"Caddy","observation":"Enterprise-ready HTTP/2 web server with automatic HTTPS.","entity_type":"Infrastructure"}'
call_tool "store_global_fact" '{"entity":"Syncthing","observation":"Continuous file synchronization program that syncs files between two or more computers.","entity_type":"Tool"}'

echo "Generating Project Updates..."
call_tool "remember_project_update" '{"project_id":"Project-Helios","content":"Initial research into Solar Panel monitoring APIs completed.","status":"planning","confidence":"high"}'
call_tool "remember_project_update" '{"project_id":"Project-Argus","content":"Integrated Frigate with Gotify for real-time security alerts.","status":"active","confidence":"medium"}'
call_tool "remember_project_update" '{"project_id":"Project-Hermes","content":"Automated backup verification script now covers the Proxmox local storage.","status":"active","confidence":"high"}'
call_tool "remember_project_update" '{"project_id":"Project-Chronos","content":"Investigating system-wide NTP sync issues on the Piaware node.","status":"active","confidence":"low"}'
call_tool "remember_project_update" '{"project_id":"Project-Aether","content":"Air quality sensors deployed in the server room and integrated with Home Assistant.","status":"active","confidence":"high"}'
call_tool "remember_project_update" '{"project_id":"Project-Hephaestus","content":"3D printer management dashboard added to the lab landing page.","status":"completed","confidence":"high"}'
call_tool "remember_project_update" '{"project_id":"Project-Hestia","content":"Refining smart heating logic to account for outside temperature via OpenWeatherMap.","status":"active","confidence":"medium"}'
call_tool "remember_project_update" '{"project_id":"Project-Iris","content":"Aggregation of all homelab metrics into a single Grafana dashboard.","status":"active","confidence":"high"}'
call_tool "remember_project_update" '{"project_id":"Project-Atlas","content":"Planning the reorganization of the ZFS pools to increase parity overhead.","status":"planning","confidence":"medium"}'
call_tool "remember_project_update" '{"project_id":"Project-Nyx","content":"Scheduled midnight cleanup tasks now prune old Docker images and log artifacts.","status":"active","confidence":"high"}'

echo "Done. All data pushed to Gitea via MCP."
