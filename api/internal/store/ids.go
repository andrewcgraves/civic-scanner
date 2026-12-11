package store

import "github.com/google/uuid"

type UserID struct{ uuid.UUID }

type WebhookSubscriptionID struct{ uuid.UUID }

type EventID struct{ uuid.UUID }
