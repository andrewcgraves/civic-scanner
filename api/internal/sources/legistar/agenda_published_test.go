package legistar_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
)

func TestAgendaPublishedAt(t *testing.T) {
	const agendaFile = "https://octa.legistar1.com/octa/meetings/2026/11/2906_A_Board_26-11-09_Agenda.pdf"
	withAgenda := boardEvent(1, "2026-11-09", "9:30 AM").with("EventAgendaFile", agendaFile)
	tests := []struct {
		name  string
		e     event
		want  time.Time
		warns bool
	}{
		{"fractional seconds", withAgenda.with("EventAgendaLastPublishedUTC", "2026-11-06T23:19:50.827"), time.Date(2026, 11, 6, 23, 19, 50, 827_000_000, time.UTC), false},
		{"whole seconds", withAgenda.with("EventAgendaLastPublishedUTC", "2026-11-06T23:19:50"), time.Date(2026, 11, 6, 23, 19, 50, 0, time.UTC), false},
		{"finer than a microsecond", withAgenda.with("EventAgendaLastPublishedUTC", "2026-11-06T23:19:50.8271239"), time.Date(2026, 11, 6, 23, 19, 50, 827_123_000, time.UTC), false},
		{"null", withAgenda.with("EventAgendaLastPublishedUTC", nil), time.Time{}, false},
		{"absent", withAgenda, time.Time{}, false},
		{"blank", withAgenda.with("EventAgendaLastPublishedUTC", " "), time.Time{}, false},
		{"unreadable", withAgenda.with("EventAgendaLastPublishedUTC", "11/06/2026 23:19"), time.Time{}, true},
		{"no agenda url", withAgenda.with("EventAgendaFile", nil).with("EventAgendaLastPublishedUTC", "2026-11-06T23:19:50.827"), time.Time{}, false},
		{"unreadable without an agenda url", withAgenda.with("EventAgendaFile", nil).with("EventAgendaLastPublishedUTC", "soon"), time.Time{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			got := octaMeetings(t, octa(t, serving(encode(t, tc.e)), recordedAt, &logs), checkWindow(recordedAt))
			if len(got) != 1 || got[0].AgendaPublishedAt != tc.want {
				t.Errorf("meetings = %+v, want one with its agenda published at %s", got, tc.want)
			}
			if warned := strings.Contains(logs.String(), "level=WARN"); warned != tc.warns {
				t.Errorf("warned = %v, want %v:\n%s", warned, tc.warns, logs.String())
			}
		})
	}
}

func TestAnUnreadableAgendaPublishedTimeInXMLKeepsTheMeeting(t *testing.T) {
	recorded := string(fixture(t, "octa_board_events.xml"))
	page := strings.Replace(recorded, "2026-12-10T20:12:28.477</EventAgendaLastPublishedUTC>", "yesterday</EventAgendaLastPublishedUTC>", 1)
	if page == recorded {
		t.Fatal("the recorded response has no published time to replace")
	}
	var logs bytes.Buffer
	got := octaMeetings(t, octa(t, serving([]byte(page)), blockedAt, &logs), sources.Window{})
	if len(got) != 1 || got[0].SourceID != "2908" || got[0].AgendaURL == "" || !got[0].AgendaPublishedAt.IsZero() {
		t.Errorf("meetings = %+v, want 2908 with its agenda and no published time", got)
	}
	if !strings.Contains(logs.String(), "unreadable agenda published time") || !strings.Contains(logs.String(), "event_id=2908") {
		t.Errorf("no warning for the unreadable published time:\n%s", logs.String())
	}
}
