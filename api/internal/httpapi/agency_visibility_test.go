package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/open-feature/go-sdk/openfeature"

	"github.com/andrewcgraves/civic-scanner/api/internal/auth"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/httpapi/spectest"
	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const (
	signedOut = ""
	previewer = "Bearer good"
	visitor   = "Bearer other"
)

var (
	sandag        = store.Agency{ID: uuid.MustParse("98eaab1c-b3ef-463a-9768-7f56bbc9156f"), Slug: "sandag", Name: "San Diego Association of Governments", Website: "https://www.sandag.org"}
	sandagMeeting = uuid.MustParse("6fc8ce5b-c06f-4d8f-9ba2-1f15a2262245")
)

func onlyFor(userID string, hidden featureflags.Key) featureflags.Func {
	return func(ctx context.Context, flag featureflags.Key) bool {
		return flag != hidden || openfeature.TransactionContext(ctx).TargetingKey() == userID
	}
}

func hiddenAgencyServer(t *testing.T, flags featureflags.Func) http.Handler {
	t.Helper()
	s := meetingStore(store.MeetingDetail{Agency: sandag, Meeting: store.Meeting{ID: sandagMeeting, AgencyID: sandag.ID, Title: "Board of Directors", Status: store.MeetingScheduled}})
	s.agencies = []store.Agency{laMetro, sandag}
	s.live = map[string]store.Agency{laMetro.Slug: laMetro, sandag.Slug: sandag}
	s.feeds = map[string]store.AgencyFeed{sandag.Slug: {Agency: sandag}}
	a := goodAuth()
	a.tokens["other"] = auth.Identity{UserID: "user_02"}
	logger := slog.New(slog.DiscardHandler)
	return spectest.Checked(t, NewRouter(NewHandler(s, logger, "test", WithAuthenticator(a), WithFlags(flags), WithPublicWebURL(testWebURL)), logger))
}

func getAs(t *testing.T, h http.Handler, path, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAHiddenAgencyIsNotFoundExceptByThePeopleItsFlagIsOnFor(t *testing.T) {
	h := hiddenAgencyServer(t, onlyFor("user_01", featureflags.AgencySandag))
	for _, path := range []string{"/v1/agencies/sandag", "/v1/agencies/sandag/meetings", "/v1/meetings/" + sandagMeeting.String()} {
		for authorization, want := range map[string]int{signedOut: http.StatusNotFound, visitor: http.StatusNotFound, previewer: http.StatusOK} {
			if rec := getAs(t, h, path, authorization); rec.Code != want {
				t.Errorf("GET %s as %q = %d, want %d", path, authorization, rec.Code, want)
			}
		}
	}
}

func TestAHiddenAgencyLooksUnknown(t *testing.T) {
	h := hiddenAgencyServer(t, onlyFor("user_01", featureflags.AgencySandag))
	hidden, unknown := getAs(t, h, "/v1/agencies/sandag", signedOut), getAs(t, h, "/v1/agencies/no-such-agency", signedOut)
	if hidden.Code != unknown.Code || hidden.Body.String() != unknown.Body.String() {
		t.Errorf("hidden = %d %s, unknown = %d %s", hidden.Code, hidden.Body, unknown.Code, unknown.Body)
	}
}

func TestTheAgencyListLeavesHiddenAgenciesOut(t *testing.T) {
	h := hiddenAgencyServer(t, onlyFor("user_01", featureflags.AgencySandag))
	for authorization, want := range map[string][]string{signedOut: {"la-metro"}, visitor: {"la-metro"}, previewer: {"la-metro", "sandag"}} {
		var list v1.AgencyList
		if err := json.Unmarshal(getAs(t, h, "/v1/agencies", authorization).Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		var slugs []string
		for _, a := range list.Agencies {
			slugs = append(slugs, a.Slug)
		}
		if !slices.Equal(slugs, want) {
			t.Errorf("agencies as %q = %v, want %v", authorization, slugs, want)
		}
	}
}

func TestAHiddenAgencyHasNoFeedForAnyone(t *testing.T) {
	h := hiddenAgencyServer(t, onlyFor("user_01", featureflags.AgencySandag))
	for _, authorization := range []string{signedOut, previewer} {
		if rec := getAs(t, h, "/v1/agencies/sandag/feed.xml", authorization); rec.Code != http.StatusNotFound {
			t.Errorf("feed as %q = %d, want 404", authorization, rec.Code)
		}
	}
	if rec := getAs(t, hiddenAgencyServer(t, flagOn), "/v1/agencies/sandag/feed.xml", signedOut); rec.Code != http.StatusOK {
		t.Errorf("feed with the flag on = %d, want 200", rec.Code)
	}
}

func TestOnlySignedOutListsMayBeSharedByCaches(t *testing.T) {
	h := hiddenAgencyServer(t, onlyFor("user_01", featureflags.AgencySandag))
	for _, path := range []string{"/v1/agencies", "/v1/agencies/la-metro", "/v1/agencies/la-metro/meetings"} {
		for _, tc := range []struct{ authorization, want string }{
			{signedOut, "public, max-age=300"},
			{"Bearer bad", "public, max-age=300"},
			{previewer, "private, no-store"},
		} {
			if got := getAs(t, h, path, tc.authorization).Header().Get("Cache-Control"); got != tc.want {
				t.Errorf("GET %s as %q Cache-Control = %q, want %q", path, tc.authorization, got, tc.want)
			}
		}
	}
}

func TestAWebhookToAHiddenAgencyIsRefusedAsUnknown(t *testing.T) {
	for _, route := range []webhookRoute{
		{"create", http.MethodPost, "/v1/webhook-subscriptions", `{"agency":"sandag","url":"https://hooks.example.com/x"}`},
		{"preview", http.MethodPost, "/v1/webhook-templates/preview", `{"agency":"sandag","template":"{\"a\":\"{{agency.name}}\"}"}`},
	} {
		env := newWebhookEnv(t, store.PlanPaid, onlyFor("user_02", featureflags.AgencySandag))
		rec := env.do(t, route.method, route.path, previewer, route.body)
		if problem := decodeError(t, rec); rec.Code != http.StatusBadRequest || problem.Code != "unknown_agency" || problem.Message != unknownWebhookAgency.Body.Message {
			t.Errorf("%s = %d %+v, want 400 %+v", route.name, rec.Code, problem, unknownWebhookAgency)
		}
		if len(env.calls.created) != 0 {
			t.Errorf("%s stored a subscription to a hidden agency", route.name)
		}
	}
}
