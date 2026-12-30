-- +goose Up
INSERT INTO agencies (slug, name, status, website) VALUES
    ('sandag', 'San Diego Association of Governments', 'live', 'https://www.sandag.org')
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    status = EXCLUDED.status,
    website = EXCLUDED.website;

INSERT INTO agency_websites (agency_id, site_key)
SELECT id, 'sandag.org' FROM agencies WHERE slug = 'sandag'
ON CONFLICT DO NOTHING;

-- +goose Down
UPDATE agencies SET status = 'pending' WHERE slug = 'sandag';
