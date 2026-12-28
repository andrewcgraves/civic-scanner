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

INSERT INTO meetings (id, agency_id, title, starts_at, status, source_url, source_id, cancelled_at)
SELECT '66666666-6666-4666-8666-666666666666', id, 'Verify Seed Cancelled Workshop', now() + interval '3 days', 'cancelled', 'https://www.metro.net/about/board/', 'verify-seed-cancelled', now() - interval '2 days'
FROM agencies WHERE slug = 'la-metro'
ON CONFLICT (id) DO NOTHING;

INSERT INTO agenda_versions (meeting_id, version, source_url, extracted_text, content_hash, summary, change_note, created_at)
VALUES
    ('66666666-6666-4666-8666-666666666666', 1, 'https://www.metro.net/about/board/verify-seed-workshop.pdf',
        'Item 1. Budget workshop.', repeat('d', 64), 'Verify seed summary: a workshop on next year''s budget.', NULL, now() - interval '6 days'),
    ('22222222-2222-4222-8222-222222222222', 1, 'https://www.metro.net/about/board/verify-seed-committee-v1.pdf',
        'Item 1. Fare capping pilot.', repeat('b', 64), 'Verify seed summary: the committee will consider a fare capping pilot.', NULL, now() - interval '12 days'),
    ('22222222-2222-4222-8222-222222222222', 2, 'https://www.metro.net/about/board/verify-seed-committee-v2.pdf',
        'Item 1. Fare capping pilot. Item 2. Bus lane enforcement.', repeat('c', 64),
        'Verify seed summary: the committee will consider a fare capping pilot and bus lane enforcement.',
        'Verify seed change note: item 2, bus lane enforcement, was added.', now() - interval '9 days')
ON CONFLICT (meeting_id, version) DO NOTHING;

INSERT INTO recordings (id, meeting_id, source_url, created_at)
VALUES (
    '55555555-5555-4555-8555-555555555555',
    '22222222-2222-4222-8222-222222222222',
    'https://metro.granicus.com/player/clip/verify-seed',
    now() - interval '6 days 20 hours'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO meetings (id, agency_id, title, starts_at, status, source_url, source_id)
SELECT '77777777-7777-4777-8777-777777777777', id, 'Verify Seed Blocked Recording Meeting', now() - interval '14 days', 'held', 'https://www.metro.net/about/board/', 'verify-seed-blocked'
FROM agencies WHERE slug = 'la-metro'
ON CONFLICT (id) DO NOTHING;

INSERT INTO recordings (id, meeting_id, source_url, created_at, download_attempts, download_failure, download_failed_at, download_retry_after)
VALUES (
    '88888888-8888-4888-8888-888888888888',
    '77777777-7777-4777-8777-777777777777',
    'https://www.youtube.com/watch?v=verify-seed-made-up-video',
    now() - interval '13 days',
    2,
    'refused',
    now() - interval '6 days',
    now() + interval '1 day'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO transcripts (recording_id, full_text, segments, summary, created_at)
SELECT
    '55555555-5555-4555-8555-555555555555',
    string_agg(spoken.text, ' ' ORDER BY spoken.minute),
    jsonb_agg(
        jsonb_build_object('start_ms', spoken.minute * 60000, 'end_ms', spoken.minute * 60000 + 45000, 'text', spoken.text)
        ORDER BY spoken.minute
    ),
    'Verify seed transcript summary: the committee approved the fare capping pilot and continued bus lane enforcement.',
    now() - interval '6 days'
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
