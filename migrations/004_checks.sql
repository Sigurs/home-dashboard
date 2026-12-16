-- 004_checks.sql: status checks become database-backed (owner request:
-- "no more yaml need for this"). The checks table holds the check
-- definitions; check_results keeps referencing them by name, so history
-- survives untouched. name UNIQUE is the identity the config seeding keys
-- on; position carries the manual drag order, the same column the links
-- and todos tables use. interval/timeout stay text ("30s"), matching the
-- YAML and config.Check strings.

CREATE TABLE checks (
	id bigserial PRIMARY KEY,
	name text NOT NULL UNIQUE,
	type text NOT NULL CHECK (type IN ('http', 'tcp', 'ssh')),
	target text NOT NULL,
	grp text NOT NULL DEFAULT '',
	interval text NOT NULL DEFAULT '30s',
	timeout text NOT NULL DEFAULT '5s',
	expect_status int NOT NULL DEFAULT 0,
	tls_skip_verify bool NOT NULL DEFAULT false,
	private bool NOT NULL DEFAULT false,
	position int NOT NULL DEFAULT 0
);