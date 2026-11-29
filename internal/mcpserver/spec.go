// SPDX-FileCopyrightText: 2026 Josef Gallmetzer
//
// SPDX-License-Identifier: MPL-2.0

// Package mcpserver exposes the curated odh command surface as Model
// Context Protocol tools. Every tool executes the corresponding CLI
// command in-process and returns its documented JSON output unchanged,
// so the JSON contracts in docs/json-contracts.md apply to MCP results
// as well.
package mcpserver

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"
)

type paramType string

const (
	paramString    paramType = "string"
	paramInteger   paramType = "integer"
	paramBoolean   paramType = "boolean"
	paramStringMap paramType = "object"
)

type param struct {
	name     string
	flag     string // CLI flag without leading dashes; empty means positional argument
	typ      paramType
	desc     string
	required bool
}

type toolSpec struct {
	name           string
	desc           string
	base           []string
	forceJSON      bool // append --json for commands that default to table output
	params         []param
	timeoutSeconds int // 0 means defaultTimeoutSeconds
}

const (
	defaultTimeoutSeconds = 60
	// Transit commands may download a GTFS archive on a cold cache,
	// which the CLI bounds at two minutes before falling back.
	transitTimeoutSeconds = 180
)

func (t toolSpec) timeout() time.Duration {
	seconds := t.timeoutSeconds
	if seconds <= 0 {
		seconds = defaultTimeoutSeconds
	}
	return time.Duration(seconds) * time.Second
}

func (t toolSpec) inputSchema() map[string]any {
	properties := map[string]any{}
	required := []string{}
	for _, p := range t.params {
		property := map[string]any{
			"type":        string(p.typ),
			"description": p.desc,
		}
		if p.typ == paramStringMap {
			property["additionalProperties"] = map[string]any{"type": "string"}
		}
		properties[p.name] = property
		if p.required {
			required = append(required, p.name)
		}
	}
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func (t toolSpec) findParam(name string) (param, bool) {
	for _, p := range t.params {
		if p.name == name {
			return p, true
		}
	}
	return param{}, false
}

// buildArgs converts validated tool arguments into a CLI argument vector.
func buildArgs(spec toolSpec, raw json.RawMessage) ([]string, error) {
	input := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &input); err != nil {
			return nil, fmt.Errorf("arguments must be a JSON object: %w", err)
		}
	}
	for name := range input {
		if _, ok := spec.findParam(name); !ok {
			return nil, fmt.Errorf("unknown argument %q for tool %q", name, spec.name)
		}
	}
	for _, p := range spec.params {
		if _, ok := input[p.name]; p.required && !ok {
			return nil, fmt.Errorf("argument %q is required for tool %q", p.name, spec.name)
		}
	}

	args := append([]string{}, spec.base...)

	// Positional arguments keep their declared order directly after the
	// command path.
	for _, p := range spec.params {
		if p.flag != "" {
			continue
		}
		value, ok := input[p.name]
		if !ok {
			continue
		}
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("argument %q must be a string", p.name)
		}
		args = append(args, text)
	}

	if spec.forceJSON {
		args = append(args, "--json")
	}

	for _, p := range spec.params {
		if p.flag == "" {
			continue
		}
		value, ok := input[p.name]
		if !ok {
			continue
		}
		switch p.typ {
		case paramString:
			text, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("argument %q must be a string", p.name)
			}
			if text != "" {
				args = append(args, "--"+p.flag, text)
			}
		case paramInteger:
			number, ok := value.(float64)
			if !ok || number != math.Trunc(number) {
				return nil, fmt.Errorf("argument %q must be an integer", p.name)
			}
			args = append(args, "--"+p.flag, strconv.Itoa(int(number)))
		case paramBoolean:
			truthy, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("argument %q must be a boolean", p.name)
			}
			if truthy {
				args = append(args, "--"+p.flag)
			}
		case paramStringMap:
			entries, ok := value.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("argument %q must be an object of string values", p.name)
			}
			keys := make([]string, 0, len(entries))
			for key := range entries {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				text, ok := entries[key].(string)
				if !ok {
					return nil, fmt.Errorf("argument %q value for key %q must be a string", p.name, key)
				}
				args = append(args, "--"+p.flag, key+"="+text)
			}
		default:
			return nil, fmt.Errorf("argument %q has unsupported type %q", p.name, p.typ)
		}
	}
	return args, nil
}

const trafficSourceParamDesc = "source: odh (Mobility Timeseries events) or content (live Content API bulletin; rejects road and type=bike; zone_id/area use 2km coordinate inference and omit zone_id/road/severity)"

var toolSpecs = []toolSpec{
	{
		name: "version",
		desc: "Report odh CLI version metadata.",
		base: []string{"version"},
	},
	{
		name: "doctor",
		desc: "Check local CLI health and Open Data Hub API reachability.",
		base: []string{"doctor"},
	},
	{
		name: "apis_list",
		desc: "List known public Open Data Hub API base and OpenAPI URLs.",
		base: []string{"apis"},
	},
	{
		name: "datasets_search",
		desc: "Search the curated Open Data Hub dataset catalog.",
		base: []string{"datasets", "search"},
		params: []param{
			{name: "query", typ: paramString, desc: "search terms, e.g. parking", required: true},
			{name: "domain", flag: "domain", typ: paramString, desc: "domain filter, e.g. tourism or mobility"},
		},
	},
	{
		name: "datasets_guide",
		desc: "Return discovery commands, verification commands, and caveats for an Open Data Hub topic.",
		base: []string{"datasets", "guide"},
		params: []param{
			{name: "query", typ: paramString, desc: "data topic, e.g. parking forecast or A22 traffic", required: true},
			{name: "domain", flag: "domain", typ: paramString, desc: "domain filter, e.g. tourism or mobility"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max matching datasets (0 = all)"},
		},
	},
	{
		name: "call_api",
		desc: "Call any registered Open Data Hub API path and return raw JSON. Escape hatch when no curated tool fits.",
		base: []string{"call"},
		params: []param{
			{name: "api", typ: paramString, desc: "API name, e.g. tourism or mobility", required: true},
			{name: "path", typ: paramString, desc: "API path, e.g. /v1/Event", required: true},
			{name: "params", flag: "param", typ: paramStringMap, desc: "query params as key/value strings (commas preserved)"},
		},
	},
	{
		name: "tourism_poi",
		desc: "Query Tourism points of interest. Verify coordinates/origins before location claims.",
		base: []string{"tourism", "poi"},
		params: []param{
			{name: "limit", flag: "limit", typ: paramInteger, desc: "POIs to request (default 1)"},
			{name: "page", flag: "page", typ: paramInteger, desc: "page number"},
			{name: "seed", flag: "seed", typ: paramString, desc: "randomization seed"},
			{name: "fields", flag: "fields", typ: paramString, desc: "comma-separated fields, e.g. Detail.en.Title,GpsInfo"},
		},
	},
	{
		name:      "tourism_types",
		desc:      "List Tourism taxonomy values before filtering Tourism queries.",
		base:      []string{"tourism", "types"},
		forceJSON: true,
		params: []param{
			{name: "dataset", flag: "dataset", typ: paramString, desc: "poi, event, event-topic, accommodation, article, venue, or tag (default poi)"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "records to request (default 100)"},
			{name: "page", flag: "page", typ: paramInteger, desc: "page number"},
		},
	},
	{
		name:      "mobility_types",
		desc:      "List Mobility station, event, or edge types.",
		base:      []string{"mobility", "types"},
		forceJSON: true,
		params: []param{
			{name: "kind", flag: "kind", typ: paramString, desc: "station, event, or edge (default station)"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max types (default 200)"},
		},
	},
	{
		name: "mobility_origins",
		desc: "Discover sorigin values for a Mobility station type. Raise limit if truncation warning appears.",
		base: []string{"mobility", "origins"},
		params: []param{
			{name: "station_type", flag: "station-type", typ: paramString, desc: "station type, e.g. TrafficSensor", required: true},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "station records to inspect (default 1000)"},
		},
	},
	{
		name: "mobility_stations",
		desc: "List Mobility station metadata (not measurements). origin is filtered locally after fetching; use where for server-side filtering.",
		base: []string{"mobility", "stations"},
		params: []param{
			{name: "station_type", flag: "station-type", typ: paramString, desc: "station type, e.g. ParkingStation", required: true},
			{name: "origin", flag: "origin", typ: paramString, desc: "optional sorigin filter (post-fetch)"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max stations to fetch (default 20)"},
			{name: "where", flag: "where", typ: paramString, desc: "server-side ODH where filter"},
		},
	},
	{
		name:      "mobility_datatypes",
		desc:      "List measurement data types for a Mobility station type and origin. Verify open rows with mobility_latest.",
		base:      []string{"mobility", "datatypes"},
		forceJSON: true,
		params: []param{
			{name: "station_type", flag: "station-type", typ: paramString, desc: "station type, e.g. TrafficSensor", required: true},
			{name: "origin", flag: "origin", typ: paramString, desc: "optional sorigin filter"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "records to inspect (default 1000; raise if truncated)"},
		},
	},
	{
		name: "mobility_latest",
		desc: "Query latest Mobility measurements. For current availability set active=true, fresh_within, and sort=newest, and check warnings/scoordinate.",
		base: []string{"mobility", "latest"},
		params: []param{
			{name: "station_type", flag: "station-type", typ: paramString, desc: "station type, e.g. EChargingStation", required: true},
			{name: "data_type", flag: "data-type", typ: paramString, desc: "data type (comma-separated allowed), e.g. number-available", required: true},
			{name: "origin", flag: "origin", typ: paramString, desc: "optional sorigin filter (discover via mobility_origins)"},
			{name: "active", flag: "active", typ: paramBoolean, desc: "keep only active stations"},
			{name: "fresh_within", flag: "fresh-within", typ: paramString, desc: "max age of mvalidtime, e.g. 24h or 7d"},
			{name: "sort", flag: "sort", typ: paramString, desc: "upstream, newest, oldest, or station"},
			{name: "request_limit", flag: "request-limit", typ: paramInteger, desc: "upstream rows to fetch before local filtering"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "measurements to return (default 5)"},
			{name: "where", flag: "where", typ: paramString, desc: "server-side ODH where filter"},
		},
	},
	{
		name: "mobility_events",
		desc: "Query raw Mobility Timeseries events (not a live bulletin). For current notices use call_api with api=tourism, path=/v1/Announcement, params={source: a22|PROVINCE_BZ, rawsort: -LastChange}.",
		base: []string{"mobility", "events"},
		params: []param{
			{name: "origin", flag: "origin", typ: paramString, desc: "event origin, e.g. A22"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max events (default 20)"},
		},
	},
	{
		name: "diagnostics_ev_charging",
		desc: "Data-quality verdict for EV charging availability. Check scoordinate before local claims.",
		base: []string{"diagnostics", "ev-charging"},
		params: []param{
			{name: "origin", flag: "origin", typ: paramString, desc: "optional sorigin filter (discover via mobility_origins)"},
			{name: "fresh_within", flag: "fresh-within", typ: paramString, desc: "freshness window (default 24h)"},
			{name: "request_limit", flag: "request-limit", typ: paramInteger, desc: "upstream rows to inspect (default 10000)"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max filtered rows (default 10)"},
		},
	},
	{
		name: "diagnostics_parking_forecasts",
		desc: "Data-quality verdict for parking occupancy (free_spaces) and forecasts (occupied_vehicles). If current_only, omit forecasts.",
		base: []string{"diagnostics", "parking-forecasts"},
		params: []param{
			{name: "origin", flag: "origin", typ: paramString, desc: "optional sorigin filter, e.g. Municipality Merano"},
			{name: "fresh_within", flag: "fresh-within", typ: paramString, desc: "freshness window (default 2h)"},
			{name: "forecast_minutes", flag: "forecast-minutes", typ: paramInteger, desc: "horizon in minutes (default 60)"},
			{name: "request_limit", flag: "request-limit", typ: paramInteger, desc: "upstream rows to inspect (default 10000)"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max filtered rows per feed (default 10)"},
		},
	},
	{
		name: "diagnostics_tourism_events",
		desc: "Data-quality verdict for Tourism events (date consistency and GPS availability).",
		base: []string{"diagnostics", "tourism-events"},
		params: []param{
			{name: "date", flag: "date", typ: paramString, desc: "date YYYY-MM-DD (default today)"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "events to inspect (default 20)"},
		},
	},
	{
		name:      "traffic_zones",
		desc:      "List South Tyrol PROVINCE_BZ traffic zone IDs.",
		base:      []string{"traffic", "zones"},
		forceJSON: true,
	},
	{
		name:      "traffic_categories",
		desc:      "List traffic event type filters and aliases.",
		base:      []string{"traffic", "categories"},
		forceJSON: true,
	},
	{
		name:      "traffic_search",
		desc:      "Search South Tyrol road events by text. Use source=content for current provincial notices.",
		base:      []string{"traffic", "search"},
		forceJSON: true,
		params: []param{
			{name: "source", flag: "source", typ: paramString, desc: trafficSourceParamDesc},
			{name: "query", typ: paramString, desc: "search text, e.g. road closed badia", required: true},
			{name: "today", flag: "today", typ: paramBoolean, desc: "restrict to today"},
			{name: "from", flag: "from", typ: paramString, desc: "start date YYYY-MM-DD"},
			{name: "to", flag: "to", typ: paramString, desc: "end date YYYY-MM-DD"},
			{name: "zone_id", flag: "zone-id", typ: paramString, desc: "zone ID from traffic_zones"},
			{name: "area", flag: "area", typ: paramString, desc: "area alias, e.g. ueberetsch-unterland"},
			{name: "type", flag: "type", typ: paramString, desc: "all, roadworks, closure, event, traffic, mountain-pass, bike, or radar"},
			{name: "road", flag: "road", typ: paramString, desc: "road filter, e.g. SP13 or SS42 (odh source only)"},
			{name: "near", flag: "near", typ: paramString, desc: "lat,lon"},
			{name: "radius", flag: "radius", typ: paramString, desc: "radius for near, e.g. 15km"},
			{name: "include_stale", flag: "include-stale", typ: paramBoolean, desc: "include stale open-ended events"},
			{name: "include_expired", flag: "include-expired", typ: paramBoolean, desc: "include expired/ended events"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max raw events (default 1000)"},
		},
	},
	{
		name:      "traffic_today",
		desc:      "List today's South Tyrol road events. Use source=content for current provincial notices.",
		base:      []string{"traffic", "today"},
		forceJSON: true,
		params: []param{
			{name: "source", flag: "source", typ: paramString, desc: trafficSourceParamDesc},
			{name: "area", flag: "area", typ: paramString, desc: "area alias, e.g. ueberetsch-unterland"},
			{name: "zone_id", flag: "zone-id", typ: paramString, desc: "zone ID from traffic_zones"},
			{name: "type", flag: "type", typ: paramString, desc: "all, roadworks, closure, event, traffic, mountain-pass, bike, or radar"},
			{name: "road", flag: "road", typ: paramString, desc: "road filter, e.g. SP13 or SS42 (odh source only)"},
			{name: "near", flag: "near", typ: paramString, desc: "lat,lon"},
			{name: "radius", flag: "radius", typ: paramString, desc: "radius for near, e.g. 15km"},
			{name: "include_stale", flag: "include-stale", typ: paramBoolean, desc: "include stale open-ended events"},
			{name: "include_expired", flag: "include-expired", typ: paramBoolean, desc: "include expired/ended events"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max raw events (default 1000)"},
		},
	},
	{
		name:      "traffic_events",
		desc:      "List South Tyrol road events for a date range. Use source=content for current provincial notices.",
		base:      []string{"traffic", "events"},
		forceJSON: true,
		params: []param{
			{name: "source", flag: "source", typ: paramString, desc: trafficSourceParamDesc},
			{name: "from", flag: "from", typ: paramString, desc: "start date YYYY-MM-DD"},
			{name: "to", flag: "to", typ: paramString, desc: "end date YYYY-MM-DD"},
			{name: "area", flag: "area", typ: paramString, desc: "area alias, e.g. ueberetsch-unterland"},
			{name: "zone_id", flag: "zone-id", typ: paramString, desc: "zone ID from traffic_zones"},
			{name: "type", flag: "type", typ: paramString, desc: "all, roadworks, closure, event, traffic, mountain-pass, bike, or radar"},
			{name: "road", flag: "road", typ: paramString, desc: "road filter, e.g. SP13 or SS42 (odh source only)"},
			{name: "near", flag: "near", typ: paramString, desc: "lat,lon"},
			{name: "radius", flag: "radius", typ: paramString, desc: "radius for near, e.g. 15km"},
			{name: "include_stale", flag: "include-stale", typ: paramBoolean, desc: "include stale open-ended events"},
			{name: "include_expired", flag: "include-expired", typ: paramBoolean, desc: "include expired/ended events"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max raw events (default 1000)"},
		},
	},
	{
		name:      "a22_status",
		desc:      "Inspect A22 Timeseries events and TrafficForecast (neither is a live bulletin). For live notices use call_api tourism /v1/Announcement (source=a22, rawsort=-LastChange); for live traffic level use mobility_latest on LinkStation lds_leggeri_desc/lds_pesanti_desc.",
		base:      []string{"a22", "status"},
		forceJSON: true,
		params: []param{
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max records per feed (default 20)"},
		},
	},
	{
		name: "gtfs_datasets",
		desc: "List Open Data Hub GTFS static and realtime dataset URLs.",
		base: []string{"gtfs", "datasets"},
	},
	{
		name: "gtfs_realtime",
		desc: "Inspect current GTFS-RT trip updates, vehicle positions, or alerts (live snapshot; missing entities do not prove on-time service).",
		base: []string{"gtfs", "realtime"},
		params: []param{
			{name: "dataset", flag: "dataset", typ: paramString, desc: "GTFS dataset ID (default sta-time-tables)"},
			{name: "feed", flag: "feed", typ: paramString, desc: "trip-updates, vehicle-positions, or service-alerts"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max entities (default 20)"},
			{name: "route_id", flag: "route-id", typ: paramString, desc: "route_id filter"},
			{name: "trip_id", flag: "trip-id", typ: paramString, desc: "trip_id filter"},
		},
	},
	{
		name:           "transit_stops_search",
		desc:           "Search STA GTFS stops and return stop/parent IDs. Run first when names are ambiguous.",
		base:           []string{"transit", "stops", "search"},
		forceJSON:      true,
		timeoutSeconds: transitTimeoutSeconds,
		params: []param{
			{name: "query", typ: paramString, desc: "stop name, e.g. merano", required: true},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max stops (default 20)"},
		},
	},
	{
		name:           "transit_departures",
		desc:           "List static GTFS departures for a stop (prefer stop_id; parent IDs expand to platforms).",
		base:           []string{"transit", "departures"},
		forceJSON:      true,
		timeoutSeconds: transitTimeoutSeconds,
		params: []param{
			{name: "stop", flag: "stop", typ: paramString, desc: "stop query (prefer stop_id)"},
			{name: "stop_id", flag: "stop-id", typ: paramString, desc: "exact GTFS stop_id or parent_station"},
			{name: "date", flag: "date", typ: paramString, desc: "YYYY-MM-DD (default today)"},
			{name: "around", flag: "around", typ: paramString, desc: "HH:MM"},
			{name: "window", flag: "window", typ: paramString, desc: "time window, e.g. 15m"},
			{name: "mode", flag: "mode", typ: paramString, desc: "all, train, bus, or cable-car"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max departures (default 20)"},
		},
	},
	{
		name:           "transit_trip",
		desc:           "Find direct static GTFS trips between two stops (use transit_journey for transfers).",
		base:           []string{"transit", "trip"},
		forceJSON:      true,
		timeoutSeconds: transitTimeoutSeconds,
		params: []param{
			{name: "from", flag: "from", typ: paramString, desc: "origin query"},
			{name: "to", flag: "to", typ: paramString, desc: "destination query"},
			{name: "from_stop_id", flag: "from-stop-id", typ: paramString, desc: "exact origin stop_id/parent_station"},
			{name: "to_stop_id", flag: "to-stop-id", typ: paramString, desc: "exact destination stop_id/parent_station"},
			{name: "date", flag: "date", typ: paramString, desc: "YYYY-MM-DD (default today)"},
			{name: "time", flag: "time", typ: paramString, desc: "HH:MM"},
			{name: "window", flag: "window", typ: paramString, desc: "time window, e.g. 15m"},
			{name: "mode", flag: "mode", typ: paramString, desc: "all, train, bus, or cable-car"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max trips (default 20)"},
		},
	},
	{
		name:           "transit_journey",
		desc:           "Plan static GTFS transfer journeys. with_realtime annotates static legs with GTFS-RT (no live rerouting).",
		base:           []string{"transit", "journey"},
		forceJSON:      true,
		timeoutSeconds: transitTimeoutSeconds,
		params: []param{
			{name: "from", flag: "from", typ: paramString, desc: "origin query"},
			{name: "to", flag: "to", typ: paramString, desc: "destination query"},
			{name: "from_stop_id", flag: "from-stop-id", typ: paramString, desc: "exact origin stop_id/parent_station"},
			{name: "to_stop_id", flag: "to-stop-id", typ: paramString, desc: "exact destination stop_id/parent_station"},
			{name: "date", flag: "date", typ: paramString, desc: "YYYY-MM-DD (default today)"},
			{name: "time", flag: "time", typ: paramString, desc: "earliest departure HH:MM"},
			{name: "max_transfers", flag: "max-transfers", typ: paramInteger, desc: "max transfers (default 3)"},
			{name: "max_duration", flag: "max-duration", typ: paramString, desc: "max duration (default 6h)"},
			{name: "min_transfer", flag: "min-transfer", typ: paramString, desc: "min transfer time, e.g. 3m"},
			{name: "mode", flag: "mode", typ: paramString, desc: "all, train, bus, or cable-car"},
			{name: "with_realtime", flag: "with-realtime", typ: paramBoolean, desc: "annotate static legs with GTFS-RT"},
			{name: "limit", flag: "limit", typ: paramInteger, desc: "max journeys (default 3)"},
		},
	},
	{
		name:           "transit_delay_stats",
		desc:           "Report availability of historical delay stats (currently unsupported without archived GTFS-RT).",
		base:           []string{"transit", "delay-stats"},
		forceJSON:      true,
		timeoutSeconds: transitTimeoutSeconds,
		params: []param{
			{name: "from", flag: "from", typ: paramString, desc: "origin query", required: true},
			{name: "to", flag: "to", typ: paramString, desc: "destination query", required: true},
			{name: "time", flag: "time", typ: paramString, desc: "HH:MM"},
			{name: "weekday", flag: "weekday", typ: paramString, desc: "weekday, e.g. saturday"},
		},
	},
}
