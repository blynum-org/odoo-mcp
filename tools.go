package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// RegisterTools wires every read-only Odoo tool into the MCP server.
// The tool surface is small and typed; there is no generic execute_kw.
func RegisterTools(s *server.MCPServer, c *Client) {
	s.AddTool(versionTool(), versionHandler(c))
	s.AddTool(searchReadTool(), searchReadHandler(c))
	s.AddTool(readTool(), readHandler(c))
	s.AddTool(searchTool(), searchHandler(c))
	s.AddTool(searchCountTool(), searchCountHandler(c))
	s.AddTool(fieldsGetTool(), fieldsGetHandler(c))
	s.AddTool(nameSearchTool(), nameSearchHandler(c))
	s.AddTool(listModelsTool(), listModelsHandler(c))
	s.AddTool(describeTool(), describeHandler(c))
}

// ---- helpers ---------------------------------------------------------------

func resultJSON(v any) (*mcp.CallToolResult, error) {
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return mcp.NewToolResultError("encode result: " + err.Error()), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

func resultRaw(raw json.RawMessage) (*mcp.CallToolResult, error) {
	// Re-indent for readability
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return mcp.NewToolResultText(string(raw)), nil
	}
	return resultJSON(v)
}

func parseDomain(raw string) ([]any, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []any{}, nil
	}
	var d []any
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return nil, fmt.Errorf("domain must be a JSON array (e.g. [[\"state\",\"=\",\"done\"]]): %w", err)
	}
	return d, nil
}

func parseStringList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if strings.HasPrefix(raw, "[") {
		var out []string
		if err := json.Unmarshal([]byte(raw), &out); err == nil {
			return out
		}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseIntList(raw string) ([]int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("ids is required")
	}
	if strings.HasPrefix(raw, "[") {
		var out []int
		if err := json.Unmarshal([]byte(raw), &out); err == nil {
			return out, nil
		}
		return nil, fmt.Errorf("ids must be a JSON array of integers (e.g. [1,2,3])")
	}
	var out []int
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(p, "%d", &n); err != nil {
			return nil, fmt.Errorf("invalid id %q: %w", p, err)
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("ids is required")
	}
	return out, nil
}

func toAnyInts(ints []int) []any {
	out := make([]any, len(ints))
	for i, v := range ints {
		out[i] = v
	}
	return out
}

func ifNonEmpty(m map[string]any, k string, v any) {
	switch x := v.(type) {
	case string:
		if x != "" {
			m[k] = x
		}
	case []string:
		if len(x) > 0 {
			m[k] = x
		}
	case int:
		if x != 0 {
			m[k] = x
		}
	default:
		if v != nil {
			m[k] = v
		}
	}
}

// ---- tools -----------------------------------------------------------------

func versionTool() mcp.Tool {
	return mcp.NewTool("odoo_version",
		mcp.WithDescription("Return the Odoo server version. Useful as a connectivity sanity check."),
		mcp.WithReadOnlyHintAnnotation(true),
	)
}

func versionHandler(c *Client) server.ToolHandlerFunc {
	return func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		raw, err := c.VersionInfo(ctx)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return resultRaw(raw)
	}
}

func searchReadTool() mcp.Tool {
	return mcp.NewTool("odoo_search_read",
		mcp.WithDescription("Search records and read fields in one call. Equivalent to Odoo's search_read."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("model", mcp.Required(),
			mcp.Description("Odoo model technical name, e.g. 'res.partner', 'purchase.order'.")),
		mcp.WithString("domain",
			mcp.Description("JSON array domain, e.g. [[\"state\",\"=\",\"done\"]]. Empty = all records.")),
		mcp.WithString("fields",
			mcp.Description("Comma-separated fields, or JSON array. Empty = all readable fields.")),
		mcp.WithNumber("limit",
			mcp.Description("Max records to return. Default 80, max recommended 500.")),
		mcp.WithNumber("offset",
			mcp.Description("Pagination offset.")),
		mcp.WithString("order",
			mcp.Description("ORDER BY clause, e.g. 'id desc' or 'create_date desc'.")),
	)
}

func searchReadHandler(c *Client) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		model := req.GetString("model", "")
		if model == "" {
			return mcp.NewToolResultError("model is required"), nil
		}
		domain, err := parseDomain(req.GetString("domain", ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		kwargs := map[string]any{}
		if fields := parseStringList(req.GetString("fields", "")); len(fields) > 0 {
			kwargs["fields"] = fields
		}
		limit := req.GetInt("limit", 0)
		if limit == 0 {
			limit = 80
		}
		kwargs["limit"] = limit
		if offset := req.GetInt("offset", 0); offset > 0 {
			kwargs["offset"] = offset
		}
		ifNonEmpty(kwargs, "order", req.GetString("order", ""))

		raw, err := c.ExecuteKw(ctx, model, "search_read", []any{domain}, kwargs)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return resultRaw(raw)
	}
}

func readTool() mcp.Tool {
	return mcp.NewTool("odoo_read",
		mcp.WithDescription("Read fields for given record ids."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("model", mcp.Required(), mcp.Description("Odoo model technical name.")),
		mcp.WithString("ids", mcp.Required(),
			mcp.Description("Record ids: JSON array '[1,2,3]' or comma list '1,2,3'.")),
		mcp.WithString("fields",
			mcp.Description("Comma-separated fields, or JSON array. Empty = all readable fields.")),
	)
}

func readHandler(c *Client) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		model := req.GetString("model", "")
		if model == "" {
			return mcp.NewToolResultError("model is required"), nil
		}
		ids, err := parseIntList(req.GetString("ids", ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		kwargs := map[string]any{}
		if fields := parseStringList(req.GetString("fields", "")); len(fields) > 0 {
			kwargs["fields"] = fields
		}
		raw, err := c.ExecuteKw(ctx, model, "read", []any{toAnyInts(ids)}, kwargs)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return resultRaw(raw)
	}
}

func searchTool() mcp.Tool {
	return mcp.NewTool("odoo_search",
		mcp.WithDescription("Search and return matching record ids only."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("model", mcp.Required(), mcp.Description("Odoo model.")),
		mcp.WithString("domain", mcp.Description("JSON array domain.")),
		mcp.WithNumber("limit", mcp.Description("Max ids. Default 80.")),
		mcp.WithNumber("offset", mcp.Description("Pagination offset.")),
		mcp.WithString("order", mcp.Description("ORDER BY clause.")),
	)
}

func searchHandler(c *Client) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		model := req.GetString("model", "")
		if model == "" {
			return mcp.NewToolResultError("model is required"), nil
		}
		domain, err := parseDomain(req.GetString("domain", ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		kwargs := map[string]any{}
		limit := req.GetInt("limit", 0)
		if limit == 0 {
			limit = 80
		}
		kwargs["limit"] = limit
		if offset := req.GetInt("offset", 0); offset > 0 {
			kwargs["offset"] = offset
		}
		ifNonEmpty(kwargs, "order", req.GetString("order", ""))
		raw, err := c.ExecuteKw(ctx, model, "search", []any{domain}, kwargs)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return resultRaw(raw)
	}
}

func searchCountTool() mcp.Tool {
	return mcp.NewTool("odoo_search_count",
		mcp.WithDescription("Count records matching a domain."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("model", mcp.Required(), mcp.Description("Odoo model.")),
		mcp.WithString("domain", mcp.Description("JSON array domain.")),
	)
}

func searchCountHandler(c *Client) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		model := req.GetString("model", "")
		if model == "" {
			return mcp.NewToolResultError("model is required"), nil
		}
		domain, err := parseDomain(req.GetString("domain", ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		raw, err := c.ExecuteKw(ctx, model, "search_count", []any{domain}, nil)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return resultRaw(raw)
	}
}

func fieldsGetTool() mcp.Tool {
	return mcp.NewTool("odoo_fields_get",
		mcp.WithDescription("Inspect fields of a model. Returns field name, type, relation, label, help."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("model", mcp.Required(), mcp.Description("Odoo model.")),
		mcp.WithString("fields", mcp.Description("Restrict to these field names (comma list or JSON array). Empty = all.")),
		mcp.WithString("attributes",
			mcp.Description("Attributes to return per field (comma list). Default: 'string,type,relation,help,required,readonly,store'.")),
	)
}

func fieldsGetHandler(c *Client) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		model := req.GetString("model", "")
		if model == "" {
			return mcp.NewToolResultError("model is required"), nil
		}
		fields := parseStringList(req.GetString("fields", ""))
		attrs := parseStringList(req.GetString("attributes", ""))
		if len(attrs) == 0 {
			attrs = []string{"string", "type", "relation", "help", "required", "readonly", "store"}
		}
		kwargs := map[string]any{"attributes": attrs}
		args := []any{}
		if len(fields) > 0 {
			args = append(args, fields)
		}
		raw, err := c.ExecuteKw(ctx, model, "fields_get", args, kwargs)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return resultRaw(raw)
	}
}

func nameSearchTool() mcp.Tool {
	return mcp.NewTool("odoo_name_search",
		mcp.WithDescription("Look up records by display name. Returns [id, name] pairs."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("model", mcp.Required(), mcp.Description("Odoo model.")),
		mcp.WithString("name", mcp.Description("Substring to search for. Empty = first N records.")),
		mcp.WithString("domain", mcp.Description("Optional JSON array domain.")),
		mcp.WithNumber("limit", mcp.Description("Max results. Default 20.")),
	)
}

func nameSearchHandler(c *Client) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		model := req.GetString("model", "")
		if model == "" {
			return mcp.NewToolResultError("model is required"), nil
		}
		name := req.GetString("name", "")
		domain, err := parseDomain(req.GetString("domain", ""))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		limit := req.GetInt("limit", 0)
		if limit == 0 {
			limit = 20
		}
		kwargs := map[string]any{
			"name":     name,
			"args":     domain,
			"operator": "ilike",
			"limit":    limit,
		}
		raw, err := c.ExecuteKw(ctx, model, "name_search", []any{}, kwargs)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return resultRaw(raw)
	}
}

func listModelsTool() mcp.Tool {
	return mcp.NewTool("odoo_list_models",
		mcp.WithDescription("List installed Odoo models. Optional filter on model name (ilike)."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("filter", mcp.Description("Substring to filter model names by. Empty = all.")),
		mcp.WithNumber("limit", mcp.Description("Max results. Default 200.")),
	)
}

func listModelsHandler(c *Client) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		filter := req.GetString("filter", "")
		limit := req.GetInt("limit", 0)
		if limit == 0 {
			limit = 200
		}
		domain := []any{}
		if filter != "" {
			domain = []any{[]any{"model", "ilike", filter}}
		}
		kwargs := map[string]any{
			"fields": []string{"model", "name", "transient"},
			"limit":  limit,
			"order":  "model asc",
		}
		raw, err := c.ExecuteKw(ctx, "ir.model", "search_read", []any{domain}, kwargs)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return resultRaw(raw)
	}
}

func describeTool() mcp.Tool {
	return mcp.NewTool("odoo_describe",
		mcp.WithDescription("Convenience: return a compact description of a model — its label, plus a short list of fields (name, type, relation, label)."),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("model", mcp.Required(), mcp.Description("Odoo model.")),
	)
}

func describeHandler(c *Client) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		model := req.GetString("model", "")
		if model == "" {
			return mcp.NewToolResultError("model is required"), nil
		}
		// Model meta
		modelDomain := []any{[]any{"model", "=", model}}
		modelKwargs := map[string]any{"fields": []string{"model", "name", "transient", "info"}, "limit": 1}
		modelRaw, err := c.ExecuteKw(ctx, "ir.model", "search_read", []any{modelDomain}, modelKwargs)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		// Fields
		fieldsKwargs := map[string]any{
			"attributes": []string{"string", "type", "relation", "help", "required"},
		}
		fieldsRaw, err := c.ExecuteKw(ctx, model, "fields_get", []any{}, fieldsKwargs)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		var modelInfo []any
		_ = json.Unmarshal(modelRaw, &modelInfo)
		var fields any
		_ = json.Unmarshal(fieldsRaw, &fields)
		return resultJSON(map[string]any{
			"model":  model,
			"meta":   modelInfo,
			"fields": fields,
		})
	}
}
