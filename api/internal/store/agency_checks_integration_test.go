//go:build integration

package store_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

var checkCutoff = time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)

func seedCheckedAgency(t *testing.T, pool *pgxpool.Pool, slug, name, status string, lastCheckedAt time.Time) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	var id uuid.UUID
	if err := pool.QueryRow(ctx,
		`INSERT INTO agencies (slug, name, status, website, last_checked_at) VALUES ($1, $2, $3, 'https://example.com', $4) RETURNING id`,
		slug, name, status, lastCheckedAt).Scan(&id); err != nil {
		t.Fatalf("insert agency: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM agencies WHERE id = $1`, id)
	})
	return id
}

func TestListStaleAgenciesFiltersByStatusSlugAndCutoff(t *testing.T) {
	pool := testdb.Pool(t)
	s := store.New(pool)
	suffix := uuid.NewString()[:8]
	stale := checkCutoff.Add(-24 * time.Hour)
	seedCheckedAgency(t, pool, "checks-zeta-"+suffix, "Zeta", "live", stale)
	seedCheckedAgency(t, pool, "checks-alpha-b-"+suffix, "Alpha", "live", checkCutoff.Add(-time.Second))
	seedCheckedAgency(t, pool, "checks-alpha-a-"+suffix, "Alpha", "live", stale)
	seedCheckedAgency(t, pool, "checks-at-cutoff-"+suffix, "At cutoff", "live", checkCutoff)
	seedCheckedAgency(t, pool, "checks-pending-"+suffix, "Pending", "pending", stale)
	seedCheckedAgency(t, pool, "checks-rejected-"+suffix, "Rejected", "rejected", stale)
	seedCheckedAgency(t, pool, "checks-not-asked-"+suffix, "Not asked", "live", stale)

	got, err := s.ListStaleAgencies(t.Context(), []string{
		"checks-zeta-" + suffix, "checks-alpha-b-" + suffix, "checks-alpha-a-" + suffix,
		"checks-at-cutoff-" + suffix, "checks-pending-" + suffix, "checks-rejected-" + suffix, "checks-unknown-" + suffix,
	}, checkCutoff)
	if err != nil {
		t.Fatalf("ListStaleAgencies: %v", err)
	}
	for i := range got {
		got[i].LastCheckedAt = got[i].LastCheckedAt.UTC()
	}
	want := []store.StaleAgency{
		{Slug: "checks-alpha-a-" + suffix, Name: "Alpha", LastCheckedAt: stale},
		{Slug: "checks-alpha-b-" + suffix, Name: "Alpha", LastCheckedAt: checkCutoff.Add(-time.Second)},
		{Slug: "checks-zeta-" + suffix, Name: "Zeta", LastCheckedAt: stale},
	}
	if !slices.Equal(got, want) {
		t.Errorf("stale agencies = %+v, want %+v", got, want)
	}

	if got, err := s.ListStaleAgencies(t.Context(), nil, checkCutoff); err != nil || len(got) != 0 {
		t.Errorf("without slugs = %+v, %v, want none", got, err)
	}
}

func TestRecordAgencyCheckTxFollowsItsTransaction(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	slug := "checks-record-" + uuid.NewString()[:8]
	other := "checks-other-" + uuid.NewString()[:8]
	before := checkCutoff.Add(-24 * time.Hour)
	id := seedCheckedAgency(t, pool, slug, slug, "live", before)
	seedCheckedAgency(t, pool, other, other, "live", before)
	stale := func() []string {
		t.Helper()
		agencies, err := s.ListStaleAgencies(ctx, []string{slug, other}, checkCutoff)
		if err != nil {
			t.Fatal(err)
		}
		var slugs []string
		for _, a := range agencies {
			slugs = append(slugs, a.Slug)
		}
		return slugs
	}

	errAbort := errors.New("abort")
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := s.RecordAgencyCheckTx(ctx, tx, id, checkCutoff); err != nil {
			return err
		}
		return errAbort
	})
	if !errors.Is(err, errAbort) {
		t.Fatalf("aborted transaction = %v", err)
	}
	if got, want := stale(), []string{other, slug}; !slices.Equal(got, want) {
		t.Errorf("stale after a rollback = %v, want %v", got, want)
	}

	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return s.RecordAgencyCheckTx(ctx, tx, id, checkCutoff)
	}); err != nil {
		t.Fatalf("RecordAgencyCheckTx: %v", err)
	}
	if got, want := stale(), []string{other}; !slices.Equal(got, want) {
		t.Errorf("stale after a recorded check = %v, want %v", got, want)
	}
}
