-- 006_link_icons.sql: copies of the link icons, fetched by the server
-- (openspec change cached-link-icons). Only successful fetches are stored.

CREATE TABLE link_icons (
	source_url text PRIMARY KEY,     -- address the icon was fetched from
	hash text NOT NULL,              -- SHA-256 of data, hex
	content_type text NOT NULL,
	data bytea NOT NULL,
	fetched_at timestamptz NOT NULL  -- last successful fetch
);
