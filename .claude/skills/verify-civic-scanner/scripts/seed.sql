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

INSERT INTO recordings (id, meeting_id, source_url)
VALUES (
    '55555555-5555-4555-8555-555555555555',
    '22222222-2222-4222-8222-222222222222',
    'https://metro.granicus.com/player/clip/verify-seed'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO transcripts (recording_id, full_text, segments, summary)
SELECT
    '55555555-5555-4555-8555-555555555555',
    string_agg(spoken.text, ' ' ORDER BY spoken.minute),
    jsonb_agg(
        jsonb_build_object('start_ms', spoken.minute * 60000, 'end_ms', spoken.minute * 60000 + 45000, 'text', spoken.text)
        ORDER BY spoken.minute
    ),
    'Verify seed transcript summary: the committee approved the fare capping pilot and continued bus lane enforcement.'
FROM (
    SELECT minute, format('Verify seed transcript at minute %s. The committee discussed the fare capping pilot, bus lane enforcement and public comment on the items before it.', minute) AS text
    FROM generate_series(0, 149) AS minute
) AS spoken
ON CONFLICT (recording_id) DO NOTHING;

INSERT INTO meeting_events (type, meeting_id, payload)
SELECT 'agenda_published', '11111111-1111-4111-8111-111111111111', '{"agenda_version_id": "33333333-3333-4333-8333-333333333333"}'::jsonb
WHERE NOT EXISTS (
    SELECT 1 FROM meeting_events
    WHERE meeting_id = '11111111-1111-4111-8111-111111111111' AND type = 'agenda_published'
);

INSERT INTO users (id, workos_user_id, email)
VALUES ('44444444-4444-4444-8444-444444444444', 'user_verify_seed', 'verify-seed@example.com')
ON CONFLICT (id) DO NOTHING;
