package handlers

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	eventCompatEnv = "LOKI_EVENT_NAMESPACE_COMPAT"
	eventSource    = `source="event-exporter"`
	// Use a distinct name: Loki suffixes extracted labels that collide with a stream label.
	// Missing namespaces (e.g. Nodes) must not inherit the literal template.
	eventPipeline = ` | json mcp_event_ns="involvedObject.namespace" | __error__=""` +
		" | label_format namespace=`{{.mcp_event_ns | default \"\"}}` | drop mcp_event_ns"
)

func eventCompatEnabled() bool {
	return strings.EqualFold(os.Getenv(eventCompatEnv), "true")
}

// Recognize only stream selectors. Skip comments, quoted LogQL strings and
// raw strings (including line_format templates) without interpreting them.
const quotedLogQL = `"(?:\\.|[^"\\])*"|\x60[^\x60]*\x60`

var (
	logQLPart       = regexp.MustCompile(quotedLogQL + `|#[^\n]*|\{(?:` + quotedLogQL + `|[^{}"\x60])*\}`)
	selectorMatcher = regexp.MustCompile(`^\s*([a-zA-Z_][a-zA-Z_0-9]*)\s*(=~|!~|!=|=)\s*(` + quotedLogQL + `)\s*(,|$)`)
)

func eventQuery(query string) string {
	if !eventCompatEnabled() {
		return query
	}
	return logQLPart.ReplaceAllStringFunc(query, func(part string) string {
		if part[0] != '{' {
			return part
		}
		rest := part[1 : len(part)-1]
		var keep, filters []string
		event := false
		for strings.TrimSpace(rest) != "" {
			match := selectorMatcher.FindStringSubmatch(rest)
			if match == nil {
				return part
			}
			rest = rest[len(match[0]):]
			key, op, value := match[1], match[2], match[3]
			matcher := key + op + value
			if key == "namespace" {
				filters = append(filters, matcher)
				continue
			}
			if key == "source" || key == "container" || key == "service_name" {
				literal, err := strconv.Unquote(value)
				if op == "=" && err == nil && literal == "event-exporter" {
					event = true
				} else if key == "source" || op == "=" {
					return part
				}
			}
			keep = append(keep, matcher)
		}
		if !event {
			if len(filters) == 0 {
				return part
			}
			keep = append(keep, eventSource)
		}
		out := "{" + strings.Join(keep, ",") + "}" + eventPipeline
		if len(filters) > 0 {
			out += " | " + strings.Join(filters, " | ")
		}
		return out + " "
	})
}

// The labels API only sees indexed labels. Evaluate a single aggregation at
// the requested end time instead of downloading or sampling event bodies.
func eventNamespaces(ctx context.Context, base string, start, end int64, username, password, token, org string) (*LokiLabelValuesResult, error) {
	if end <= start {
		return nil, fmt.Errorf("end must be after start")
	}
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/loki/api/v1") {
		u.Path += "/loki/api/v1"
	}
	u.Path += "/query"
	params := u.Query()
	params.Set("time", strconv.FormatInt(end, 10))
	params.Set("query", fmt.Sprintf(`sum by (namespace) (count_over_time({%s}%s | namespace!="" [%ds]))`, eventSource, eventPipeline, end-start))
	u.RawQuery = params.Encode()
	result, err := executeLokiQuery(ctx, u.String(), username, password, token, org)
	if err != nil {
		return nil, err
	}
	if result.Data.ResultType != "vector" {
		return nil, fmt.Errorf("unexpected Loki namespace result type %q", result.Data.ResultType)
	}
	values := &LokiLabelValuesResult{Status: "success"}
	for _, entry := range result.Data.Result {
		if entry.Metric != nil {
			if ns := (*entry.Metric)["namespace"]; ns != "" {
				values.Data = append(values.Data, ns)
			}
		}
	}
	sort.Strings(values.Data)
	return values, nil
}
