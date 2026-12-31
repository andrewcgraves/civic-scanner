package escribe

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/fetch"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
)

var (
	ErrInvalidConfig = errors.New("escribe: invalid config")
	ErrMalformed     = errors.New("escribe: malformed response")
)

var (
	escribeHost        = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+escribemeetings\.com$`)
	cancellationNotice = regexp.MustCompile(`(?i)cancell?ation notice|notice of cancell?ation|aviso de cancelaci[oó]`)
)

const startLayout = "2006/01/02 15:04:05"

type Config struct {
	Host         string
	MeetingTypes []string
	TimeZone     string
}

type Adapter struct {
	portal  *url.URL
	types   []string
	loc     *time.Location
	fetcher fetch.Fetcher
	clock   clock.Clock
	logger  *slog.Logger
}

func New(cfg Config, deps sources.Deps) (*Adapter, error) {
	a, err := cfg.adapter()
	if err != nil {
		return nil, err
	}
	return a.with(deps), nil
}

func Constructor(cfg Config) sources.Constructor {
	a, err := cfg.adapter()
	if err != nil {
		panic(err)
	}
	return func(deps sources.Deps) sources.Adapter {
		return a.with(deps)
	}
}

func (a Adapter) with(deps sources.Deps) *Adapter {
	a.fetcher = deps.Fetcher
	a.clock = deps.Clock
	a.logger = deps.Log().With("host", a.portal.Host)
	return &a
}

func (c Config) adapter() (Adapter, error) {
	if !escribeHost.MatchString(c.Host) {
		return Adapter{}, fmt.Errorf("%w: host %q is not a lower-case host under escribemeetings.com", ErrInvalidConfig, c.Host)
	}
	types := make([]string, len(c.MeetingTypes))
	for i, t := range c.MeetingTypes {
		types[i] = strings.ToLower(normalize(t))
	}
	if len(types) == 0 || slices.Contains(types, "") {
		return Adapter{}, fmt.Errorf("%w: meeting types %q", ErrInvalidConfig, c.MeetingTypes)
	}
	if c.TimeZone == "" {
		return Adapter{}, fmt.Errorf("%w: no time zone", ErrInvalidConfig)
	}
	loc, err := time.LoadLocation(c.TimeZone)
	if err != nil {
		return Adapter{}, fmt.Errorf("%w: time zone: %w", ErrInvalidConfig, err)
	}
	return Adapter{portal: &url.URL{Scheme: "https", Host: c.Host, Path: "/"}, types: types, loc: loc}, nil
}

type item struct {
	ID        string     `json:"ID"`
	Name      string     `json:"MeetingName"`
	Type      string     `json:"MeetingType"`
	StartDate string     `json:"StartDate"`
	Documents []document `json:"MeetingDocumentLink"`

	startsAt time.Time
}

type document struct {
	Type   string `json:"Type"`
	Format string `json:"Format"`
	Title  string `json:"Title"`
	URL    string `json:"Url"`
}

func (a *Adapter) Meetings(ctx context.Context, window sources.Window) ([]sources.Meeting, error) {
	raws, err := a.calendar(ctx, window)
	if err != nil {
		return nil, err
	}
	now := a.clock.Now()
	var meetings []sources.Meeting
	seen := map[string]bool{}
	read, unreadable := 0, 0
	for i, raw := range raws {
		it, err := a.parse(raw)
		if it.Type != "" && !a.follows(it.Type) {
			if err == nil && window.Contains(it.startsAt) && a.resemblesFollowed(it.Type) {
				a.logger.InfoContext(ctx, "escribe: left out a meeting whose type extends a followed type", "meeting", it.ID, "type", it.Type)
			}
			continue
		}
		if err != nil {
			unreadable++
			a.logger.WarnContext(ctx, "escribe: skipped an unreadable meeting", "index", i, "meeting", it.ID, "error", err)
			continue
		}
		read++
		if !window.Contains(it.startsAt) {
			continue
		}
		if seen[it.ID] {
			a.logger.WarnContext(ctx, "escribe: one meeting id appears twice; keeping the first entry", "meeting", it.ID)
			continue
		}
		seen[it.ID] = true
		meetings = append(meetings, a.meeting(ctx, it, now))
	}
	switch {
	case read == 0 && unreadable > 0:
		return nil, fmt.Errorf("%w: %s: all %d followed meetings are unreadable", ErrMalformed, a.portal.Host, unreadable)
	case read == 0 && len(raws) > 0:
		a.logger.WarnContext(ctx, "escribe: no meeting is of a followed type; the type may have been renamed", "meetings", len(raws), "types", a.types)
	}
	slices.SortFunc(meetings, func(x, y sources.Meeting) int {
		return cmp.Or(x.StartsAt.Compare(y.StartsAt), strings.Compare(x.SourceID, y.SourceID))
	})
	return meetings, nil
}

func (a *Adapter) calendar(ctx context.Context, window sources.Window) ([]json.RawMessage, error) {
	body, err := json.Marshal(map[string]string{
		"calendarStartDate": window.From.In(a.loc).Format(time.DateOnly),
		"calendarEndDate":   window.To.In(a.loc).AddDate(0, 0, 1).Format(time.DateOnly),
	})
	if err != nil {
		return nil, fmt.Errorf("escribe: encode calendar request: %w", err)
	}
	target := a.portal.JoinPath("MeetingsCalendarView.aspx", "GetCalendarMeetings").String()
	resp, err := a.fetcher.Fetch(ctx, fetch.Request{URL: target, JSON: body})
	if err != nil {
		return nil, fmt.Errorf("escribe %s calendar: %w", a.portal.Host, err)
	}
	var calendar struct {
		Meetings *[]json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(resp.Body, &calendar); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrMalformed, target, err)
	}
	if calendar.Meetings == nil {
		return nil, fmt.Errorf("%w: %s: no meeting list", ErrMalformed, target)
	}
	return *calendar.Meetings, nil
}

func (a *Adapter) parse(raw json.RawMessage) (item, error) {
	var it item
	err := json.Unmarshal(raw, &it)
	it.ID, it.Name, it.Type = strings.TrimSpace(it.ID), normalize(it.Name), normalize(it.Type)
	if err != nil {
		return it, err
	}
	if it.ID == "" || it.Name == "" || it.Type == "" {
		return it, errors.New("no id, name or type")
	}
	startsAt, err := time.ParseInLocation(startLayout, strings.TrimSpace(it.StartDate), a.loc)
	it.startsAt = startsAt.UTC()
	return it, err
}

func (a *Adapter) follows(kind string) bool {
	return slices.Contains(a.types, strings.ToLower(kind))
}

func (a *Adapter) resemblesFollowed(kind string) bool {
	return slices.ContainsFunc(a.types, func(t string) bool { return strings.HasPrefix(strings.ToLower(kind), t) })
}

func (a *Adapter) meeting(ctx context.Context, it item, now time.Time) sources.Meeting {
	m := sources.Meeting{
		SourceID:  it.ID,
		Title:     it.Name,
		StartsAt:  it.startsAt,
		Status:    it.status(now),
		PageURL:   a.page(it),
		AgendaURL: a.link(ctx, it, func(d document) bool { return d.Type == "Agenda" && d.Format == ".pdf" }),
	}
	if m.Status == sources.StatusHeld {
		m.RecordingURL = a.link(ctx, it, func(d document) bool { return d.Type == "Video" })
	}
	return m
}

func (it item) status(now time.Time) sources.Status {
	switch {
	case slices.ContainsFunc(it.Documents, document.cancels):
		return sources.StatusCancelled
	case !it.startsAt.After(now) && slices.ContainsFunc(it.Documents, document.provesHeld):
		return sources.StatusHeld
	}
	return sources.StatusScheduled
}

func (d document) cancels() bool {
	return d.Type == "AdditionalDocuments" && cancellationNotice.MatchString(normalize(d.Title))
}

func (d document) provesHeld() bool {
	return d.Type == "Video" || d.Type == "PostAgenda" || d.Type == "PostMinutes"
}

func (a *Adapter) page(it item) string {
	if !slices.ContainsFunc(it.Documents, func(d document) bool { return d.Format == "HTML" }) {
		return a.portal.String()
	}
	return a.portal.JoinPath("Meeting.aspx").String() + "?Id=" + url.QueryEscape(it.ID) + "&lang=English"
}

func (a *Adapter) link(ctx context.Context, it item, wanted func(document) bool) string {
	for _, d := range it.Documents {
		if !wanted(d) {
			continue
		}
		if link, ok := a.absolute(strings.TrimSpace(d.URL)); ok {
			return link
		}
		a.logger.WarnContext(ctx, "escribe: dropped a document link that is not a web address", "meeting", it.ID, "document", d.Title, "url", d.URL)
	}
	return ""
}

func (a *Adapter) absolute(raw string) (string, bool) {
	ref, err := url.Parse(raw)
	if raw == "" || err != nil {
		return "", false
	}
	u := a.portal.ResolveReference(ref)
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	if ref.IsAbs() {
		return raw, true
	}
	return u.String(), true
}

func normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
