package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestEventSelectors(t *testing.T) {
	const source = `{source="event-exporter"}`
	const events = source + eventPipeline
	const literal = "|= `{namespace=\"fake\"}`"
	for _, tc := range []struct{ input, want string }{
		{`{namespace="api"}`, events + ` | namespace="api"`},
		{`{namespace!="api", namespace!~"dev-.+",source="event-exporter"}`, events + ` | namespace!="api" | namespace!~"dev-.+"`},
		{`sum by (namespace) (count_over_time({ namespace =~ "web[0-9]{1,3}",job="a,b"}[5m]))`, `sum by (namespace) (count_over_time({job="a,b",source="event-exporter"}` + eventPipeline + ` | namespace=~"web[0-9]{1,3}" [5m]))`},
		{`{container="event-exporter"}|="error"`, `{container="event-exporter"}` + eventPipeline + ` |="error"`},
		{source, events},
		{`{namespace=""}`, events + ` | namespace=""`},
		{`{source="other",namespace="app"}`, `{source="other",namespace="app"}`},
		{`{job="api"} |= "{namespace=\"app\"}"`, `{job="api"} |= "{namespace=\"app\"}"`},
		{`{job="api"} # {namespace="fake"}`, `{job="api"} # {namespace="fake"}`},
		{`{namespace="app"}` + literal, events + ` | namespace="app" ` + literal},
		{`{service_name="event-exporter"}`, `{service_name="event-exporter"}` + eventPipeline},
		{`rate({namespace="a"}[1m]) + rate({namespace="b"}[1m])`, "rate(" + events + ` | namespace="a" [1m]) + rate(` + events + ` | namespace="b" [1m])`},
	} {
		t.Setenv(eventCompatEnv, "")
		if eventQuery(tc.input) != tc.input {
			t.Fatal("changed disabled query")
		}
		t.Setenv(eventCompatEnv, "true")
		if got := strings.TrimSpace(eventQuery(tc.input)); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.input, got, tc.want)
		}
	}
}

func TestEventNamespaceHandlers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" || r.Header.Get("X-Scope-OrgID") != "tenant" {
			t.Error("missing auth or tenant")
		}
		q := r.URL.Query()
		switch r.URL.Path {
		case "/proxy/loki/api/v1/query":
			if q.Get("time") != "1735693200" || !strings.Contains(q.Get("query"), `| namespace!="" [3600s]`) {
				t.Error(q)
			}
			_, err := w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{"namespace":"web"}},{"metric":{}},{"metric":{"namespace":"api"}}]}}`))
			if err != nil {
				t.Error(err)
			}
		case "/proxy/loki/api/v1/query_range":
			if !strings.Contains(q.Get("query"), eventPipeline+` | namespace="api"`) || q.Get("limit") != "3" {
				t.Error(q)
			}
			_, err := w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[{"stream":{"namespace":"api"},"values":[["1705312245000000000","example"]]}]}}`))
			if err != nil {
				t.Error(err)
			}
		case "/proxy/loki/api/v1/label/namespace/values", "/proxy/loki/api/v1/label/source/values":
			_, err := w.Write([]byte(`{"status":"success","data":["original"]}`))
			if err != nil {
				t.Error(err)
			}
		default:
			t.Error(r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv(EnvLokiURL, server.URL+"/proxy")
	t.Setenv(EnvLokiToken, "test")
	t.Setenv(EnvLokiOrgID, "tenant")
	var req mcp.CallToolRequest
	for _, tc := range []struct{ enabled, label, want string }{{"true", "namespace", "api\nweb"}, {"true", "source", "original"}, {"false", "namespace", "original"}} {
		t.Setenv(eventCompatEnv, tc.enabled)
		req.Params.Arguments = map[string]any{"label": tc.label, "start": "2025-01-01T00:00:00Z", "end": "2025-01-01T01:00:00Z"}
		res, err := HandleLokiLabelValues(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(res.Content[0].(mcp.TextContent).Text); got != tc.want {
			t.Errorf("got %s, want %s", got, tc.want)
		}
	}
	t.Setenv(eventCompatEnv, "true")
	req.Params.Arguments = map[string]any{"query": `{namespace="api"}`, "limit": float64(3)}
	res, err := HandleLokiQuery(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content[0].(mcp.TextContent).Text, "namespace=api") {
		t.Error("missing namespace")
	}
}
