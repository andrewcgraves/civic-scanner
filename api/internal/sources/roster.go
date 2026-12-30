package sources

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type BoardRole string

const (
	RoleChair     BoardRole = "chair"
	RoleViceChair BoardRole = "vice_chair"
	RoleMember    BoardRole = "member"
	RoleAlternate BoardRole = "alternate"
	RoleExOfficio BoardRole = "ex_officio"
)

type RosterSource string

const (
	RosterFromOfficeRecords RosterSource = "legistar_officerecords"
	RosterFromAgenda        RosterSource = "agenda"
)

type BoardMember struct {
	Name   string
	Seat   string
	Role   BoardRole
	Voting bool
}

type Roster struct {
	Source  RosterSource
	Members []BoardMember
}

type RosterReader interface {
	Roster(ctx context.Context, sourceID string, startsAt time.Time) (Roster, error)
}

var (
	ErrNoRoster      = errors.New("sources: no roster published")
	ErrInvalidRoster = errors.New("sources: invalid roster")
)

const maxMemberNameLength = 100

func (r *Registry) RosterReader(slug string) (RosterReader, bool) {
	a, ok := r.Lookup(slug)
	if !ok {
		return nil, false
	}
	reader, ok := a.(RosterReader)
	return reader, ok
}

func (r Roster) Validate() error {
	if len(r.Members) == 0 {
		return fmt.Errorf("%w: no members", ErrInvalidRoster)
	}
	seen := make(map[string]bool, len(r.Members))
	for i, m := range r.Members {
		if err := m.validate(); err != nil {
			return fmt.Errorf("%w: member %d: %w", ErrInvalidRoster, i, err)
		}
		if seen[m.Name] {
			return fmt.Errorf("%w: duplicate name %q", ErrInvalidRoster, m.Name)
		}
		seen[m.Name] = true
	}
	return nil
}

func (m BoardMember) validate() error {
	switch {
	case strings.TrimSpace(m.Name) == "":
		return errors.New("blank name")
	case utf8.RuneCountInString(m.Name) > maxMemberNameLength:
		return fmt.Errorf("name of %d characters", utf8.RuneCountInString(m.Name))
	case strings.ContainsFunc(m.Name, breaksLine):
		return fmt.Errorf("name %q is not a single line", m.Name)
	}
	switch m.Role {
	case RoleChair, RoleViceChair, RoleMember, RoleAlternate, RoleExOfficio:
		return nil
	default:
		return fmt.Errorf("unknown role %q", m.Role)
	}
}

func breaksLine(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp)
}
