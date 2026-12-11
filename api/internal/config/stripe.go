package config

import (
	"errors"
	"net/url"
	"os"
	"strings"
	"unicode"
)

type Stripe struct {
	SecretKey     Secret
	PriceID       string
	WebhookSecret Secret
}

func (s Stripe) Configured() bool { return s.SecretKey.IsSet() }

func (s Stripe) WebhookConfigured() bool { return s.WebhookSecret.IsSet() }

func (s Stripe) LiveMode() bool { return strings.Contains(s.SecretKey.Reveal(), "_live_") }

func (s Stripe) Mode() string {
	if s.LiveMode() {
		return "live"
	}
	return "test"
}

func loadStripe(publicWebURL string) (Stripe, error) {
	key := strings.TrimSpace(os.Getenv("STRIPE_SECRET_KEY"))
	price := strings.TrimSpace(os.Getenv("STRIPE_PRICE_ID"))
	webhook := strings.TrimSpace(os.Getenv("STRIPE_WEBHOOK_SECRET"))
	if err := checkStripe(key, price, publicWebURL); err != nil {
		return Stripe{}, err
	}
	if err := checkStripeWebhook(webhook); err != nil {
		return Stripe{}, err
	}
	return Stripe{SecretKey: NewSecret(key), PriceID: price, WebhookSecret: NewSecret(webhook)}, nil
}

func checkStripeWebhook(secret string) error {
	if secret != "" && (!strings.HasPrefix(secret, "whsec_") || len(secret) <= len("whsec_") || hasSpace(secret)) {
		return errors.New("STRIPE_WEBHOOK_SECRET must be a webhook signing secret (whsec_...) without whitespace")
	}
	return nil
}

func checkStripe(key, price, publicWebURL string) error {
	switch {
	case key == "" && price == "":
		return nil
	case key == "":
		return errors.New("STRIPE_PRICE_ID is set without STRIPE_SECRET_KEY")
	case price == "":
		return errors.New("STRIPE_SECRET_KEY is set without STRIPE_PRICE_ID")
	case strings.HasPrefix(key, "pk_"):
		return errors.New("STRIPE_SECRET_KEY is a publishable key (pk_); use a secret (sk_) or restricted (rk_) key")
	case !strings.HasPrefix(key, "sk_") && !strings.HasPrefix(key, "rk_"), len(key) <= 3, hasSpace(key):
		return errors.New("STRIPE_SECRET_KEY must start with sk_ or rk_ and contain no whitespace")
	case !strings.HasPrefix(price, "price_") || len(price) <= len("price_") || hasSpace(price):
		return errors.New("STRIPE_PRICE_ID must be a Stripe price id (price_...) without whitespace")
	case publicWebURL == "":
		return errors.New("PUBLIC_WEB_URL is not set; the checkout and billing portal return links are built from it")
	case strings.Contains(key, "_live_") && !isHTTPS(publicWebURL):
		return errors.New("PUBLIC_WEB_URL must be an https URL when STRIPE_SECRET_KEY is a live key")
	}
	return nil
}

func hasSpace(s string) bool { return strings.IndexFunc(s, unicode.IsSpace) >= 0 }

func isHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https"
}
