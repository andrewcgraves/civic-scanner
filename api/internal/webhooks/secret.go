package webhooks

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const (
	SecretPrefix      = "whsec_"
	secretBytes       = 32
	sealVersion  byte = 1
	sealContext       = "civic-scanner webhook subscription secret"
)

var (
	ErrNotConfigured = errors.New("webhook secrets are not configured")
	ErrUnreadable    = errors.New("the stored webhook secret cannot be opened")
)

func NewSecret() config.Secret {
	b := make([]byte, secretBytes)
	_, _ = rand.Read(b)
	return config.NewSecret(SecretPrefix + base64.StdEncoding.EncodeToString(b))
}

type Sealer struct {
	current  cipher.AEAD
	previous cipher.AEAD
}

func NewSealer(current, previous config.Secret) (*Sealer, error) {
	s := &Sealer{}
	var err error
	if s.current, err = newAEAD(current); err != nil {
		return nil, err
	}
	if previous.IsSet() {
		if s.previous, err = newAEAD(previous); err != nil {
			return nil, fmt.Errorf("previous %w", err)
		}
	}
	return s, nil
}

func newAEAD(key config.Secret) (cipher.AEAD, error) {
	if len(key.Reveal()) != config.WebhookSecretKeyBytes {
		return nil, fmt.Errorf("webhook secret key: want %d bytes: %w", config.WebhookSecretKeyBytes, ErrNotConfigured)
	}
	block, err := aes.NewCipher([]byte(key.Reveal()))
	if err != nil {
		return nil, fmt.Errorf("webhook secret key: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("webhook secret key: %w", err)
	}
	return aead, nil
}

func (s *Sealer) Configured() bool { return s != nil && s.current != nil }

func (s *Sealer) Seal(subscriptionID store.WebhookSubscriptionID, secret config.Secret) ([]byte, error) {
	if !s.Configured() {
		return nil, ErrNotConfigured
	}
	nonce := make([]byte, s.current.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("webhook secret nonce: %w", err)
	}
	header := append([]byte{sealVersion}, nonce...)
	return s.current.Seal(header, nonce, []byte(secret.Reveal()), additionalData(subscriptionID)), nil
}

func (s *Sealer) Open(subscriptionID store.WebhookSubscriptionID, sealed []byte) (config.Secret, error) {
	if !s.Configured() {
		return config.Secret{}, ErrNotConfigured
	}
	secret, err := open(s.current, subscriptionID, sealed)
	if err != nil && s.previous != nil {
		return open(s.previous, subscriptionID, sealed)
	}
	return secret, err
}

func (s *Sealer) Reseal(subscriptionID store.WebhookSubscriptionID, sealed []byte) ([]byte, bool, error) {
	if !s.Configured() {
		return nil, false, ErrNotConfigured
	}
	if _, err := open(s.current, subscriptionID, sealed); err == nil {
		return sealed, false, nil
	}
	if s.previous == nil {
		return nil, false, ErrUnreadable
	}
	secret, err := open(s.previous, subscriptionID, sealed)
	if err != nil {
		return nil, false, err
	}
	resealed, err := s.Seal(subscriptionID, secret)
	if err != nil {
		return nil, false, err
	}
	return resealed, true, nil
}

func open(aead cipher.AEAD, subscriptionID store.WebhookSubscriptionID, sealed []byte) (config.Secret, error) {
	size := aead.NonceSize()
	if len(sealed) < 1+size+aead.Overhead() || sealed[0] != sealVersion {
		return config.Secret{}, ErrUnreadable
	}
	plain, err := aead.Open(nil, sealed[1:1+size], sealed[1+size:], additionalData(subscriptionID))
	if err != nil {
		return config.Secret{}, ErrUnreadable
	}
	return config.NewSecret(string(plain)), nil
}

func additionalData(subscriptionID store.WebhookSubscriptionID) []byte {
	return append([]byte(sealContext), subscriptionID.UUID[:]...)
}
