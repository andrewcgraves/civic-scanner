package store

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	fuzzAgencyID = uuid.MustParse("6f1c1e7a-3a35-4f0e-9d7b-2a8c3b1d9e01")
	fuzzEventID  = uuid.MustParse("0b9d3c52-91a4-4a36-8f6e-5a0e7c2d4b13")
	fuzzStart    = time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)

	fuzzSubscriptionID  = WebhookSubscriptionID{uuid.MustParse("3d7e2b91-5c48-4f1a-b6e0-8a2f9c4d1e57")}
	fuzzDeliveryEventID = EventID{fuzzEventID}
)

func signedCursor(payload []byte, checksum func([]byte) []byte, sign bool) string {
	if !sign {
		return string(payload)
	}
	return base64.RawURLEncoding.EncodeToString(append(payload, checksum(payload)...))
}

func FuzzDecodeMeetingCursor(f *testing.F) {
	f.Add([]byte(encodeMeetingCursor(Meeting{AgencyID: fuzzAgencyID, StartsAt: fuzzStart, ID: fuzzEventID})), false)
	f.Add([]byte(`{"a":"`+fuzzAgencyID.String()+`","s":"2026-11-20T10:00:00-08:00","i":"`+fuzzEventID.String()+`"}`), true)
	f.Add([]byte(`{"a":"`+fuzzAgencyID.String()+`","s":"0001-01-01T00:00:00Z","i":"`+fuzzEventID.String()+`"}`), true)
	f.Add([]byte(`{"a":"`+uuid.NewString()+`","s":"2026-11-20T18:00:00Z","i":"`+fuzzEventID.String()+`"}`), true)
	f.Add([]byte(`null`), true)
	f.Fuzz(func(t *testing.T, payload []byte, sign bool) {
		c, err := decodeMeetingCursor(signedCursor(payload, meetingCursorChecksum, sign), fuzzAgencyID)
		if err != nil {
			if !errors.Is(err, ErrInvalidCursor) || c != (meetingCursor{}) {
				t.Fatalf("decode failed with %v and %+v", err, c)
			}
			return
		}
		if c.AgencyID != fuzzAgencyID || c.StartsAt.IsZero() || c.ID == uuid.Nil {
			t.Fatalf("accepted %+v", c)
		}
		again, err := decodeMeetingCursor(encodeMeetingCursor(Meeting{AgencyID: c.AgencyID, StartsAt: c.StartsAt, ID: c.ID}), fuzzAgencyID)
		if err != nil || again.AgencyID != c.AgencyID || !again.StartsAt.Equal(c.StartsAt) || again.ID != c.ID {
			t.Fatalf("re-encoding %+v decoded to %+v, %v", c, again, err)
		}
	})
}

func FuzzDecodeDeliveryCursor(f *testing.F) {
	f.Add([]byte(encodeDeliveryCursor(fuzzSubscriptionID, WebhookDeliveryLogEntry{FirstAttemptAt: fuzzStart, EventID: fuzzDeliveryEventID})), false)
	f.Add([]byte(`{"s":"`+fuzzSubscriptionID.String()+`","f":"2026-11-20T10:00:00.123456789-08:00","e":"`+fuzzEventID.String()+`"}`), true)
	f.Add([]byte(`{"s":"`+fuzzSubscriptionID.String()+`","f":"0001-01-01T00:00:00Z","e":"`+fuzzEventID.String()+`"}`), true)
	f.Add([]byte(`{"s":"`+fuzzSubscriptionID.String()+`","f":"2026-11-20T18:00:00Z","e":"00000000-0000-0000-0000-000000000000"}`), true)
	f.Add([]byte(`[]`), true)
	f.Fuzz(func(t *testing.T, payload []byte, sign bool) {
		c, err := decodeDeliveryCursor(signedCursor(payload, deliveryCursorChecksum, sign), fuzzSubscriptionID)
		if err != nil {
			if !errors.Is(err, ErrInvalidCursor) || c != (deliveryCursor{}) {
				t.Fatalf("decode failed with %v and %+v", err, c)
			}
			return
		}
		if c.SubscriptionID != fuzzSubscriptionID || c.FirstAttemptAt.IsZero() || c.EventID.UUID == uuid.Nil {
			t.Fatalf("accepted %+v", c)
		}
		again, err := decodeDeliveryCursor(encodeDeliveryCursor(c.SubscriptionID, WebhookDeliveryLogEntry{FirstAttemptAt: c.FirstAttemptAt, EventID: c.EventID}), fuzzSubscriptionID)
		if err != nil || again.SubscriptionID != c.SubscriptionID || !again.FirstAttemptAt.Equal(c.FirstAttemptAt) || again.EventID != c.EventID {
			t.Fatalf("re-encoding %+v decoded to %+v, %v", c, again, err)
		}
	})
}
