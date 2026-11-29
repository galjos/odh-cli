// SPDX-FileCopyrightText: 2026 Josef Gallmetzer
//
// SPDX-License-Identifier: MPL-2.0

package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ExecFunc runs one CLI argument vector and returns its process exit
// code. Implementations must be safe for concurrent calls.
type ExecFunc func(ctx context.Context, args []string, stdout, stderr io.Writer) int

const serverInstructions = `odh exposes public Open Data Hub (NOI Techpark) data (mostly South Tyrol):
traffic, A22, mobility time series, STA GTFS/GTFS-RT transit, tourism, and diagnostics.

Rules:
- Discover before filtering (datasets_guide, mobility_origins, mobility_types, traffic_zones, transit_stops_search).
- Surface returned warnings and stderr diagnostics; never present stale, hidden, or empty feeds as current/clear.
- For current provincial road notices, pass source="content" on traffic_* tools (default source="odh" is a frozen Timeseries feed).
- Run diagnostics_* before answering EV availability, parking forecast, or Tourism event questions. In parking forecasts, current is free spaces and forecast is occupied vehicles.
- Unsupported capabilities (historical delay probabilities, past A22 incidents) are reported explicitly; do not guess.`

// New builds an MCP server exposing the curated odh tool surface.
// Tool calls are executed through exec.
func New(version string, exec ExecFunc) *mcp.Server {
	impl := &mcp.Implementation{
		Name:    "odh",
		Title:   "Open Data Hub CLI (unofficial)",
		Version: version,
	}
	server := mcp.NewServer(impl, &mcp.ServerOptions{Instructions: serverInstructions})
	for _, spec := range toolSpecs {
		tool := &mcp.Tool{
			Name:        spec.name,
			Description: spec.desc,
			InputSchema: spec.inputSchema(),
			Annotations: readOnlyAnnotations(),
		}
		server.AddTool(tool, newToolHandler(spec, exec))
	}
	return server
}

// ServeStdio runs the MCP server on stdin/stdout until the client
// disconnects or ctx is canceled.
func ServeStdio(ctx context.Context, version string, exec ExecFunc) error {
	return New(version, exec).Run(ctx, &mcp.StdioTransport{})
}

func newToolHandler(spec toolSpec, exec ExecFunc) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, err := buildArgs(spec, req.Params.Arguments)
		if err != nil {
			return errorResult(err.Error()), nil
		}
		ctx, cancel := context.WithTimeout(ctx, spec.timeout())
		defer cancel()

		var stdout, stderr bytes.Buffer
		exitCode := exec(ctx, args, &stdout, &stderr)
		diagnostics := strings.TrimSpace(stderr.String())
		if exitCode != 0 {
			message := diagnostics
			if message == "" {
				message = fmt.Sprintf("odh %s failed", strings.Join(args, " "))
			}
			return errorResult(fmt.Sprintf("%s (exit code %d)", message, exitCode)), nil
		}

		content := []mcp.Content{&mcp.TextContent{Text: strings.TrimSpace(stdout.String())}}
		if diagnostics != "" {
			content = append(content, &mcp.TextContent{Text: "stderr diagnostics:\n" + diagnostics})
		}
		result := &mcp.CallToolResult{Content: content}
		var structured map[string]any
		if json.Unmarshal(stdout.Bytes(), &structured) == nil && structured != nil {
			result.StructuredContent = structured
		}
		return result, nil
	}
}

func readOnlyAnnotations() *mcp.ToolAnnotations {
	destructive, openWorld := false, true
	return &mcp.ToolAnnotations{
		ReadOnlyHint: true, DestructiveHint: &destructive,
		IdempotentHint: true, OpenWorldHint: &openWorld,
	}
}

func errorResult(message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: message}},
	}
}

// ToolInfo describes one exposed MCP tool for listings outside an MCP
// session, such as odh mcp tools.
type ToolInfo struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
}

// Tools returns the exposed tool surface in registration order.
func Tools() []ToolInfo {
	infos := make([]ToolInfo, 0, len(toolSpecs))
	for _, spec := range toolSpecs {
		infos = append(infos, ToolInfo{
			Name:        spec.name,
			Description: spec.desc,
			InputSchema: spec.inputSchema(),
		})
	}
	return infos
}
