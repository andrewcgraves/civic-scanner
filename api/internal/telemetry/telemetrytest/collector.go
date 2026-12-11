package telemetrytest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

type Span struct {
	Service string
	Name    string
}

type Collector struct {
	server   *httptest.Server
	mu       sync.Mutex
	paths    []string
	spans    []Span
	attrs    map[string][]string
	received []byte
}

func NewCollector(t testing.TB) *Collector {
	t.Helper()
	c := &Collector{attrs: map[string][]string{}}
	c.server = httptest.NewServer(http.HandlerFunc(c.receive))
	t.Cleanup(c.server.Close)
	return c
}

func (c *Collector) URL() string { return c.server.URL }

func (c *Collector) Paths() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.paths...)
}

func (c *Collector) Spans() []Span {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Span(nil), c.spans...)
}

func (c *Collector) AttributeKeys(span string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.attrs[span]...)
}

func (c *Collector) Received() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.received...)
}

func (c *Collector) receive(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var req coltrace.ExportTraceServiceRequest
	if strings.HasSuffix(r.URL.Path, "/v1/traces") {
		if err := proto.Unmarshal(body, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.paths = append(c.paths, r.URL.Path)
	c.received = append(c.received, body...)
	c.spans = append(c.spans, decodeSpans(&req)...)
	for _, rs := range req.GetResourceSpans() {
		for _, ss := range rs.GetScopeSpans() {
			for _, s := range ss.GetSpans() {
				for _, attr := range s.GetAttributes() {
					c.attrs[s.GetName()] = append(c.attrs[s.GetName()], attr.GetKey())
				}
			}
		}
	}
}

func decodeSpans(req *coltrace.ExportTraceServiceRequest) []Span {
	var spans []Span
	for _, rs := range req.GetResourceSpans() {
		service := ""
		for _, attr := range rs.GetResource().GetAttributes() {
			if attr.GetKey() == "service.name" {
				service = attr.GetValue().GetStringValue()
			}
		}
		for _, ss := range rs.GetScopeSpans() {
			for _, s := range ss.GetSpans() {
				spans = append(spans, Span{Service: service, Name: s.GetName()})
			}
		}
	}
	return spans
}
