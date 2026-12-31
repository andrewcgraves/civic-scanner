package legistar_test

import (
	"errors"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch/fetchtest"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/legistar"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
)

var (
	octoberMeeting  = time.Date(2026, 10, 22, 17, 0, 0, 0, time.UTC)
	novemberMeeting = time.Date(2026, 11, 9, 17, 30, 0, 0, time.UTC)
)

func voting(name, seat string, role sources.BoardRole) sources.BoardMember {
	return sources.BoardMember{Name: name, Seat: seat, Role: role, Voting: true}
}

var laMetroOctober = []sources.BoardMember{
	voting("Karen Bass", "Chair", "chair"),
	voting("Kathryn Barger", "Vice Chair", "vice_chair"),
	voting("Tim Sandoval", "2nd Vice Chair", "vice_chair"),
	voting("James Butts", "Board Member", "member"),
	voting("Jacquelyn Dupont-Walker", "Board Member", "member"),
	voting("Janice Hahn", "Board Member", "member"),
	voting("Lindsey Horvath", "Board Member", "member"),
	voting("Holly J. Mitchell", "Board Member", "member"),
	voting("Imelda Padilla", "Board Member", "member"),
	voting("Rex Richardson", "Board Member", "member"),
	voting("Hilda L. Solis", "Board Member", "member"),
	voting("Katy Yaroslavsky", "Board Member", "member"),
	voting("Patsy Ayala", "Board Member", "member"),
	{Name: "Gloria Roberts", Seat: "non-voting member", Role: "member", Voting: false},
}

var octaNovember = []sources.BoardMember{
	voting("Jamey M. Federico", "Chair", "chair"),
	voting("Fred Jung", "Vice Chair", "vice_chair"),
	voting("Valerie Amezcua", "", "member"),
	voting("Doug Chaffee", "", "member"),
	voting("Katrina Foley", "", "member"),
	voting("William Go", "", "member"),
	voting("Patrick Harper", "", "member"),
	voting("Michael Hennessey", "", "member"),
	voting("Lauren Kleiman", "", "member"),
	voting("Stephanie Klopfenstein", "", "member"),
	voting("Carlos A. Leon", "", "member"),
	voting("Janet Nguyen", "", "member"),
	voting("Tam T. Nguyen", "", "member"),
	voting("Vicente Sarmiento", "", "member"),
	voting("Kathy Tavoularis", "", "member"),
	voting("Mark Tettemer", "", "member"),
	voting("Donald P. Wagner", "", "member"),
	{Name: "Lan Zhou", Seat: "Ex-Officio", Role: "ex_officio", Voting: false},
}

func adapterWith(t *testing.T, cfg legistar.Config, fetcher fetch.Fetcher) *legistar.Adapter {
	t.Helper()
	a, err := legistar.New(cfg, sources.Deps{Fetcher: fetcher, Clock: sourcestest.NewClock(recordedAt)})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func rosterFrom(t *testing.T, a *legistar.Adapter, sourceID string, startsAt time.Time) sources.Roster {
	t.Helper()
	got, err := a.Roster(t.Context(), sourceID, startsAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := got.Validate(); err != nil {
		t.Fatal(err)
	}
	return got
}

func assertMembers(t *testing.T, got, want []sources.BoardMember) {
	t.Helper()
	byName := func(a, b sources.BoardMember) int { return strings.Compare(a.Name, b.Name) }
	got, want = slices.SortedFunc(slices.Values(got), byName), slices.SortedFunc(slices.Values(want), byName)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("members:\n got %+v\nwant %+v", got, want)
	}
}

func names(members []sources.BoardMember) []string {
	out := make([]string, len(members))
	for i, m := range members {
		out[i] = m.Name
	}
	return out
}

func TestLAMetroRosterFromRecordedResponse(t *testing.T) {
	for _, name := range []string{"metro_office_records_2026-10-22.xml", "metro_office_records_2026-10-22.json"} {
		t.Run(name, func(t *testing.T) {
			got := rosterFrom(t, adapterWith(t, legistar.LAMetro, serving(fixture(t, name))), "3549", octoberMeeting)
			if got.Source != "legistar_officerecords" {
				t.Errorf("Source = %q, want legistar_officerecords", got.Source)
			}
			assertMembers(t, got.Members, laMetroOctober)
		})
	}
}

func TestOCTARosterFromRecordedAgenda(t *testing.T) {
	for _, name := range []string{"octa_agenda_items_2905.xml", "octa_agenda_items_2905.json"} {
		t.Run(name, func(t *testing.T) {
			got := rosterFrom(t, adapterWith(t, legistar.OCTA, serving(fixture(t, name))), "2905", novemberMeeting)
			if got.Source != "agenda" {
				t.Errorf("Source = %q, want agenda", got.Source)
			}
			assertMembers(t, got.Members, octaNovember)
		})
	}
}

func TestOCTARosterOfAHeldMeetingWithoutAChair(t *testing.T) {
	got := rosterFrom(t, adapterWith(t, legistar.OCTA, serving(fixture(t, "octa_agenda_items_2908_held.xml"))), "2908", time.Date(2026, 12, 14, 17, 30, 0, 0, time.UTC))
	if len(got.Members) != 15 {
		t.Errorf("members = %d, want 15: %v", len(got.Members), names(got.Members))
	}
	if !slices.Contains(got.Members, voting("Fred Jung", "Vice Chair", "vice_chair")) {
		t.Errorf("Fred Jung is not the vice chair: %+v", got.Members)
	}
	if slices.ContainsFunc(got.Members, func(m sources.BoardMember) bool { return m.Role == sources.RoleChair }) {
		t.Errorf("a chair was made up: %+v", got.Members)
	}
}

func TestRostersArriveWhenLegistarBlocksDirectRequests(t *testing.T) {
	t.Run("la metro", func(t *testing.T) {
		a := blockedAdapter(t, legistar.LAMetro, blockedAt, fixture(t, "metro_office_records_2026-10-22.xml"))
		assertMembers(t, rosterFrom(t, a, "3549", octoberMeeting).Members, laMetroOctober)
	})
	t.Run("octa", func(t *testing.T) {
		a := blockedAdapter(t, legistar.OCTA, blockedAt, fixture(t, "octa_agenda_items_2905.xml"))
		assertMembers(t, rosterFrom(t, a, "2905", novemberMeeting).Members, octaNovember)
	})
}

func TestRosterRequests(t *testing.T) {
	tests := []struct {
		name     string
		cfg      legistar.Config
		body     []byte
		sourceID string
		startsAt time.Time
		path     string
		query    url.Values
	}{
		{
			"la metro, morning", legistar.LAMetro, fixture(t, "metro_office_records_2026-10-22.xml"), "3549", octoberMeeting,
			"/v1/metro/officerecords",
			url.Values{"$filter": {"OfficeRecordBodyId eq 138 and OfficeRecordStartDate le datetime'2026-10-22' and OfficeRecordEndDate ge datetime'2026-10-22'"}},
		},
		{
			"la metro, evening that is the next day in utc", legistar.LAMetro, fixture(t, "metro_office_records_2026-10-22.xml"), "3549", time.Date(2026, 10, 23, 1, 30, 0, 0, time.UTC),
			"/v1/metro/officerecords",
			url.Values{"$filter": {"OfficeRecordBodyId eq 138 and OfficeRecordStartDate le datetime'2026-10-22' and OfficeRecordEndDate ge datetime'2026-10-22'"}},
		},
		{
			"octa", legistar.OCTA, fixture(t, "octa_agenda_items_2905.xml"), "2905", novemberMeeting,
			"/v1/octa/events/2905/eventitems",
			url.Values{"$filter": {"EventItemAgendaSequence ge 1 and EventItemAgendaSequence le 10"}, "$orderby": {"EventItemAgendaSequence"}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fake := serving(tc.body)
			rosterFrom(t, adapterWith(t, tc.cfg, fake), tc.sourceID, tc.startsAt)
			calls := fake.Calls()
			if len(calls) != 1 || !calls[0].RawHTML {
				t.Fatalf("calls = %+v, want one raw request", calls)
			}
			u, err := url.Parse(calls[0].URL)
			if err != nil {
				t.Fatal(err)
			}
			if u.Host != "webapi.legistar.com" || u.Path != tc.path || !reflect.DeepEqual(u.Query(), tc.query) {
				t.Errorf("request = %s %v, want %s %v", u.Path, u.Query(), tc.path, tc.query)
			}
		})
	}
}

func bothOfficeRecordFixtures(t *testing.T) []byte {
	t.Helper()
	summer := string(fixture(t, "metro_office_records_2026-10-22.xml"))
	december := string(fixture(t, "metro_office_records_joined_december.xml"))
	joined := december[strings.Index(december, "<GranicusOfficeRecord>"):]
	return []byte(strings.TrimSuffix(strings.TrimSpace(summer), "</ArrayOfGranicusOfficeRecord>") + joined)
}

func TestLAMetroRosterFollowsTermsEvenIfTheQueryReturnsOtherDates(t *testing.T) {
	tests := []struct {
		name    string
		starts  time.Time
		on, off []string
	}{
		{"last day of Solis", time.Date(2026, 12, 7, 2, 0, 0, 0, time.UTC), []string{"Hilda L. Solis", "Karen Bass"}, []string{"Maria Elena Durazo", "Nithya Raman"}},
		{"first day of Durazo", time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC), []string{"Maria Elena Durazo", "Karen Bass"}, []string{"Hilda L. Solis", "Nithya Raman"}},
		{"after both changes", time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC), []string{"Maria Elena Durazo", "Nithya Raman"}, []string{"Hilda L. Solis", "Karen Bass"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := names(rosterFrom(t, adapterWith(t, legistar.LAMetro, serving(bothOfficeRecordFixtures(t))), "3555", tc.starts).Members)
			if len(got) != 14 {
				t.Errorf("members = %d, want 14: %v", len(got), got)
			}
			for _, name := range tc.on {
				if !slices.Contains(got, name) {
					t.Errorf("%s is missing from %v", name, got)
				}
			}
			for _, name := range tc.off {
				if slices.Contains(got, name) {
					t.Errorf("%s is in %v", name, got)
				}
			}
		})
	}
}

func officeRecord(person int, name, title, start string) event {
	return event{
		"OfficeRecordPersonId":   person,
		"OfficeRecordBodyId":     138,
		"OfficeRecordFullName":   name,
		"OfficeRecordTitle":      title,
		"OfficeRecordMemberType": "Member",
		"OfficeRecordStartDate":  start + "T00:00:00",
		"OfficeRecordEndDate":    "2027-06-30T00:00:00",
	}
}

func TestLAMetroOfficeRecordRules(t *testing.T) {
	ada := officeRecord(1, " Ada Lovelace ", " Board Member ", "2026-07-01")
	adaMember := voting("Ada Lovelace", "Board Member", "member")
	tests := []struct {
		name    string
		records []event
		want    []sources.BoardMember
	}{
		{"names and seats are trimmed", []event{ada}, []sources.BoardMember{adaMember}},
		{"a record of another body", []event{ada, officeRecord(2, "Grace Hopper", "Board Member", "2026-07-01").with("OfficeRecordBodyId", 139)}, []sources.BoardMember{adaMember}},
		{"the ceo in any case", []event{ada, officeRecord(2, "Grace Hopper", "Interim CHIEF EXECUTIVE OFFICER", "2026-07-01")}, []sources.BoardMember{adaMember}},
		{"non-voting in any case", []event{officeRecord(1, "Ada Lovelace", "Non-Voting Member", "2026-07-01")}, []sources.BoardMember{{Name: "Ada Lovelace", Seat: "Non-Voting Member", Role: "member"}}},
		{
			"two records of one person, latest last",
			[]event{ada, officeRecord(1, "Ada Lovelace", "Chair", "2026-09-01").with("OfficeRecordMemberType", "Chair")},
			[]sources.BoardMember{voting("Ada Lovelace", "Chair", "chair")},
		},
		{
			"two records of one person, latest first",
			[]event{officeRecord(1, "Ada Lovelace", "Chair", "2026-09-01").with("OfficeRecordMemberType", "Chair"), ada},
			[]sources.BoardMember{voting("Ada Lovelace", "Chair", "chair")},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := rosterFrom(t, adapterWith(t, legistar.LAMetro, serving(encode(t, tc.records...))), "3549", octoberMeeting)
			assertMembers(t, got.Members, tc.want)
		})
	}
}

func agendaItem(id int, sequence any, title string) event {
	return event{"EventItemId": id, "EventItemAgendaSequence": sequence, "EventItemTitle": title}
}

func TestOCTAAgendaRules(t *testing.T) {
	tests := []struct {
		name  string
		items []event
		want  []sources.BoardMember
	}{
		{
			"items without a sequence, out of order, heading in another case",
			[]event{agendaItem(1, nil, "Board Members"), agendaItem(2, nil, "Rollcall"), agendaItem(3, 2, "Ada Lovelace"), agendaItem(4, 1, " BOARD MEMBERS ")},
			[]sources.BoardMember{voting("Ada Lovelace", "", "member")},
		},
		{
			"suffixes that are not a seat stay in the name",
			[]event{agendaItem(1, 1, "Board Members"), agendaItem(2, 2, "Ada Lovelace, Jr.\r\n\r\n Grace Hopper, Jr., VICE CHAIR \r\nAlan Turing, ex-officio")},
			[]sources.BoardMember{
				voting("Ada Lovelace, Jr.", "", "member"),
				voting("Grace Hopper, Jr.", "VICE CHAIR", "vice_chair"),
				{Name: "Alan Turing", Seat: "ex-officio", Role: "ex_officio"},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := rosterFrom(t, adapterWith(t, legistar.OCTA, serving(encode(t, tc.items...))), "2905", novemberMeeting)
			assertMembers(t, got.Members, tc.want)
		})
	}
}

func TestOCTAXMLItemsWithANilSequenceAreIgnored(t *testing.T) {
	recorded := string(fixture(t, "octa_agenda_items_2905.xml"))
	rollcall := `<GranicusEventItem><EventItemAgendaSequence i:nil="true" /><EventItemId>9</EventItemId><EventItemTitle>Board Members</EventItemTitle></GranicusEventItem>`
	page := strings.Replace(recorded, "<GranicusEventItem>", rollcall+"<GranicusEventItem>", 1)
	got := rosterFrom(t, adapterWith(t, legistar.OCTA, serving([]byte(page))), "2905", novemberMeeting)
	assertMembers(t, got.Members, octaNovember)
}

func TestAMeetingWithoutAPublishedRoster(t *testing.T) {
	noOrigin := legistar.LAMetro
	noOrigin.Roster = nil
	tests := []struct {
		name string
		cfg  legistar.Config
		body []byte
	}{
		{"no roster configured", noOrigin, fixture(t, "metro_office_records_2026-10-22.xml")},
		{"la metro, no records", legistar.LAMetro, []byte("[]")},
		{"la metro, no records in xml", legistar.LAMetro, []byte(`<ArrayOfGranicusOfficeRecord xmlns="http://schemas.datacontract.org/2004/07/LegistarWebAPI.Models.v1" />`)},
		{"la metro, only later terms", legistar.LAMetro, fixture(t, "metro_office_records_joined_december.xml")},
		{"octa, special meeting without a roster item", legistar.OCTA, fixture(t, "octa_agenda_items_2444_no_roster.xml")},
		{"octa, no agenda items", legistar.OCTA, []byte("[]")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := adapterWith(t, tc.cfg, serving(tc.body)).Roster(t.Context(), "2444", octoberMeeting)
			if !errors.Is(err, sources.ErrNoRoster) || sources.Retryable(err) || len(got.Members) != 0 {
				t.Errorf("Roster = %+v, %v; want a permanent ErrNoRoster", got, err)
			}
		})
	}
}

func TestOneMalformedRecordFailsTheWholeRoster(t *testing.T) {
	ada := officeRecord(1, "Ada Lovelace", "Board Member", "2026-07-01")
	heading, list := agendaItem(1, 1, "Board Members"), agendaItem(2, 2, "Ada Lovelace")
	metroXML, octaXML := string(fixture(t, "metro_office_records_2026-10-22.xml")), string(fixture(t, "octa_agenda_items_2905.xml"))
	tests := []struct {
		name string
		cfg  legistar.Config
		body []byte
	}{
		{"metro, wrong type", legistar.LAMetro, encode(t, ada, ada.with("OfficeRecordPersonId", "two"))},
		{"metro, no person id", legistar.LAMetro, encode(t, ada, ada.with("OfficeRecordPersonId", nil))},
		{"metro, unreadable start", legistar.LAMetro, encode(t, ada, ada.with("OfficeRecordStartDate", "07/01/2026"))},
		{"metro, no end", legistar.LAMetro, encode(t, ada, ada.with("OfficeRecordEndDate", nil))},
		{"metro, wrong type in xml", legistar.LAMetro, []byte(strings.Replace(metroXML, "<OfficeRecordPersonId>3355<", "<OfficeRecordPersonId>x<", 1))},
		{"metro, truncated xml", legistar.LAMetro, []byte(metroXML[:len(metroXML)/2])},
		{"metro, a list of something else", legistar.LAMetro, fixture(t, "metro_board_events.xml")},
		{"metro, an error page", legistar.LAMetro, []byte("<html><body>Service Unavailable</body></html>")},
		{"metro, an error object", legistar.LAMetro, []byte(`{"Message":"An error has occurred."}`)},
		{"octa, wrong type", legistar.OCTA, encode(t, heading, list, agendaItem(3, "three", "Accessibility"))},
		{"octa, no item id", legistar.OCTA, encode(t, heading, list.with("EventItemId", nil))},
		{"octa, wrong type in xml", legistar.OCTA, []byte(strings.Replace(octaXML, "<EventItemAgendaSequence>2<", "<EventItemAgendaSequence>x<", 1))},
		{"octa, nothing after the heading", legistar.OCTA, encode(t, heading)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := adapterWith(t, tc.cfg, serving(tc.body)).Roster(t.Context(), "2905", octoberMeeting)
			if !errors.Is(err, legistar.ErrMalformed) || sources.Retryable(err) || len(got.Members) != 0 {
				t.Errorf("Roster = %+v, %v; want a permanent ErrMalformed", got, err)
			}
		})
	}
}

func TestARosterThatIsNotAListOfNamesFailsValidation(t *testing.T) {
	paragraph := strings.Repeat("Any person who requires a modification should contact the Clerk of the Board. ", 3)
	for name, title := range map[string]string{"a paragraph": paragraph, "nothing": " \n "} {
		t.Run(name, func(t *testing.T) {
			body := encode(t, agendaItem(1, 1, "Board Members"), agendaItem(2, 2, title))
			got, err := adapterWith(t, legistar.OCTA, serving(body)).Roster(t.Context(), "2905", novemberMeeting)
			if err != nil {
				t.Fatal(err)
			}
			if err := got.Validate(); !errors.Is(err, sources.ErrInvalidRoster) {
				t.Errorf("Validate = %v, want ErrInvalidRoster", err)
			}
		})
	}
}

func TestRosterFetchErrorsKeepTheirRetryability(t *testing.T) {
	for _, cfg := range []legistar.Config{legistar.LAMetro, legistar.OCTA} {
		for _, retryable := range []bool{true, false} {
			want := &fetch.Error{StatusCode: 503, Retryable: retryable, Err: errors.New("status 503")}
			_, err := adapterWith(t, cfg, fetchtest.Failing(want)).Roster(t.Context(), "1", octoberMeeting)
			if !errors.Is(err, want) || sources.Retryable(err) != retryable {
				t.Errorf("%s: err = %v, retryable %v; want %v, retryable %v", cfg.Client, err, sources.Retryable(err), want, retryable)
			}
		}
	}
}

func FuzzRoster(f *testing.F) {
	for _, name := range []string{"metro_office_records_2026-10-22.json", "metro_office_records_joined_december.xml", "octa_agenda_items_2905.json", "octa_agenda_items_2908_held.xml", "octa_agenda_items_2444_no_roster.xml"} {
		f.Add(seed(f, name))
	}
	f.Add([]byte(`[{"EventItemId":1,"EventItemAgendaSequence":1,"EventItemTitle":"Board Members"}]`))
	f.Fuzz(func(t *testing.T, body []byte) {
		for _, cfg := range []legistar.Config{legistar.LAMetro, legistar.OCTA} {
			_, err := adapterWith(t, cfg, serving(body)).Roster(t.Context(), "1", octoberMeeting)
			if err != nil && !errors.Is(err, legistar.ErrMalformed) && !errors.Is(err, sources.ErrNoRoster) {
				t.Fatalf("err = %v", err)
			}
		}
	})
}
