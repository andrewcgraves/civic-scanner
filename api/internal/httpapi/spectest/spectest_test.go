package spectest

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type errorLog struct {
	testing.TB
	errors []string
}

func (l *errorLog) Helper() {}

func (l *errorLog) Errorf(format string, args ...any) {
	l.errors = append(l.errors, fmt.Sprintf(format, args...))
}

func answering(status int, contentType, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
}

func TestCheckedReportsResponsesTheSpecDoesNotAllow(t *testing.T) {
	for _, tt := range []struct {
		name, method, path, body string
		handler                  http.Handler
		want                     []string
	}{
		{"wrong enum value", http.MethodGet, "/v1/healthz", "", answering(http.StatusOK, "application/json", `{"status":"fine"}`), []string{"getHealth", "response 200", "status"}},
		{"undeclared field", http.MethodGet, "/v1/healthz", "", answering(http.StatusOK, "application/json", `{"status":"ok","version":"x","uptime":1}`), []string{"getHealth", "response 200", `property "uptime" is unsupported`}},
		{"undeclared field in a 404 outside the spec", http.MethodGet, "/v1/nope", "", answering(http.StatusNotFound, "application/json", `{"code":"not_found","message":"m","path":"/v1/nope"}`), []string{"GET /v1/nope", `property "path" is unsupported`}},
		{"missing required field", http.MethodGet, "/v1/agencies", "", answering(http.StatusOK, "application/json", `{}`), []string{"listAgencies", "agencies"}},
		{"undocumented status", http.MethodGet, "/v1/healthz", "", answering(http.StatusTeapot, "application/json", `{"status":"ok"}`), []string{"getHealth", "does not declare status 418"}},
		{"4xx only the default response covers", http.MethodGet, "/v1/agencies/la-metro", "", answering(http.StatusBadRequest, "application/json", `{"code":"invalid_parameter","message":"m"}`), []string{"getAgency", "does not declare status 400"}},
		{"5xx with no default response", http.MethodGet, "/v1/healthz", "", answering(http.StatusInternalServerError, "application/json", `{"code":"internal_error","message":"m"}`), []string{"getHealth", "does not declare status 500"}},
		{"wrong content type", http.MethodGet, "/v1/healthz", "", answering(http.StatusOK, "text/plain", `ok`), []string{"getHealth", "text/plain"}},
		{"405 without the error body", http.MethodPost, "/v1/healthz", "", answering(http.StatusMethodNotAllowed, "text/plain", "no"), []string{"POST /v1/healthz", "response 405"}},
		{"malformed feed", http.MethodGet, "/v1/agencies/la-metro/feed.xml", "", answering(http.StatusOK, "application/rss+xml; charset=utf-8", `<rss><channel>`), []string{"getAgencyFeed", "not well-formed XML"}},
		{"success for a request the spec rejects", http.MethodPost, "/v1/agency-submissions", `{"website":"https://example.com"}`, answering(http.StatusCreated, "application/json", `{}`), []string{"createAgencySubmission answered 201 to a request the spec rejects", "name"}},
		{"path outside the spec", http.MethodPost, "/v1/test-open/1", "", answering(http.StatusTeapot, "text/plain", "anything"), []string{"the spec has no path /v1/test-open/1"}},
		{"method outside the spec answered", http.MethodPut, "/v1/healthz", "", answering(http.StatusOK, "application/json", `{"status":"ok","version":"x"}`), []string{"no PUT operation on /healthz", "answered 200"}},
		{"HEAD on a path with no GET", http.MethodHead, "/v1/agency-submissions", "", answering(http.StatusOK, "", ""), []string{"no HEAD operation on /agency-submissions"}},
		{"404 outside the spec without the error body", http.MethodGet, "/v1/nope", "", answering(http.StatusNotFound, "text/plain", "404 page not found"), []string{"GET /v1/nope", "answered 404 as \"text/plain\""}},
		{"404 outside the spec with another body", http.MethodGet, "/v1/nope", "", answering(http.StatusNotFound, "application/json", `{"error":"nope"}`), []string{"GET /v1/nope", "not an Error"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			log := &errorLog{TB: t}
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			Checked(log, tt.handler).ServeHTTP(httptest.NewRecorder(), req)
			if len(log.errors) != 1 {
				t.Fatalf("errors = %q, want one", log.errors)
			}
			for _, want := range tt.want {
				if !strings.Contains(log.errors[0], want) {
					t.Errorf("error %q does not mention %q", log.errors[0], want)
				}
			}
		})
	}
}

func TestCheckedPassesWhatTheSpecAllows(t *testing.T) {
	for _, tt := range []struct {
		name, method, path, body string
		handler                  http.Handler
		outside                  []string
	}{
		{"documented response", http.MethodGet, "/v1/healthz", "", answering(http.StatusOK, "application/json", `{"status":"ok","version":"x"}`), nil},
		{"5xx through the default response", http.MethodGet, "/v1/agencies", "", answering(http.StatusInternalServerError, "application/json", `{"code":"internal_error","message":"m"}`), nil},
		{"declared 5xx", http.MethodGet, "/v1/me", "", answering(http.StatusServiceUnavailable, "application/json", `{"code":"auth_unavailable","message":"m"}`), nil},
		{"HEAD on a documented GET", http.MethodHead, "/v1/me", "", answering(http.StatusOK, "application/json", ""), nil},
		{"405 on a documented path", http.MethodPut, "/v1/healthz", "", answering(http.StatusMethodNotAllowed, "application/json", `{"code":"method_not_allowed","message":"m"}`), nil},
		{"rejecting a request the spec rejects", http.MethodPost, "/v1/agency-submissions", `{"website":"https://example.com"}`, answering(http.StatusBadRequest, "application/json", `{"code":"validation_failed","message":"m","fields":[]}`), nil},
		{"a null body to an optional request body", http.MethodPost, "/v1/webhook-subscriptions/" + uuid.NewString() + "/test", "null", answering(http.StatusAccepted, "application/json", `{"id":"`+uuid.NewString()+`","type":"agenda_published"}`), nil},
		{"404 outside the spec with the error body", http.MethodGet, "/v1//me", "", answering(http.StatusNotFound, "application/json", `{"code":"not_found","message":"not found"}`), nil},
		{"a path declared outside the spec", http.MethodPost, "/v1/test-open/1", "", answering(http.StatusTeapot, "text/plain", "anything"), []string{"/v1/test-admin/", "/v1/test-open/"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			log := &errorLog{TB: t}
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			Checked(log, tt.handler, tt.outside...).ServeHTTP(rec, req)
			if len(log.errors) != 0 {
				t.Errorf("errors = %q, want none", log.errors)
			}
			want := httptest.NewRecorder()
			tt.handler.ServeHTTP(want, req)
			if rec.Code != want.Code || rec.Body.String() != want.Body.String() || rec.Header().Get("Content-Type") != want.Header().Get("Content-Type") {
				t.Errorf("passed on %d %q, the handler answered %d %q", rec.Code, rec.Body, want.Code, want.Body)
			}
		})
	}
}

func TestCheckedHandsTheBodyOnUnread(t *testing.T) {
	const sent = `{"name":"Big Bear Transit","website":"https://bigbeartransit.org"}`
	var got string
	echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		got = string(data)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"code":"rate_limited","message":"m"}`)
	})
	Checked(t, echo).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/agency-submissions", strings.NewReader(sent)))
	if got != sent {
		t.Errorf("handler read %q, want %q", got, sent)
	}
}

func TestAnExclusionCoversOnlyItsOwnPath(t *testing.T) {
	log := &errorLog{TB: t}
	handler := answering(http.StatusTeapot, "text/plain", "anything")
	path := "/v1/meetings/" + uuid.NewString()
	Checked(log, handler, "/v1/me").ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	if len(log.errors) != 1 || !strings.Contains(log.errors[0], path) {
		t.Errorf("errors = %q, want one about %s", log.errors, path)
	}
}

func TestAnExclusionOfTheWholeAPIIsRefused(t *testing.T) {
	for _, exclusion := range []string{"/", "/v1", "/v1/"} {
		log := &errorLog{TB: t}
		Checked(log, answering(http.StatusOK, "text/plain", "ok"), exclusion)
		if len(log.errors) != 1 || !strings.Contains(log.errors[0], exclusion) {
			t.Errorf("excluding %q: errors = %q, want it refused", exclusion, log.errors)
		}
	}
}
