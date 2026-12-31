package sourcestest

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
)

type Adapter struct {
	mu       sync.Mutex
	meetings []sources.Meeting
	err      error
	calls    []sources.Window
}

func Returning(meetings ...sources.Meeting) *Adapter {
	return &Adapter{meetings: slices.Clone(meetings)}
}

func Failing(err error) *Adapter {
	return &Adapter{err: err}
}

func (a *Adapter) Set(meetings ...sources.Meeting) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.meetings = slices.Clone(meetings)
	a.err = nil
}

func (a *Adapter) Fail(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.err = err
}

func (a *Adapter) Meetings(ctx context.Context, window sources.Window) ([]sources.Meeting, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, window)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.err != nil {
		return nil, a.err
	}
	return slices.Clone(a.meetings), nil
}

func (a *Adapter) Calls() []sources.Window {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.calls)
}

type RosterAdapter struct {
	*Adapter

	mu     sync.Mutex
	roster sources.Roster
	err    error
	reads  []RosterRead
}

type RosterRead struct {
	SourceID string
	StartsAt time.Time
}

func WithRoster(a *Adapter, r sources.Roster) *RosterAdapter {
	return &RosterAdapter{Adapter: a, roster: r}
}

func (a *RosterAdapter) SetRoster(r sources.Roster) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.roster, a.err = r, nil
}

func (a *RosterAdapter) FailRoster(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.err = err
}

func (a *RosterAdapter) Roster(ctx context.Context, sourceID string, startsAt time.Time) (sources.Roster, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reads = append(a.reads, RosterRead{SourceID: sourceID, StartsAt: startsAt.UTC()})
	if err := ctx.Err(); err != nil {
		return sources.Roster{}, err
	}
	return a.roster, a.err
}

func (a *RosterAdapter) RosterReads() []RosterRead {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.reads)
}

func Constructor(a sources.Adapter) sources.Constructor {
	return func(sources.Deps) sources.Adapter { return a }
}

type Clock struct {
	mu  sync.Mutex
	now time.Time
}

func NewClock(now time.Time) *Clock {
	return &Clock{now: now.UTC()}
}

func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *Clock) Set(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = now.UTC()
}

func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}
