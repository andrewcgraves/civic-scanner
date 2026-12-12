package spectest

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

const specFile = "openapi/v1.yaml"

var specPath = sync.OnceValues(func() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, specFile)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s above the working directory", specFile)
		}
		dir = parent
	}
})

var specDoc = sync.OnceValues(func() (*openapi3.T, error) {
	path, err := specPath()
	if err != nil {
		return nil, err
	}
	doc, err := openapi3.NewLoader().LoadFromFile(path)
	if err != nil {
		return nil, err
	}
	if err := doc.Validate(openapi3.NewLoader().Context); err != nil {
		return nil, err
	}
	closeResponses(doc)
	return doc, nil
})

var specRouter = sync.OnceValues(func() (routers.Router, error) {
	doc, err := specDoc()
	if err != nil {
		return nil, err
	}
	openapi3filter.RegisterBodyDecoder("application/rss+xml", wellFormedXML)
	return legacy.NewRouter(doc)
})

func wellFormedXML(body io.Reader, _ http.Header, _ *openapi3.SchemaRef, _ openapi3filter.EncodingFn) (any, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for {
		if _, err := decoder.Token(); errors.Is(err, io.EOF) {
			return string(data), nil
		} else if err != nil {
			return nil, fmt.Errorf("not well-formed XML: %w", err)
		}
	}
}

var specOptions = &openapi3filter.Options{
	IncludeResponseStatus: true,
	MultiError:            true,
	AuthenticationFunc:    openapi3filter.NoopAuthenticationFunc,
}

func Checked(t testing.TB, next http.Handler, outsideTheSpec ...string) http.Handler {
	t.Helper()
	router, err := specRouter()
	if err != nil {
		t.Fatalf("load %s: %v", specFile, err)
	}
	for _, exclusion := range outsideTheSpec {
		if strings.Count(strings.Trim(exclusion, "/"), "/") == 0 {
			t.Errorf("excluding %q would leave the whole API unchecked; name one path, or a subtree ending in a slash", exclusion)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, readErr := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		if readErr != nil {
			r.Body = io.NopCloser(io.MultiReader(r.Body, failingReader{readErr}))
		}
		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, r)
		if readErr == nil && !excluded(r.URL.Path, outsideTheSpec) {
			if err := mismatch(router, r, body, rec); err != nil {
				t.Errorf("%s %s does not match %s: %v", r.Method, r.URL.RequestURI(), specFile, err)
			}
		}
		maps.Copy(w.Header(), rec.Header())
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	})
}

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

func mismatch(router routers.Router, r *http.Request, body []byte, rec *httptest.ResponseRecorder) error {
	route, params, err := router.FindRoute(r)
	if err != nil {
		return undocumentedRoute(router, r, rec)
	}
	if reqErr := validateRequest(r, body, route, params); reqErr != nil && rec.Code < http.StatusBadRequest {
		return fmt.Errorf("operation %s answered %d to a request the spec rejects: %w", route.Operation.OperationID, rec.Code, reqErr)
	}
	return validateResponse(r, route, params, rec)
}

func undocumentedRoute(router routers.Router, r *http.Request, rec *httptest.ResponseRecorder) error {
	route, params, err := anyOperationOnPath(router, r)
	switch {
	case err != nil && rec.Code == http.StatusNotFound:
		return notFound(rec)
	case err != nil:
		return fmt.Errorf("the spec has no path %s, and the router answered %d", r.URL.Path, rec.Code)
	case rec.Code == http.StatusMethodNotAllowed:
		return validateResponse(r, route, params, rec)
	case r.Method == http.MethodHead && route.Method == http.MethodGet:
		return nil
	}
	return fmt.Errorf("the spec has no %s operation on %s, and the router answered %d", r.Method, route.Path, rec.Code)
}

func notFound(rec *httptest.ResponseRecorder) error {
	doc, err := specDoc()
	if err != nil {
		return err
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		return fmt.Errorf("a path outside the spec answered 404 as %q, not as an Error", got)
	}
	var body any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		return fmt.Errorf("a path outside the spec answered 404 with %q, not an Error: %w", rec.Body, err)
	}
	if err := doc.Components.Responses["NotFound"].Value.Content.Get("application/json").Schema.Value.VisitJSON(body); err != nil {
		return fmt.Errorf("a path outside the spec answered 404 with %q, not an Error: %w", rec.Body, err)
	}
	return nil
}

func excluded(path string, exclusions []string) bool {
	return slices.ContainsFunc(exclusions, func(exclusion string) bool {
		if strings.HasSuffix(exclusion, "/") {
			return strings.HasPrefix(path, exclusion)
		}
		return path == exclusion
	})
}

func validateResponse(r *http.Request, route *routers.Route, params map[string]string, rec *httptest.ResponseRecorder) error {
	if !declares(route.Operation, rec.Code) {
		return fmt.Errorf("operation %s does not declare status %d", route.Operation.OperationID, rec.Code)
	}
	if err := openapi3filter.ValidateResponse(r.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: r, PathParams: params, Route: route, Options: specOptions},
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Body:                   io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
		Options:                specOptions,
	}); err != nil {
		return fmt.Errorf("operation %s, response %d: %w", route.Operation.OperationID, rec.Code, err)
	}
	return nil
}

func declares(op *openapi3.Operation, status int) bool {
	if op.Responses.Value(strconv.Itoa(status)) != nil {
		return true
	}
	return status >= http.StatusInternalServerError && op.Responses.Default() != nil
}

func validateRequest(r *http.Request, body []byte, route *routers.Route, params map[string]string) error {
	req := r.Clone(r.Context())
	req.Body = io.NopCloser(bytes.NewReader(body))
	return openapi3filter.ValidateRequest(req.Context(), &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route, Options: specOptions})
}

func anyOperationOnPath(router routers.Router, req *http.Request) (*routers.Route, map[string]string, error) {
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete} {
		probe := req.Clone(req.Context())
		probe.Method = method
		if route, params, err := router.FindRoute(probe); err == nil {
			return route, params, nil
		}
	}
	return nil, nil, routers.ErrPathNotFound
}
