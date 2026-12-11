package jobs

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

func TestWebhookJobArgsKeepTheirQueuedJSON(t *testing.T) {
	sub := store.WebhookSubscriptionID{UUID: uuid.MustParse("0b7e6a1c-3f2d-4c5e-9a8b-1d2e3f405162")}
	event := store.EventID{UUID: uuid.MustParse("9f8e7d6c-5b4a-4392-8170-6f5e4d3c2b1a")}
	const both = `{"subscription_id":"0b7e6a1c-3f2d-4c5e-9a8b-1d2e3f405162","event_id":"9f8e7d6c-5b4a-4392-8170-6f5e4d3c2b1a"}`
	cases := map[string]struct {
		args   any
		wire   string
		decode func([]byte) (any, error)
	}{
		"deliver_webhook": {
			DeliverWebhookArgs{SubscriptionID: sub, EventID: event},
			both,
			func(b []byte) (any, error) { var a DeliverWebhookArgs; err := json.Unmarshal(b, &a); return a, err },
		},
		"fan_out_webhooks": {
			FanOutWebhooksArgs{EventID: event},
			`{"event_id":"9f8e7d6c-5b4a-4392-8170-6f5e4d3c2b1a"}`,
			func(b []byte) (any, error) { var a FanOutWebhooksArgs; err := json.Unmarshal(b, &a); return a, err },
		},
		"run_paid_prompts": {
			RunDirectedPromptsArgs{SubscriptionID: sub, EventID: event},
			both,
			func(b []byte) (any, error) { var a RunDirectedPromptsArgs; err := json.Unmarshal(b, &a); return a, err },
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := json.Marshal(tc.args)
			if err != nil || string(got) != tc.wire {
				t.Errorf("json.Marshal = %s, %v; want %s", got, err, tc.wire)
			}
			decoded, err := tc.decode([]byte(tc.wire))
			if err != nil || decoded != tc.args {
				t.Errorf("json.Unmarshal(%s) = %+v, %v; want %+v", tc.wire, decoded, err, tc.args)
			}
		})
	}
}
