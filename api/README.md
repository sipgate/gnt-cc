# gnt-cc Backend

An API wrapper with local/ldap authentication around one or more Ganeti RAPI backends

## Howto build & run

- Init your swag
```
go get github.com/swaggo/swag/cmd/swag
swag init
```

- Run
```
go run main.go
```

- Build
```
go build
```

- Test
```
go test ./... -cover
```

## API Documentation

You can access the API documentation through `/swagger/index.html` on your gnt-cc instance, e.g. `https://gnt-cc.example.com/swagger/index.html` or `http://localhost:8080/swagger/index.html`.

## Features

### Implemented

- Authentication with local or LDAP backend
- Integrated API documentation (using swagger)
- Enumerate clusters, nodes, instances, and jobs
- Read cluster, instance and job details
- Provide a WebSocket proxy to enable authenticated access to the VNC or Spice port of an instance (needs a HTML5 VNC or Spice client)
- Optional MCP server (read-only) so AI agents can inspect clusters, nodes, instances and jobs

### Planned

- implement the full RAPI functionallity

## Configuration

Please use the provided `config.yaml.example` as a template. The service expects to find a `config.yaml` file in its working directory. If you use systemd to start `gnt-cc`, please make sure to set the `WorkingDirectory` parameter to the folder in which `config.yaml` resides.

### Authentication Backends

Currently gnt-cc supports `builtin` or `ldap` as authentication backends. `builtin` uses a static and plaintext user/passwort list defined in `config.yaml` and should only be used for development. For production environments, use of the `ldap` backend is recommended. The `config.yaml.example` file contains templates for local users as well as LDAP configurations.

## MCP Server (AI agent access, read-only)

gnt-cc can expose the clusters to AI agents via the [Model Context Protocol](https://modelcontextprotocol.io) (MCP), served over streamable HTTP at `POST /mcp`. It is **disabled by default**; enable it in `config.yaml`:

```yaml
mcp:
  enabled: true
  apiKey: "<generate a random secret>"
```

The API key is the only supported authentication for now (OIDC/OAuth support is planned and will apply to both the web UI and MCP). Requests must send it as `Authorization: Bearer <key>` (or `X-Api-Key: <key>`).

Available tools (all strictly read-only — there are no start/shutdown/migrate/etc. tools, and the MCP server cannot modify anything):

| Tool | Description |
|---|---|
| `list_clusters` | Clusters configured in gnt-cc (call this first) |
| `get_cluster` | Node/instance counts, total CPU/memory, master node of one cluster |
| `list_nodes` / `get_node` | Node overview / single node with its primary+secondary instance lists |
| `list_instances` / `get_instance` | Instance overview / full instance details (disks, NICs, hypervisor, boot settings) |
| `list_jobs` / `get_job` | Recent jobs (newest first, capped at 50) / one job with its operation log |
| `search` | Case-insensitive name search across clusters, nodes and instances |

Memory/disk values are MiB; job timestamps are Unix seconds.

Note: the server does not advertise `tools.listChanged` — the tool set is static for the lifetime of the process, so clients have nothing to subscribe to. (Before this was disabled, clients speaking protocol 2026-07-28 opened a `subscriptions/listen` stream that could never fire, producing long-lived hanging POST requests in the log.)

**Security:** the API key travels in a request header. Serve MCP access over TLS (e.g. behind the same reverse proxy that terminates TLS for the web UI) or bind gnt-cc to loopback and let the agent connect locally. A key sent over plaintext HTTP is sniffable.

### Client configuration examples

All examples assume `https://gnt-cc.example.com/mcp` and the key stored in an environment variable `GNT_CC_MCP_KEY` (recommended over hardcoding).

**Claude Code** (`claude mcp add` or `.mcp.json` in the project):

```bash
claude mcp add --transport http gnt-cc https://gnt-cc.example.com/mcp --header "Authorization: Bearer ${GNT_CC_MCP_KEY}"
```

Claude Desktop (streamable HTTP remote servers are configured in `claude_desktop_config.json`; check your client version's remote-server support, otherwise use `mcp-remote`):

```json
{
  "mcpServers": {
    "gnt-cc": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "https://gnt-cc.example.com/mcp",
               "--header", "Authorization:Bearer ${GNT_CC_MCP_KEY}"]
    }
  }
}
```

**Pi** (`~/.pi/agent/mcp.json`):

```json
{
  "mcpServers": {
    "gnt-cc": {
      "url": "https://gnt-cc.example.com/mcp",
      "headers": { "Authorization": "Bearer ${GNT_CC_MCP_KEY}" },
      "description": "Read-only Ganeti cluster inspection via gnt-cc"
    }
  }
}
```

**OMP** (`.mcp.json` in the project root):

```json
{
  "mcpServers": {
    "gnt-cc": {
      "type": "http",
      "url": "https://gnt-cc.example.com/mcp",
      "headers": { "Authorization": "Bearer ${GNT_CC_MCP_KEY}" }
    }
  }
}
```

**OpenCode** (`opencode.json`):

```json
{
  "mcp": {
    "gnt-cc": {
      "type": "remote",
      "url": "https://gnt-cc.example.com/mcp",
      "headers": {
        "Authorization": "Bearer {env:GNT_CC_MCP_KEY}"
      }
    }
  }
}
```


## Development

### Ganeti Dummy Cluster

Use [this project](https://github.com/sipgate/ganeti-docker) to setup a fake ganeti cluster on your local machine.
