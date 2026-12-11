package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
)

func encodedWebhookKey(fill byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, config.WebhookSecretKeyBytes))
}

func TestResealRefusesBeforeTouchingTheDatabase(t *testing.T) {
	for name, tc := range map[string]struct {
		key, previous string
		want          string
	}{
		"no key":      {"", "", errResealNoKey.Error()},
		"unreachable": {encodedWebhookKey(1), encodedWebhookKey(2), "could not connect to the database"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", unreachableDatabaseURL)
			t.Setenv("WEBHOOK_SECRET_KEY", tc.key)
			t.Setenv("WEBHOOK_SECRET_KEY_PREVIOUS", tc.previous)
			var out strings.Builder
			err := dispatch(t.Context(), []string{resealCommand}, &out, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), nothingChanged) || out.Len() != 0 {
				t.Errorf("err = %v, output %q; want %q and %q", err, out.String(), tc.want, nothingChanged)
			}
		})
	}
	for name, tc := range map[string]struct{ key, previous, want string }{
		"bad previous key": {encodedWebhookKey(1), "short", "WEBHOOK_SECRET_KEY_PREVIOUS must be"},
		"previous only":    {"", encodedWebhookKey(1), "WEBHOOK_SECRET_KEY_PREVIOUS is set without WEBHOOK_SECRET_KEY"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", unreachableDatabaseURL)
			t.Setenv("WEBHOOK_SECRET_KEY", tc.key)
			t.Setenv("WEBHOOK_SECRET_KEY_PREVIOUS", tc.previous)
			var out strings.Builder
			if err := dispatch(t.Context(), []string{resealCommand}, &out, io.Discard); err == nil || !strings.HasPrefix(err.Error(), tc.want) || out.Len() != 0 {
				t.Errorf("err = %v, output %q; want %q", err, out.String(), tc.want)
			}
		})
	}
	if err := dispatch(t.Context(), []string{resealCommand, "now"}, io.Discard, io.Discard); !errors.Is(err, errResealUsage) {
		t.Errorf("an extra argument: err = %v, want the usage error", err)
	}
}

func TestReportReseal(t *testing.T) {
	raced, broken := uuid.New(), uuid.New()
	for name, tc := range map[string]struct {
		result  resealResult
		out     string
		wantErr string
	}{
		"all done": {resealResult{total: 3, changed: 2}, "re-encrypted 2 of 3 webhook secrets under the current key\n", ""},
		"raced": {
			resealResult{total: 2, changed: 1, raced: []uuid.UUID{raced}},
			"re-encrypted 1 of 2 webhook secrets under the current key\nsubscription " + raced.String() + ": changed or deleted while this ran; run again to check it\n",
			"1 webhook secrets changed while this ran",
		},
		"unreadable": {
			resealResult{total: 2, unreadable: []uuid.UUID{broken}},
			"re-encrypted 0 of 2 webhook secrets under the current key\nsubscription " + broken.String() + ": opens under neither key\n",
			"1 webhook secrets open under neither",
		},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			err := reportReseal(&out, tc.result)
			if out.String() != tc.out {
				t.Errorf("output %q, want %q", out.String(), tc.out)
			}
			if (tc.wantErr == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tc.wantErr)) {
				t.Errorf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}
