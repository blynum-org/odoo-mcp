# odoo-mcp

A read-only Model Context Protocol (MCP) server for Odoo, written in Go.
Connects an MCP-aware client (Claude Code, Claude Desktop, Cursor, Zed,
ChatGPT Desktop in Developer Mode) to a remote Odoo instance over its
JSON-RPC API and exposes a small set of typed read tools.

There is no generic `execute_kw`, no write/create/unlink. The
read-only guarantee is enforced by the tool surface, not by convention.

## Tools

| Tool | Purpose |
|---|---|
| `odoo_version` | Server version — connectivity sanity check |
| `odoo_search_read` | Search and read fields in one call |
| `odoo_read` | Read fields for given record ids |
| `odoo_search` | Search and return matching ids only |
| `odoo_search_count` | Count records matching a domain |
| `odoo_fields_get` | Inspect fields of a model |
| `odoo_name_search` | Look up records by display name |
| `odoo_list_models` | List installed models, optionally filtered |
| `odoo_describe` | Compact model summary (label + fields) |

## Build

Requires Go 1.25+.

```sh
go build -o odoo-mcp .
```

## Configure

The server reads connection settings from environment variables:

| Variable | Purpose |
|---|---|
| `ODOO_URL` | Base URL, e.g. `https://your-instance.odoo.com` |
| `ODOO_DB` | Database name |
| `ODOO_LOGIN` | User login (typically email) |
| `ODOO_API_KEY` | API key from Settings → Users → API Keys |

API keys are preferred over passwords — they're revocable and don't
require sharing the user's password with the server.

## Register with Claude Code

```sh
claude mcp add odoo /absolute/path/to/odoo-mcp \
  --env ODOO_URL=https://your-instance.odoo.com \
  --env ODOO_DB=your_database \
  --env ODOO_LOGIN=user@example.com \
  --env ODOO_API_KEY=...
```

To run multiple connections (e.g. staging + prod), register the binary
twice with different names and env blocks:

```sh
claude mcp add odoo-staging /path/to/odoo-mcp --env ODOO_URL=...
claude mcp add odoo-prod    /path/to/odoo-mcp --env ODOO_URL=...
```

## Register with Claude Desktop

Add to `~/.config/Claude/claude_desktop_config.json` (or the platform
equivalent):

```json
{
  "mcpServers": {
    "odoo": {
      "command": "/absolute/path/to/odoo-mcp",
      "env": {
        "ODOO_URL": "https://your-instance.odoo.com",
        "ODOO_DB": "your_database",
        "ODOO_LOGIN": "user@example.com",
        "ODOO_API_KEY": "..."
      }
    }
  }
}
```

## Tests

Unit tests (mocked HTTP):

```sh
go test ./...
```

Integration test (hits a real Odoo instance):

```sh
ODOO_URL=https://your-instance.odoo.com \
ODOO_DB=your_database \
ODOO_LOGIN=user@example.com \
ODOO_API_KEY=... \
  go test -tags integration -run TestE2E -timeout 60s
```

## Security notes

- API key auth only — no password support. Keys are revocable in Odoo
  under Settings → Users → your user → API Keys.
- The MCP layer exposes only read tools. Each handler hard-codes the
  Odoo method it calls (`search_read`, `read`, `search`, `search_count`,
  `fields_get`, `name_search`); there is no generic call-through.
- Authentication is performed on first tool call and the resulting UID
  is cached for the lifetime of the process.
- For staging instances exposed publicly: rotate the API key after any
  shared debugging session.

## Roadmap

- **Phase 1 (this release):** stdio transport — local subprocess use
  with Claude Code, Claude Desktop, Cursor, ChatGPT Desktop dev mode.
- **Phase 2:** HTTP/SSE transport (`--http :8080`) for self-hosted
  remote use with Claude.ai web Connectors and ChatGPT.com Apps. Will
  add bearer-token auth at the MCP layer for public exposure.

## License

MIT — see [LICENSE](LICENSE).
