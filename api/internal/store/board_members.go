package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type BoardRole string

const (
	BoardRoleChair     BoardRole = "chair"
	BoardRoleViceChair BoardRole = "vice_chair"
	BoardRoleMember    BoardRole = "member"
	BoardRoleAlternate BoardRole = "alternate"
	BoardRoleExOfficio BoardRole = "ex_officio"
)

type BoardMember struct {
	Name   string
	Seat   string
	Role   BoardRole
	Voting bool
	Source string
}

func (s *Store) ReplaceBoardMembers(ctx context.Context, meetingID uuid.UUID, members []BoardMember) error {
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var locked uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM meetings WHERE id = $1 FOR UPDATE`, meetingID).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM meeting_board_members WHERE meeting_id = $1`, meetingID); err != nil {
			return err
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"meeting_board_members"},
			[]string{"meeting_id", "name", "seat", "role", "voting", "source"},
			pgx.CopyFromSlice(len(members), func(i int) ([]any, error) {
				m := members[i]
				return []any{meetingID, m.Name, m.Seat, m.Role, m.Voting, m.Source}, nil
			}))
		return err
	})
	if err != nil {
		return fmt.Errorf("replace board members of meeting %s: %w", meetingID, err)
	}
	return nil
}

func (s *Store) BoardMembers(ctx context.Context, meetingID uuid.UUID) ([]BoardMember, error) {
	rows, err := s.pool.Query(ctx, `
SELECT name, seat, role, voting, source
FROM meeting_board_members
WHERE meeting_id = $1
ORDER BY name`, meetingID)
	if err != nil {
		return nil, fmt.Errorf("query board members: %w", err)
	}
	members, err := pgx.CollectRows(rows, pgx.RowToStructByPos[BoardMember])
	if err != nil {
		return nil, fmt.Errorf("scan board members: %w", err)
	}
	return members, nil
}
