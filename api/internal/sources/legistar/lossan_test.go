package legistar_test

import (
	"bytes"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/legistar"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
)

func lossanPage(id int) string {
	return "https://lossan.legistar.com/MeetingDetail.aspx?LEGID=" + strconv.Itoa(id) + "&GID=651&G=C28C66D8-7046-4AAD-A034-9014F64E5274"
}

func TestLOSSANBoardMeetingsArriveWhenLegistarBlocksDirectRequests(t *testing.T) {
	got := meetingsWhileLegistarBlocksUs(t, legistar.LOSSAN, recordedAt, fixture(t, "lossan_board_events.xml"))
	assertMeetings(t, got, []sources.Meeting{
		{
			SourceID:          "1668",
			Title:             "Board",
			StartsAt:          time.Date(2026, 10, 19, 19, 30, 0, 0, time.UTC),
			Status:            sources.StatusHeld,
			PageURL:           lossanPage(1668),
			AgendaURL:         "https://lossan.legistar1.com/lossan/meetings/2026/10/1668_A_Board_26-10-19_Agenda.pdf",
			AgendaPublishedAt: time.Date(2026, 10, 15, 18, 10, 29, 670_000_000, time.UTC),
			RecordingURL:      "https://lossan.granicus.com/MediaPlayer.php?view_id=2&clip_id=280",
		},
		{
			SourceID:          "1669",
			Title:             "Board",
			StartsAt:          time.Date(2026, 11, 16, 19, 0, 0, 0, time.UTC),
			Status:            sources.StatusHeld,
			PageURL:           lossanPage(1669),
			AgendaURL:         "https://lossan.legistar1.com/lossan/meetings/2026/11/1669_A_Board_26-11-16_Agenda.pdf",
			AgendaPublishedAt: time.Date(2026, 11, 13, 23, 27, 37, 923_000_000, time.UTC),
			RecordingURL:      "https://lossan.granicus.com/MediaPlayer.php?view_id=2&clip_id=284",
		},
	})
}

func TestLOSSANBoardMeetingCancelledOnlyInItsCommentIsCancelled(t *testing.T) {
	dayAfter := time.Date(2023, 3, 21, 13, 0, 0, 0, time.UTC)
	got := meetingsWhileLegistarBlocksUs(t, legistar.LOSSAN, dayAfter, fixture(t, "lossan_board_cancelled.xml"))
	assertMeetings(t, got, []sources.Meeting{{
		SourceID:          "1574",
		Title:             "Board",
		StartsAt:          time.Date(2023, 3, 20, 20, 30, 0, 0, time.UTC),
		Status:            sources.StatusCancelled,
		PageURL:           lossanPage(1574),
		AgendaURL:         "https://lossan.legistar1.com/lossan/meetings/2023/3/1574_A_Board_23-03-20_Agenda.pdf",
		AgendaPublishedAt: time.Date(2023, 3, 20, 19, 28, 31, 490_000_000, time.UTC),
	}})
}

func TestLOSSANCommitteesInTheRecordedResponseAreDropped(t *testing.T) {
	var logs bytes.Buffer
	a, err := legistar.New(legistar.LOSSAN, sources.Deps{
		Fetcher: serving(fixture(t, "lossan_committees.xml")),
		Clock:   sourcestest.NewClock(recordedAt),
		Logger:  slog.New(slog.NewTextHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.Meetings(t.Context(), checkWindow(recordedAt))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("meetings = %+v, want none: the response holds only committees", got)
	}
	if strings.Contains(logs.String(), "level=WARN") {
		t.Errorf("committee events were logged as unreadable:\n%s", logs.String())
	}
}

func TestLOSSANQueryAsksOnlyForTheBoardBody(t *testing.T) {
	fake := serving([]byte("[]"))
	meetingsWith(t, legistar.LOSSAN, fake)
	want := "https://webapi.legistar.com/v1/lossan/events?%24filter=EventDate+ge+datetime%272026-10-18%27+and+EventDate+le+datetime%272027-02-15%27+and+%28EventBodyId+eq+138%29&%24orderby=EventDate%2CEventId&%24skip=0&%24top=1000"
	if calls := fake.Calls(); len(calls) != 1 || calls[0].URL != want {
		t.Errorf("requests = %+v, want one GET %s", calls, want)
	}
}
