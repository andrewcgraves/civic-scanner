package store

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"pgregory.net/rapid"
)

var (
	firstEncodableInstant = time.Date(1, 1, 1, 0, 0, 1, 0, time.UTC).Unix()
	lastEncodableInstant  = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC).Unix()
)

func anyID() *rapid.Generator[uuid.UUID] {
	return rapid.Custom(func(t *rapid.T) uuid.UUID {
		id, err := uuid.FromBytes(rapid.SliceOfN(rapid.Byte(), 16, 16).Draw(t, "id bytes"))
		if err != nil {
			t.Fatal(err)
		}
		if id == uuid.Nil {
			t.Skip("nil id")
		}
		return id
	})
}

func anyInstant() *rapid.Generator[time.Time] {
	return rapid.Custom(func(t *rapid.T) time.Time {
		at := time.Unix(rapid.Int64Range(firstEncodableInstant, lastEncodableInstant).Draw(t, "seconds"), rapid.Int64Range(0, 999_999_999).Draw(t, "nanos"))
		return at.In(time.FixedZone("", rapid.IntRange(-14*3600, 14*3600).Draw(t, "offset")))
	})
}

func TestMeetingCursorRoundTripsAnyPosition(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		m := Meeting{AgencyID: anyID().Draw(t, "agency"), StartsAt: anyInstant().Draw(t, "starts at"), ID: anyID().Draw(t, "meeting")}
		got, err := decodeMeetingCursor(encodeMeetingCursor(m), m.AgencyID)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.AgencyID != m.AgencyID || !got.StartsAt.Equal(m.StartsAt) || got.ID != m.ID {
			t.Fatalf("got %+v, want %+v", got, m)
		}
		if other := anyID().Draw(t, "other agency"); other != m.AgencyID {
			if _, err := decodeMeetingCursor(encodeMeetingCursor(m), other); err == nil {
				t.Fatalf("a cursor for agency %s decoded for agency %s", m.AgencyID, other)
			}
		}
	})
}

func TestDeliveryCursorRoundTripsAnyPosition(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		subscription := WebhookSubscriptionID{anyID().Draw(t, "subscription")}
		d := WebhookDeliveryLogEntry{FirstAttemptAt: anyInstant().Draw(t, "first attempt"), EventID: EventID{anyID().Draw(t, "event")}}
		got, err := decodeDeliveryCursor(encodeDeliveryCursor(subscription, d), subscription)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.SubscriptionID != subscription || !got.FirstAttemptAt.Equal(d.FirstAttemptAt) || got.EventID != d.EventID {
			t.Fatalf("got %+v, want %s %+v", got, subscription, d)
		}
		if other := (WebhookSubscriptionID{anyID().Draw(t, "other subscription")}); other != subscription {
			if _, err := decodeDeliveryCursor(encodeDeliveryCursor(subscription, d), other); err == nil {
				t.Fatalf("a cursor for subscription %s decoded for %s", subscription, other)
			}
		}
	})
}
