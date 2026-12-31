-- +goose Up
INSERT INTO agencies (slug, name, status, website) VALUES
    ('lossan', 'LOSSAN Rail Corridor Agency', 'live', 'http://lossan.org')
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    status = EXCLUDED.status,
    website = EXCLUDED.website;

INSERT INTO agency_websites (agency_id, site_key)
SELECT id, 'lossan.org' FROM agencies WHERE slug = 'lossan'
ON CONFLICT DO NOTHING;

-- +goose Down
UPDATE agencies SET status = 'pending' WHERE slug = 'lossan';
