INSERT INTO meetings (id, agency_id, title, starts_at, status, source_url, source_id)
SELECT '11111111-1111-4111-8111-111111111111', id, 'Verify Seed Board Meeting', now() + interval '7 days', 'scheduled', 'https://www.metro.net/about/board/', 'verify-seed-upcoming'
FROM agencies WHERE slug = 'la-metro'
ON CONFLICT (id) DO NOTHING;

INSERT INTO meetings (id, agency_id, title, starts_at, status, source_url, source_id)
SELECT '22222222-2222-4222-8222-222222222222', id, 'Verify Seed Past Committee Meeting', now() - interval '7 days', 'held', 'https://www.metro.net/about/board/', 'verify-seed-past'
FROM agencies WHERE slug = 'la-metro'
ON CONFLICT (id) DO NOTHING;

INSERT INTO agenda_versions (id, meeting_id, version, source_url, extracted_text, content_hash, summary)
VALUES (
    '33333333-3333-4333-8333-333333333333',
    '11111111-1111-4111-8111-111111111111',
    1,
    'https://www.metro.net/about/board/verify-seed-agenda.pdf',
    'Item 1. Fare capping pilot. Item 2. Bus lane enforcement.',
    repeat('a', 64),
    'Verify seed summary: the board will vote on a fare capping pilot and bus lane enforcement.'
)
ON CONFLICT (meeting_id, version) DO NOTHING;

INSERT INTO meeting_events (type, meeting_id, payload)
SELECT 'agenda_published', '11111111-1111-4111-8111-111111111111', '{"agenda_version_id": "33333333-3333-4333-8333-333333333333"}'::jsonb
WHERE NOT EXISTS (
    SELECT 1 FROM meeting_events
    WHERE meeting_id = '11111111-1111-4111-8111-111111111111' AND type = 'agenda_published'
);

INSERT INTO users (id, workos_user_id, email)
VALUES ('44444444-4444-4444-8444-444444444444', 'user_verify_seed', 'verify-seed@example.com')
ON CONFLICT (id) DO NOTHING;
