package store

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDeliveryCursorKeepsItsEncoding(t *testing.T) {
	const cursor = "eyJzIjoiMGI3ZTZhMWMtM2YyZC00YzVlLTlhOGItMWQyZTNmNDA1MTYyIiwiZiI6IjIwMjYtMTEtMjBUMjA6MzA6MTUuMTIzNDU2WiIsImUiOiI5ZjhlN2Q2Yy01YjRhLTQzOTItODE3MC02ZjVlNGQzYzJiMWEifSgKeDVg93FP"
	sub := WebhookSubscriptionID{UUID: uuid.MustParse("0b7e6a1c-3f2d-4c5e-9a8b-1d2e3f405162")}
	event := EventID{UUID: uuid.MustParse("9f8e7d6c-5b4a-4392-8170-6f5e4d3c2b1a")}
	at := time.Date(2026, 11, 20, 12, 30, 15, 123456000, time.FixedZone("PST", -8*3600))
	if got := encodeDeliveryCursor(sub, WebhookDeliveryLogEntry{EventID: event, FirstAttemptAt: at}); got != cursor {
		t.Errorf("encodeDeliveryCursor = %s, want %s", got, cursor)
	}
	c, err := decodeDeliveryCursor(cursor, sub)
	if err != nil || c.SubscriptionID != sub || c.EventID != event || !c.FirstAttemptAt.Equal(at) {
		t.Errorf("decodeDeliveryCursor = %+v, %v", c, err)
	}
}
