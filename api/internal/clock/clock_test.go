package clock

import (
	"testing"
	"time"
)

func TestSystemReadsTheWallClock(t *testing.T) {
	before := time.Now()
	got := System{}.Now()
	if got.Before(before) || got.After(time.Now()) {
		t.Errorf("System.Now = %v, want a time between the reads around it", got)
	}
}

func TestUTCReadsTheWallClockInUTC(t *testing.T) {
	before := time.Now()
	got := UTC{}.Now()
	if got.Location() != time.UTC || got.Before(before.Truncate(time.Second)) || got.After(time.Now()) {
		t.Errorf("UTC.Now = %v", got)
	}
}

func TestFuncIsAClock(t *testing.T) {
	at := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	var c Clock = Func(func() time.Time { return at })
	if !c.Now().Equal(at) {
		t.Errorf("Func.Now = %v, want %v", c.Now(), at)
	}
}
