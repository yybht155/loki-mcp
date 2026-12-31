# Loki MCP Server

Query Grafana Loki directly from an MCP client. No Grafana server is required.

This project was forked from [scottlepp/loki-mcp](https://github.com/grafana-cold-storage/loki-mcp), now archived by Grafana.

## Quick start

From the repository root with Go 1.24.4 or later:

```sh
go build -o loki-mcp-server ./cmd/server
LOKI_URL=http://localhost:3100 ./loki-mcp-server
```

The server starts **stdio and HTTP together**. For stdio, configure your MCP client
to launch the binary by absolute path. For HTTP, connect to:

- Streamable HTTP: `http://localhost:8080/stream`
- Health check: `GET /healthz` returns 200 when the HTTP listener is up. It does not test Loki connectivity or credentials.
- Legacy SSE: `http://localhost:8080/sse` (messages go to `/mcp`)

The HTTP listener binds to all interfaces and does not authenticate MCP clients.
Restrict network access even when using stdio. Loki credentials only authenticate
outgoing requests.

### Docker

Set `LOKI_URL` to an address reachable from inside the container. This example
publishes the MCP port on the host's loopback interface only:

```sh
docker build -t loki-mcp-server .
docker run --rm -i -p 127.0.0.1:8080:8080 -e LOKI_URL loki-mcp-server
```

## Build artifacts

After checks pass, pushes to `main` publish `ghcr.io/yybht155/loki-mcp:latest`
for Linux amd64 and arm64. GHCR retains only the latest index and the two
platform images it references. Older digests are removed after verification.
Pull requests and manual runs never publish images.

The [build workflow](https://github.com/yybht155/loki-mcp/actions/workflows/build.yml)
runs on pushes and pull requests to `main` and by manual dispatch.
Download the artifact for Linux `amd64` (x86-64) or `arm64` and unzip it.
Extract the server archive with `tar -xzf`, or import the image archive with
`docker load -i`. The image is tagged `loki-mcp:<commit-sha>`.

## Configuration

| Variable | Purpose |
| --- | --- |
| `LOKI_URL` | Loki base URL (default: `http://localhost:3100`) |
| `LOKI_ORG_ID` | Default tenant for the `X-Scope-OrgID` header |
| `LOKI_USERNAME`, `LOKI_PASSWORD` | HTTP Basic authentication |
| `LOKI_TOKEN` | Bearer token; takes precedence over Basic authentication |
| `PORT` | HTTP port (default: `8080`) |
| `LOKI_EVENT_NAMESPACE_COMPAT` | Set to `true` only for dedicated Kubernetes event-exporter instances (default: off). |

In compatibility mode, namespace selectors without an explicit source target
`source="event-exporter"`. Selectors for this source or container extract
`involvedObject.namespace` from JSON before filtering and aggregation. Events
without a namespace use an empty value; invalid JSON is excluded. Namespace
discovery uses an instant aggregation over the requested time range, not the
label index. This increases query work and does not change stored logs.

Inject secrets at runtime. When `LOKI_PASSWORD` or `LOKI_TOKEN` is set, tools
reject a different `url`. Callers can override the default tenant with `org`;
enforce tenant access at the Loki gateway.

## Tools

| Tool | Required input | Returns |
| --- | --- | --- |
| `loki_label_names` | None | Available label names |
| `loki_label_values` | `label` | Values for one label |
| `loki_query` | `query` | Log lines or metric series from a LogQL range query |

Queries default to the last hour. Set `start` and `end` using relative times
such as `-15m`, `now`, or RFC 3339 timestamps. For `loki_query`, the default
log limit is 100 and `format` accepts `raw` (default), `text`, or `json`.

Example `loki_query` arguments for counting errors in five-minute windows:

```json
{
  "query": "sum(count_over_time({job=\"api\"} |= \"ERROR\" [5m]))",
  "start": "-1h",
  "end": "now",
  "format": "json"
}
```

## Tests

```sh
go test ./...
go vet ./...
```

## License

The [upstream README](https://github.com/grafana-cold-storage/loki-mcp#license) specifies the MIT License.
