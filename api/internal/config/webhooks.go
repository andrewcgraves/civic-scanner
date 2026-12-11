package config

import (
	"encoding/base64"
	"errors"
	"os"
	"strings"
)

const WebhookSecretKeyBytes = 32

type Webhooks struct {
	SecretKey   Secret
	PreviousKey Secret
}

func (w Webhooks) Configured() bool { return w.SecretKey.IsSet() }

func loadWebhooks() (Webhooks, error) {
	current, currentOK := webhookKey("WEBHOOK_SECRET_KEY")
	previous, previousOK := webhookKey("WEBHOOK_SECRET_KEY_PREVIOUS")
	switch {
	case !currentOK:
		return Webhooks{}, errors.New("WEBHOOK_SECRET_KEY must be 32 random bytes in standard base64, such as the output of openssl rand -base64 32")
	case !previousOK:
		return Webhooks{}, errors.New("WEBHOOK_SECRET_KEY_PREVIOUS must be 32 random bytes in standard base64, the value WEBHOOK_SECRET_KEY had before it was rotated")
	case previous.IsSet() && !current.IsSet():
		return Webhooks{}, errors.New("WEBHOOK_SECRET_KEY_PREVIOUS is set without WEBHOOK_SECRET_KEY")
	}
	return Webhooks{SecretKey: current, PreviousKey: previous}, nil
}

func webhookKey(name string) (Secret, bool) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return Secret{}, true
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(key) != WebhookSecretKeyBytes {
		return Secret{}, false
	}
	return NewSecret(string(key)), true
}
