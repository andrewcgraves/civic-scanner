package sources_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
)

func validRoster() sources.Roster {
	return sources.Roster{Source: sources.RosterFromAgenda, Members: []sources.BoardMember{
		{Name: "Ada Lovelace", Seat: "Chair", Role: sources.RoleChair, Voting: true},
		{Name: "José Núñez", Role: sources.RoleMember, Voting: true},
	}}
}

func TestRosterValidateAcceptsEveryRoleAndTheLongestName(t *testing.T) {
	r := validRoster()
	r.Members = append(
		r.Members,
		sources.BoardMember{Name: strings.Repeat("ñ", 100), Role: sources.RoleViceChair},
		sources.BoardMember{Name: "Alternate", Role: sources.RoleAlternate},
		sources.BoardMember{Name: "Ex Officio", Role: sources.RoleExOfficio},
	)
	if err := r.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestRosterValidateRejectsContractViolations(t *testing.T) {
	cases := map[string]func(*sources.Roster){
		"no members":          func(r *sources.Roster) { r.Members = nil },
		"empty name":          func(r *sources.Roster) { r.Members[1].Name = "" },
		"blank name":          func(r *sources.Roster) { r.Members[1].Name = " \t" },
		"name too long":       func(r *sources.Roster) { r.Members[1].Name = strings.Repeat("n", 101) },
		"two lines":           func(r *sources.Roster) { r.Members[1].Name = "Ada\nGrace" },
		"carriage return":     func(r *sources.Roster) { r.Members[1].Name = "Ada\rGrace" },
		"line separator":      func(r *sources.Roster) { r.Members[1].Name = "Ada\u2028Grace" },
		"duplicate name":      func(r *sources.Roster) { r.Members[1].Name = r.Members[0].Name },
		"unknown role":        func(r *sources.Roster) { r.Members[1].Role = "treasurer" },
		"no role":             func(r *sources.Roster) { r.Members[1].Role = "" },
		"first member broken": func(r *sources.Roster) { r.Members[0].Name = "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			r := validRoster()
			mutate(&r)
			if err := r.Validate(); !errors.Is(err, sources.ErrInvalidRoster) {
				t.Fatalf("Validate = %v, want ErrInvalidRoster", err)
			}
		})
	}
}

type rosterAdapter struct {
	sources.Adapter
}

func (rosterAdapter) Roster(context.Context, string, time.Time) (sources.Roster, error) {
	return validRoster(), nil
}

func TestRegistryFindsOnlyAdaptersThatReadRosters(t *testing.T) {
	registry := sources.NewRegistry(sources.Deps{}, map[string]sources.Constructor{
		"with":    sourcestest.Constructor(rosterAdapter{sourcestest.Returning()}),
		"without": sourcestest.Constructor(sourcestest.Returning()),
	})
	reader, ok := registry.RosterReader("with")
	if !ok {
		t.Fatal("no roster reader for an adapter that has one")
	}
	if got, err := reader.Roster(t.Context(), "1", time.Time{}); err != nil || len(got.Members) != 2 {
		t.Errorf("Roster = %+v, %v", got, err)
	}
	for _, slug := range []string{"without", "unknown"} {
		if _, ok := registry.RosterReader(slug); ok {
			t.Errorf("roster reader found for %q", slug)
		}
	}
	var none *sources.Registry
	if _, ok := none.RosterReader("with"); ok {
		t.Error("nil registry has a roster reader")
	}
}
