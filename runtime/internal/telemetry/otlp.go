// Package telemetry exports each finished run as one OpenTelemetry trace in the GenAI semantic conventions, encoded
// as OTLP over HTTP JSON on the standard library alone (RL-cc7d) and sent through the trace connection's fence.
package telemetry

import (
	"encoding/json"
	"strconv"
	"time"
)

// SchemaURL pins the one GenAI semantic conventions version the spans follow.
const SchemaURL = "https://opentelemetry.io/schemas/1.37.0"

const (
	scopeName    = "baori.guard"
	serviceName  = "baori-guard"
	kindInternal = 1
	kindClient   = 3
	statusError  = 2
)

// Attr is one span attribute: a string, an int, a bool or a float64.
type Attr struct {
	Key   string
	Value any
}

// Span is one span of a run's trace, before it is encoded.
type Span struct {
	TraceID string
	SpanID  string
	Parent  string
	Name    string
	Kind    int
	Start   time.Time
	End     time.Time
	Attrs   []Attr
	Error   string
	Failed  bool
}

type wireValue struct {
	String *string  `json:"stringValue,omitempty"`
	Int    *string  `json:"intValue,omitempty"`
	Bool   *bool    `json:"boolValue,omitempty"`
	Double *float64 `json:"doubleValue,omitempty"`
}

type wireAttr struct {
	Key   string    `json:"key"`
	Value wireValue `json:"value"`
}

type wireStatus struct {
	Code    int    `json:"code"`
	Message string `json:"message,omitempty"`
}

type wireSpan struct {
	TraceID    string      `json:"traceId"`
	SpanID     string      `json:"spanId"`
	Parent     string      `json:"parentSpanId,omitempty"`
	Name       string      `json:"name"`
	Kind       int         `json:"kind"`
	Start      string      `json:"startTimeUnixNano"`
	End        string      `json:"endTimeUnixNano"`
	Attributes []wireAttr  `json:"attributes"`
	Status     *wireStatus `json:"status,omitempty"`
}

type wireScope struct {
	Scope     map[string]string `json:"scope"`
	SchemaURL string            `json:"schemaUrl"`
	Spans     []wireSpan        `json:"spans"`
}

type wireResource struct {
	Resource   map[string][]wireAttr `json:"resource"`
	SchemaURL  string                `json:"schemaUrl"`
	ScopeSpans []wireScope           `json:"scopeSpans"`
}

type wireRequest struct {
	ResourceSpans []wireResource `json:"resourceSpans"`
}

func valueOf(value any) wireValue {
	switch typed := value.(type) {
	case bool:
		return wireValue{Bool: &typed}
	case int:
		text := strconv.Itoa(typed)
		return wireValue{Int: &text}
	case float64:
		return wireValue{Double: &typed}
	case string:
		return wireValue{String: &typed}
	}
	text := ""
	return wireValue{String: &text}
}

func attrsOf(attrs []Attr) []wireAttr {
	out := make([]wireAttr, 0, len(attrs))
	for _, attr := range attrs {
		out = append(out, wireAttr{Key: attr.Key, Value: valueOf(attr.Value)})
	}
	return out
}

func nanos(at time.Time) string {
	return strconv.FormatInt(at.UnixNano(), 10)
}

func encodeSpan(span Span) wireSpan {
	wire := wireSpan{
		TraceID: span.TraceID, SpanID: span.SpanID, Parent: span.Parent, Name: span.Name, Kind: span.Kind,
		Start: nanos(span.Start), End: nanos(span.End), Attributes: attrsOf(span.Attrs),
	}
	if span.Failed {
		wire.Status = &wireStatus{Code: statusError, Message: span.Error}
	}
	return wire
}

// Encode gives the OTLP over HTTP JSON body of one trace: one resource, one scope, the pinned schema url.
func Encode(spans []Span) ([]byte, error) {
	encoded := make([]wireSpan, 0, len(spans))
	for _, span := range spans {
		encoded = append(encoded, encodeSpan(span))
	}
	return json.Marshal(wireRequest{ResourceSpans: []wireResource{{
		Resource:   map[string][]wireAttr{"attributes": attrsOf([]Attr{{Key: "service.name", Value: serviceName}})},
		SchemaURL:  SchemaURL,
		ScopeSpans: []wireScope{{Scope: map[string]string{"name": scopeName}, SchemaURL: SchemaURL, Spans: encoded}},
	}}})
}
