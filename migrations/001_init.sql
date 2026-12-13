-- 001_init.sql: the full initial schema (PLAN.md §5).
-- schema_migrations is created by the migration runner, not here.

CREATE TABLE shortlinks (
	id bigserial PRIMARY KEY,
	title text NOT NULL,
	url text NOT NULL,
	icon_url text,
	position int NOT NULL
);

CREATE TABLE bookmark_groups (
	id bigserial PRIMARY KEY,
	name text NOT NULL,
	position int NOT NULL
);

CREATE TABLE bookmarks (
	id bigserial PRIMARY KEY,
	group_id bigint NOT NULL REFERENCES bookmark_groups (id) ON DELETE CASCADE,
	title text NOT NULL,
	url text NOT NULL,
	description text,
	icon_url text,
	position int NOT NULL
);

CREATE TABLE check_results (
	check_name text NOT NULL,
	checked_at timestamptz NOT NULL,
	ok bool,
	latency_ms int,
	detail text,
	cert_expires_at timestamptz,
	PRIMARY KEY (check_name, checked_at)
);

CREATE TABLE wan_samples (
	sampled_at timestamptz PRIMARY KEY,
	rx_bps bigint,
	tx_bps bigint
);

CREATE TABLE electricity_prices (
	starts_at timestamptz PRIMARY KEY,
	price_eur_mwh_novat numeric NOT NULL
);

CREATE TABLE devices (
	mac text PRIMARY KEY,
	hostname text,
	first_seen timestamptz,
	last_seen timestamptz,
	acknowledged bool DEFAULT false
);