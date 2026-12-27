//go:build integration

package store_test

import (
	"context"
	"testing"

	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

func TestLastKnownFlagsRoundTrip(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM feature_flag_last_known WHERE flag LIKE 'store-test-%'`)
	})

	if err := s.SaveLastKnownFlag(ctx, "store-test-on", true); err != nil {
		t.Fatalf("SaveLastKnownFlag: %v", err)
	}
	if err := s.SaveLastKnownFlag(ctx, "store-test-flip", true); err != nil {
		t.Fatalf("SaveLastKnownFlag: %v", err)
	}
	if err := s.SaveLastKnownFlag(ctx, "store-test-flip", false); err != nil {
		t.Fatalf("SaveLastKnownFlag over an existing row: %v", err)
	}

	values, err := s.LastKnownFlags(ctx)
	if err != nil {
		t.Fatalf("LastKnownFlags: %v", err)
	}
	if on, ok := values["store-test-on"]; !ok || !on {
		t.Errorf("store-test-on = %v, %v; want true", on, ok)
	}
	if flip, ok := values["store-test-flip"]; !ok || flip {
		t.Errorf("store-test-flip = %v, %v; want false after the second save", flip, ok)
	}

	if err := s.SaveLastKnownFlag(ctx, "", true); err == nil {
		t.Error("an empty flag name was saved")
	}
}
