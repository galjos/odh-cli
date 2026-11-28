<!--
SPDX-FileCopyrightText: 2026 Josef Gallmetzer

SPDX-License-Identifier: CC0-1.0
-->

# Agent Usage

`odh` is designed for automation and AI coding agents.

## Contract

- Use stdout only for command results.
- Use stderr for diagnostics.
- Return nonzero exit codes on errors.
- Treat exit code `2` as a bad invocation and exit code `1` as a runtime failure.
- Do not prompt interactively.
- Support JSON on data commands through `--json` or `--format json`.
- Default to compact table output for curated answer/discovery commands where raw JSON is usually too noisy: `odh traffic`, `odh a22 status`, `odh transit stops/departures/trip/journey/delay-stats`, `odh tourism types`, and `odh mobility types` / `odh mobility datatypes`.
- Keep examples public and unauthenticated.

This means agents can call `odh`, add `--json` when they need to parse stdout structurally, and treat stderr plus exit code as failure context.

Machine-readable command recipes live in [../evals/agent/recipes.json](../evals/agent/recipes.json). Use them as canonical starting paths for repeated traffic, transit, parking, EV, A22, and Tourism-event questions. They are recipes, not final answers: agents still need to inspect returned data and warnings.

For unfamiliar source questions, start with `odh datasets guide <topic> --format json`. It returns matching catalog entries, discovery commands, verification commands, and caveats. Treat that guide as a command-path planner, not proof that open rows exist.

Stable JSON fields for curated outputs are documented in [json-contracts.md](json-contracts.md). Prefer those fields over scraping table output. Task-oriented examples are in each command's `--help`.

Some discovery responses are cached locally for 24 hours to keep repeated agent loops fast. This cache is limited to static-ish metadata such as OpenAPI specs, Tourism taxonomy values, and Mobility type/origin/station/datatype discovery. Do not assume current-data commands are cached: latest measurements, traffic events, diagnostics, and GTFS-RT should be treated as fresh upstream calls unless a command documents an explicit cache.

The HTTP client retries transient `429` and `5xx` failures with bounded exponential backoff. If a command still exits `1`, treat it as a real runtime failure and do not silently invent data.

For bounded agent loops, put the global timeout before the subcommand:

```bash
odh --timeout 20s mobility latest --station-type ParkingStation --data-type free --format json
```

`odh doctor` is the exception: it owns a local `--timeout` (default 10s)
placed after the subcommand, for example `odh doctor --timeout 5s`, which
bounds only the doctor checks and is distinct from the global flag.

The default is no global command timeout so cold GTFS archive downloads can use
their documented longer download window. Use a timeout when the caller has its
own latency budget.

## Safe Starter Commands

```bash
odh version
odh doctor --timeout 5s # local doctor flag, not the global --timeout
odh apis
odh datasets guide "ev charging availability" --format json
odh datasets search parking
odh openapi mobility
odh tourism types --dataset event --limit 10
odh tourism types --dataset event --limit 10 --json
odh tourism poi --limit 1 --seed 42 --fields Detail.en.Title,GpsInfo
odh mobility types --kind event
odh mobility origins --station-type TrafficSensor
odh mobility stations --station-type ParkingStation --limit 5
odh mobility datatypes --station-type TrafficSensor --origin A22 --limit 1000
odh mobility datatypes --station-type TrafficSensor --origin A22 --limit 1000 --json
odh mobility events --origin A22 --latest --limit 20
odh gtfs datasets
odh gtfs realtime --dataset sta-time-tables --feed trip-updates --limit 5
odh transit stops search auer
odh transit departures --stop "Ora, Stazione di Ora" --date 2026-05-16 --around 14:05
odh transit trip --from auer --to brenner --date 2026-05-16 --time 14:05 --mode train
odh transit journey --from-stop-id Parentit:22021:301 --to-stop-id it:22021:730:0:1150 --date 2026-05-21 --time 16:40 --max-transfers 3
odh transit delay-stats --from auer --to brenner --time 14:05 --weekday saturday
odh traffic today --area ueberetsch-unterland --type roadworks --format table
odh traffic events --area bozen-unterland --from 2026-05-16 --to 2026-05-16 --json
odh traffic today --near 46.42,11.25 --radius 15km --json
odh mobility latest --station-type EChargingStation --data-type number-available --origin <ORIGIN> --active --fresh-within 24h --sort newest --request-limit 40000 --limit 5 --format table
odh diagnostics ev-charging --origin <ORIGIN> --fresh-within 24h
odh diagnostics parking-forecasts --origin "Municipality Merano" --fresh-within 2h
odh diagnostics tourism-events --date 2026-05-18
odh a22 status --limit 10
```

## Data Scope Rule

Open Data Hub is maintained by NOI Techpark and many of the current public Tourism and Mobility datasets are centered on South Tyrol / the Autonomous Province of Bolzano. Do not claim that every record is in South Tyrol unless the returned data supports that.

When geography matters, agents should inspect fields such as:

- Tourism: `GpsInfo`, `LocationInfo`, `RegionInfo`, `MunicipalityInfo`, `LicenseInfo`.
- Mobility: `sorigin`, `scode`, `stype`, `scoordinate`, `smetadata`.

## Generic Calls

When an endpoint is known from OpenAPI docs, use `odh call` instead of scraping a UI:

```bash
odh call tourism /v1/ODHActivityPoi \
  --param pagenumber=1 \
  --param pagesize=1 \
  --param seed=42 \
  --param fields=Detail.en.Title,GpsInfo
```

`--param` is repeatable and preserves comma-separated API values, so Tourism `fields=a,b,c` can be passed as one flag.

When the endpoint is not known yet, start with catalog and type discovery:

```bash
odh datasets guide <topic> --format json
odh datasets search <topic>
odh tourism types --dataset event
odh mobility types --kind station
odh mobility origins --station-type ParkingStation
odh mobility stations --station-type ParkingStation --limit 5
```

## Mobility Availability Questions

For current EV charging, parking, or similar availability questions, avoid parsing raw latest rows in upstream order. Open Data Hub can return old inactive stations first for some station/data-type combinations.

Use discovery first, then filtered latest measurements:

```bash
odh mobility origins --station-type EChargingStation --limit 30000
odh mobility datatypes --station-type EChargingStation --origin <ORIGIN> --limit 30000
odh mobility latest --station-type EChargingStation --data-type number-available --origin <ORIGIN> --active --fresh-within 24h --sort newest --request-limit 40000 --limit 10 --format table
```

The filtered `mobility latest` JSON output wraps measurements with `raw_count`, `count`, and `warnings`; the table/markdown output shows station, value, valid time, origin, and warnings. Report warnings when filters hide stale or inactive rows, and increase `--request-limit` when a question needs broader coverage than the inspected upstream rows. If a common datatype guess is wrong, for example `ParkingStation/number-free`, the CLI may print a hint such as using `free`.

For datatype discovery, prefer `--limit 1000` when an answer depends on completeness. `mobility origins`, `mobility stations`, `mobility datatypes`, and `mobility events` add a *truncation* entry to `warnings` whenever the result filled `--limit`, including the default limit; raise `--limit` until that truncation entry disappears before claiming a complete list. Other `warnings` entries are unrelated to `--limit` and do not go away — `mobility events` always carries the Timeseries feed caveat, so its `warnings` array is never empty.

## Data Quality Diagnostics

Before answering EV availability, parking forecast, or Tourism event-discovery questions, run the matching diagnostic command:

```bash
odh diagnostics ev-charging --origin <ORIGIN> --fresh-within 24h
odh diagnostics parking-forecasts --origin "Municipality Merano" --fresh-within 2h --forecast-minutes 60
odh diagnostics tourism-events --date 2026-05-18 --limit 20
```

Diagnostics return a `verdict` and `warnings`. Surface warnings in the final answer. Treat `unavailable` as "the checked request does not contain reliable current data", not as zero chargers, zero parking spaces, or proof that no Tourism events exist.

Use these defaults:

- EV availability: `--active --fresh-within 24h` through `odh diagnostics ev-charging`.
- Parking forecasts: current occupancy can be usable even when forecasts are stale; if the verdict is `current_only`, answer only with current occupancy.
- Tourism events: inspect `date_status`, `ActiveToday`, and `location_status`; missing GPS makes radius or place claims weak.

## Public Transport And Delay Questions

For public-transport timetable or live-feed questions, prefer the GTFS and transit commands before raw API calls:

```bash
odh datasets search train
odh gtfs datasets
odh gtfs realtime --dataset sta-time-tables --feed trip-updates --limit 5
odh transit stops search auer
odh transit departures --stop "Ora, Stazione di Ora" --date 2026-05-16 --around 14:05 --mode train
odh transit trip --from auer --to brenner --date 2026-05-16 --time 14:05 --mode train
odh transit stops search merano --limit 10
odh transit departures --stop-id <stop_id-from-search> --date 2026-05-16 --around 13:00 --mode train
odh transit trip --from-stop-id <origin-stop-id> --to-stop-id <destination-stop-id> --date 2026-05-16 --time 13:00 --mode train
odh transit journey --from-stop-id <origin-stop-id> --to-stop-id <destination-stop-id> --date 2026-05-16 --time 13:00 --max-transfers 3
odh transit journey --from-stop-id <origin-stop-id> --to-stop-id <destination-stop-id> --date 2026-05-16 --time 13:00 --max-transfers 3 --with-realtime --json
```

The transit layer reads the static STA GTFS archive and caches it locally for 24 hours. A cold cache download can be large, so transit commands allow a longer archive-download timeout than normal API calls and write a progress diagnostic to stderr while the archive is loading. Stop search supports common German/Italian aliases such as `auer` / `ora`, `brenner` / `brennero`, and `bozen` / `bolzano`.

Transit commands default to compact table output. Add `--json` when you need `matched_stops`, `from_stops`, `to_stops`, `archive`, or exact match-mode fields as structured data.

Transit JSON includes `source`, `source_detail`, `timetable_type`, archive metadata, and warnings. When `--with-realtime` is used, the `realtime` object includes GTFS-RT endpoints, feed timestamp, and matched entity counts.

If `transit departures`, `transit trip`, or `transit journey` returns a warning that a stop query matched many stops, narrow the stop wording with `odh transit stops search <query> --limit 5` and rerun with the returned `stop_id`: `--stop-id` for departures, or `--from-stop-id` / `--to-stop-id` for trip and journey matching. Parent station IDs are valid and expand to their child platform stops. This is the preferred agent pattern for ambiguous station names such as Merano or Bolzano.

Use `odh transit journey` for multi-leg public-transport questions such as "how do I get home by bus and train?" It performs static GTFS transfer planning with `--max-transfers`, `--min-transfer`, and `--max-duration`, and it can transfer between platforms in the same parent station or nearby stop cluster. For current same-day questions, add `--with-realtime --json`; this annotates returned static journey legs with matching current GTFS-RT trip delays, service alerts, adjusted times, and transfer-risk hints. It is still not a full live journey planner: missing realtime entities do not prove a trip is on time, and the CLI does not reroute around delays or cancellations. Use `odh transit trip` when the user specifically needs direct trip evidence for one vehicle.

For historical delay probability or "usual delay minutes", use:

```bash
odh transit delay-stats --from auer --to brenner --time 14:05 --weekday saturday
```

This currently returns `supported: false`. That is intentional: the public live GTFS-RT feed can describe current trip updates, but probability needs archived snapshots over time. Do not infer historical probabilities from a single live feed response.

## Handling Failures

Agents should treat exit code `2` as a usage bug in the invocation and exit code `1` as a runtime problem such as HTTP failure, invalid JSON, or unavailable upstream service.

`odh doctor` is the preferred first command when an agent needs to distinguish a bad invocation from a local install problem or an upstream Open Data Hub reachability problem.

## Traffic Data Caveat

Open Data Hub Mobility feeds can expose different traffic concepts as station measurements, events, and forecasts. For South Tyrol roadworks, closures, road events, and traffic restrictions, prefer the opinionated traffic layer:

```bash
odh traffic zones
odh traffic categories
odh traffic today --area ueberetsch-unterland --type roadworks --format table
odh traffic today --zone-id 6 --type closure --json
odh traffic events --area unterland --from 2026-05-16 --to 2026-05-16 --type closure --json
odh traffic search "road closed badia" --today --zone-id 6 --json
odh traffic today --near 46.42,11.25 --radius 15km
```

Traffic commands query Open Data Hub `PROVINCE_BZ` events and default to table output. Use `--json` or `--format json` for downstream parsing and `--format table` or `--format markdown` for direct human answers. Use `odh traffic zones` to discover upstream zone IDs, then pass `--zone-id` when broad regional filtering is more reliable than a local place-name alias. The traffic layer deduplicates rows, maps German/Italian event categories to stable English category names, filters expired/future rows by date, hides stale open-ended records by default, warns when timestamps look stale, reports the date of the newest row in the response, and warns when the upstream result filled `--limit`.

Use `odh traffic search <text>` for towns, roads, place names, and natural-language traffic wording. The CLI intentionally does not hardcode local village aliases; agents should broaden multilingual or local place names themselves, then call `traffic search` and/or `--zone-id`. The search layer only applies generic traffic-term normalization such as `closed`/`closure`/`roadblock` to `sperre`/`gesperrt`, and `roadworks` to `baustelle`.

By default these commands read a Mobility Timeseries event feed, not a live bulletin. An empty `traffic` result is not evidence that roads are clear, and neither is a result whose newest row is weeks old; report what the response actually contains, including the newest row date the CLI warns about.

### `--source content`

`--source content` answers the same three commands from the Content API `/v1/Announcement` road bulletin, which is where the province still publishes:

```bash
odh traffic today --source content --json
odh traffic today --source content --type closure --format table
odh traffic today --source content --near 46.42,11.25 --radius 10km --json
odh traffic today --source content --area pustertal --json
odh traffic search radroute --today --source content --json
odh traffic events --source content --from 2026-08-01 --to 2026-08-03 --include-expired --json
```

This source supports `--from`/`--to`/`--today`, `--near`/`--radius`, `--search`, `--type`, `--limit`, `--include-expired`, and `--zone-id`/`--area`. It **rejects** `--road` and `--type bike` with exit code 2, because announcements name the road only inside free text and carry no cycle tag — cycle notices are filed under the same tags as any other closure or roadwork, so a tag filter would drop real matches. Do not work around a rejection by dropping the constraint from the answer: either switch to `--source odh`, or narrow with `--near` or `--search` and say which you used.

`--zone-id` and `--area` work here by **geographic inference**, not by reading a field: the announcement's coordinates are matched against a committed table of ~1100 coordinates whose zone the Mobility feed recorded, and it matches when the nearest of them is within 2.0 km and carries a requested zone. Announcements farther away, or without coordinates, are unassignable — excluded and counted in a warning. The inferred zone is never written into `zone_id`, `zone`, or `zone_it`. Surface the warning the response emits, and say "in the area around X" rather than "the province filed this under zone X". Municipality aliases such as `--area kaltern` narrow only to the zone here, which the response also warns about; use `--search` when the answer must be about the village rather than the district.

Results leave `zone_id`, `road`, and `severity` empty, and the response warns about it. An empty value there means this source cannot supply the field, not that the event has no zone, road, or severity.

An announcement stays open until the provider sets an end time, so an absent `end` means ongoing — the key is omitted, not empty, so read it with `event.get("end")`. `active` is true only for announcements that overlap the requested range and have not ended yet; already-ended ones are hidden and counted in a warning unless `--include-expired` is passed. A `stale` flag here only means the record has not changed upstream for 30 days, which is normal for long-running restrictions and is not evidence that they are over.

If a user needs an exact public traffic bulletin, compare the Open Data Hub result with the official traffic service outside this CLI and state both the source and timestamp used. Do not imply that `odh traffic` silently switched to another upstream feed.

Agents should not infer live A22 traffic from `TrafficForecast` rows. Use `odh a22 status` when checking A22 because it keeps the two feeds apart, reports how many event rows came back and how recent the newest one is, and warns when forecast timestamps indicate non-current data. The A22 event feed is a Mobility Timeseries feed, not a live bulletin. It defaults to a compact table; add `--json --raw` when raw upstream rows are needed.

If the user asks for current traffic conditions, report the timestamp and feed type used. If the A22 event feed returns no rows, say that the feed returned no data rather than that there are no incidents, and check `odh call tourism /v1/Announcement --param source=a22 --param rawsort=-LastChange` instead of converting forecast rows into live incidents.

## Answer Patterns

Use these patterns when the CLI reports known data limitations:

- Historical train delays: "I can find the static timetable or journey, but `odh transit delay-stats` reports that historical delay probability is unsupported because no archived GTFS-RT history is available. I should not estimate usual delay minutes from one live feed snapshot."
- Stale traffic rows: "Open Data Hub returned only stale or hidden open-ended traffic rows for this query. I can mention them as caveated context, but not as confirmed current closures. Let me re-check the Content API bulletin with `odh traffic today --source content --json`, and compare with the official traffic service for an authoritative answer."
- Traffic filter rejected by the Content API: "The Content API bulletin has no zone, road, or severity fields, so `odh traffic --source content` refused the `--road` filter rather than returning a partial list. I ran the free-text search instead and I am reporting which filter I actually applied."
- Area filter inferred by the Content API: "The bulletin records carry coordinates but no zone, so `odh traffic --source content --area pustertal` selected the announcements nearest to coordinates the province historically tagged as that zone, within 2 km. These are notices in that area, not notices the province filed under that zone, and the CLI reported N it could not place at all."
- Parking forecasts: "Current parking occupancy is fresh, but the forecast diagnostic is `current_only`, so I can report current free spaces and should not present stale 60-minute forecasts as live predictions."
- A22 status: "The Open Data Hub A22 event feed returned no rows for this request, which does not tell me whether the motorway is clear. Forecast rows are forecast data, not current incidents, so I should not infer congestion or closures from them alone. For current notices I would check `odh call tourism /v1/Announcement --param source=a22 --param rawsort=-LastChange`."
- Tourism events: "The Tourism event diagnostic is unavailable or caveated because `onlyactive=true` returned date-inconsistent rows or records without GPS. I should avoid precise 'near me today' claims unless returned dates and coordinates support them."

## MCP Mode

For hosts that support Model Context Protocol tools, use `odh mcp serve`. The MCP surface mirrors the curated CLI commands, forces JSON for table-default commands, and includes `datasets_guide` for discovery-first command planning.

## Agent Evals

Use [evaluation.md](evaluation.md) and [../evals/agent/tasks.json](../evals/agent/tasks.json) to test whether agents can answer realistic Open Data Hub questions with the existing CLI surface.

The evals are intentionally outside the CLI. If an agent fails a prompt, first improve the skill guidance or the agent's command path. Add CLI surface only when repeated failures show the same missing bounded upstream vocabulary or mechanical discovery step.
