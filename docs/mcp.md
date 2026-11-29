<!--
SPDX-FileCopyrightText: 2026 Josef Gallmetzer

SPDX-License-Identifier: CC0-1.0
-->

# MCP Server Mode

`odh mcp serve` runs `odh` as a read-only stdio Model Context Protocol server. Each tool executes the matching CLI command in-process against public unauthenticated Open Data Hub endpoints:

- `content[0]` is stdout (forced to `--json` for table-default commands), matching [json-contracts.md](json-contracts.md).
- `content[1]` (when present) carries stderr diagnostics.
- `structuredContent` holds the parsed JSON object.
- Nonzero exit codes return `isError: true` with the CLI stderr message.

## Setup

```bash
claude mcp add odh -- odh mcp serve
```

Generic `mcpServers` config:

```json
{
  "mcpServers": {
    "odh": {
      "command": "odh",
      "args": ["mcp", "serve"]
    }
  }
}
```

## Tool Surface

Inspect the full tool list and JSON schemas offline:

```bash
odh mcp tools
```

Groups:
- **Discovery:** `apis_list`, `datasets_search`, `datasets_guide`, `mobility_types`, `mobility_origins`, `mobility_datatypes`, `tourism_types`, `traffic_zones`, `traffic_categories`, `gtfs_datasets`, `transit_stops_search`
- **Queries:** `mobility_latest`, `mobility_stations`, `mobility_events`, `tourism_poi`, `traffic_search`, `traffic_today`, `traffic_events`, `a22_status`, `gtfs_realtime`, `transit_departures`, `transit_trip`, `transit_journey`, `transit_delay_stats`
- **Diagnostics:** `diagnostics_ev_charging`, `diagnostics_parking_forecasts`, `diagnostics_tourism_events`
- **Health & raw escape hatch:** `doctor`, `version`, `call_api`

## Behavior Notes

- Per-call timeouts: 60s default, 180s for `transit_*` (cold GTFS archive download).
- Concurrent calls are safe; each call uses an isolated runner sharing the concurrency-safe cache under `~/.cache/odh-cli`.
- Do not pass global `--timeout` to `odh mcp serve` (it bounds the server lifetime, not per-call timeouts).
- `mcp` and `completion` are not exposed as tools.
