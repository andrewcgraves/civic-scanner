package legistar

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
)

type rosterOrigin interface {
	valid() bool
	read(ctx context.Context, a *Adapter, eventID string, startsAt time.Time) (sources.Roster, error)
}

type OfficeRecords struct {
	BodyID int
}

type AgendaItems struct{}

func (a *Adapter) Roster(ctx context.Context, sourceID string, startsAt time.Time) (sources.Roster, error) {
	if a.cfg.Roster == nil {
		return sources.Roster{}, fmt.Errorf("%w: %s has no roster configured", sources.ErrNoRoster, a.cfg.Client)
	}
	return a.cfg.Roster.read(ctx, a, sourceID, startsAt)
}

type officeRecord struct {
	PersonID   int    `json:"OfficeRecordPersonId" xml:"OfficeRecordPersonId"`
	BodyID     int    `json:"OfficeRecordBodyId" xml:"OfficeRecordBodyId"`
	FullName   string `json:"OfficeRecordFullName" xml:"OfficeRecordFullName"`
	Title      string `json:"OfficeRecordTitle" xml:"OfficeRecordTitle"`
	MemberType string `json:"OfficeRecordMemberType" xml:"OfficeRecordMemberType"`
	StartDate  string `json:"OfficeRecordStartDate" xml:"OfficeRecordStartDate"`
	EndDate    string `json:"OfficeRecordEndDate" xml:"OfficeRecordEndDate"`
}

type term struct {
	officeRecord
	start time.Time
	end   time.Time
}

func (o OfficeRecords) valid() bool { return o.BodyID > 0 }

func (o OfficeRecords) read(ctx context.Context, a *Adapter, _ string, startsAt time.Time) (sources.Roster, error) {
	local := startsAt.In(a.loc)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	date := day.Format(time.DateOnly)
	records, err := readAll[officeRecord](ctx, a, "officerecords", "GranicusOfficeRecord", url.Values{
		"$filter": {fmt.Sprintf("OfficeRecordBodyId eq %d and OfficeRecordStartDate le datetime'%s' and OfficeRecordEndDate ge datetime'%s'", o.BodyID, date, date)},
	})
	if err != nil {
		return sources.Roster{}, err
	}
	var current []term
	for _, r := range records {
		t, err := r.term()
		if err != nil {
			return sources.Roster{}, fmt.Errorf("%w: %s office record of person %d: %w", ErrMalformed, a.cfg.Client, r.PersonID, err)
		}
		if r.BodyID != o.BodyID || t.start.After(day) || t.end.Before(day) || r.chiefExecutive() {
			continue
		}
		same := slices.IndexFunc(current, func(c term) bool { return c.PersonID == r.PersonID })
		switch {
		case same < 0:
			current = append(current, t)
		case t.start.After(current[same].start):
			current[same] = t
		}
	}
	if len(current) == 0 {
		return sources.Roster{}, fmt.Errorf("%w: %s has no office records for body %d on %s", sources.ErrNoRoster, a.cfg.Client, o.BodyID, date)
	}
	members := make([]sources.BoardMember, len(current))
	for i, t := range current {
		members[i] = t.member()
	}
	return sources.Roster{Source: sources.RosterFromOfficeRecords, Members: members}, nil
}

func (r officeRecord) term() (term, error) {
	if r.PersonID <= 0 {
		return term{}, errors.New("no person id")
	}
	start, err := time.Parse(eventTimestampLayout, r.StartDate)
	if err != nil {
		return term{}, fmt.Errorf("start date %q", r.StartDate)
	}
	end, err := time.Parse(eventTimestampLayout, r.EndDate)
	if err != nil {
		return term{}, fmt.Errorf("end date %q", r.EndDate)
	}
	return term{officeRecord: r, start: start, end: end}, nil
}

func (r officeRecord) chiefExecutive() bool {
	return strings.Contains(strings.ToLower(r.Title), "chief executive officer")
}

func (r officeRecord) member() sources.BoardMember {
	role := sources.RoleMember
	switch strings.ToLower(strings.TrimSpace(r.MemberType)) {
	case "chair":
		role = sources.RoleChair
	case "vice chair":
		role = sources.RoleViceChair
	}
	return sources.BoardMember{
		Name:   strings.TrimSpace(r.FullName),
		Seat:   strings.TrimSpace(r.Title),
		Role:   role,
		Voting: !strings.Contains(strings.ToLower(r.Title), "non-voting"),
	}
}

const (
	rosterHeading     = "Board Members"
	maxRosterSequence = 10
)

type agendaItem struct {
	ID       int    `json:"EventItemId" xml:"EventItemId"`
	Sequence int    `json:"EventItemAgendaSequence" xml:"EventItemAgendaSequence"`
	Title    string `json:"EventItemTitle" xml:"EventItemTitle"`
}

func (AgendaItems) valid() bool { return true }

func (AgendaItems) read(ctx context.Context, a *Adapter, eventID string, _ time.Time) (sources.Roster, error) {
	items, err := readAll[agendaItem](ctx, a, "events/"+url.PathEscape(eventID)+"/eventitems", "GranicusEventItem", url.Values{
		"$filter":  {fmt.Sprintf("EventItemAgendaSequence ge 1 and EventItemAgendaSequence le %d", maxRosterSequence)},
		"$orderby": {"EventItemAgendaSequence"},
	})
	if err != nil {
		return sources.Roster{}, err
	}
	if slices.ContainsFunc(items, func(i agendaItem) bool { return i.ID <= 0 }) {
		return sources.Roster{}, fmt.Errorf("%w: %s event %s has an agenda item without an id", ErrMalformed, a.cfg.Client, eventID)
	}
	items = slices.DeleteFunc(items, func(i agendaItem) bool { return i.Sequence < 1 })
	slices.SortStableFunc(items, func(x, y agendaItem) int { return cmp.Compare(x.Sequence, y.Sequence) })
	heading := slices.IndexFunc(items, func(i agendaItem) bool {
		return strings.EqualFold(strings.TrimSpace(i.Title), rosterHeading)
	})
	if heading < 0 {
		return sources.Roster{}, fmt.Errorf("%w: %s event %s has no %q agenda item", sources.ErrNoRoster, a.cfg.Client, eventID, rosterHeading)
	}
	if heading+1 == len(items) {
		return sources.Roster{}, fmt.Errorf("%w: %s event %s has nothing after its %q agenda item", ErrMalformed, a.cfg.Client, eventID, rosterHeading)
	}
	var members []sources.BoardMember
	for line := range strings.Lines(items[heading+1].Title) {
		if line = strings.TrimSpace(line); line != "" {
			members = append(members, agendaMember(line))
		}
	}
	return sources.Roster{Source: sources.RosterFromAgenda, Members: members}, nil
}

func agendaMember(line string) sources.BoardMember {
	plain := sources.BoardMember{Name: line, Role: sources.RoleMember, Voting: true}
	comma := strings.LastIndex(line, ",")
	if comma < 0 {
		return plain
	}
	seated := sources.BoardMember{Name: strings.TrimSpace(line[:comma]), Seat: strings.TrimSpace(line[comma+1:]), Voting: true}
	switch strings.ToLower(seated.Seat) {
	case "chair":
		seated.Role = sources.RoleChair
	case "vice chair":
		seated.Role = sources.RoleViceChair
	case "ex-officio":
		seated.Role, seated.Voting = sources.RoleExOfficio, false
	default:
		return plain
	}
	return seated
}

func readAll[T any](ctx context.Context, a *Adapter, path, element string, query url.Values) ([]T, error) {
	raws, err := a.records(ctx, path, element, query)
	if err != nil {
		return nil, err
	}
	all := make([]T, len(raws))
	for i, raw := range raws {
		if err := raw.unmarshal(raw.data, &all[i]); err != nil {
			return nil, fmt.Errorf("%w: %s %s: record %d: %w", ErrMalformed, a.cfg.Client, path, i, err)
		}
	}
	return all, nil
}
