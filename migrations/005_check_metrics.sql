-- 005_check_metrics.sql: optional SNMP metrics per status check (openspec
-- change snmp-host-metrics). snmp_enabled is the owner's on/off switch and
-- is off for every existing check; snmp_host is kept while the switch is
-- off. The metrics share the run's check_results row, so the 7-day
-- retention covers them; NULL means "not read" or "not reported".

ALTER TABLE checks
	ADD COLUMN snmp_enabled bool NOT NULL DEFAULT false,
	ADD COLUMN snmp_host text NOT NULL DEFAULT '';

ALTER TABLE check_results
	ADD COLUMN cpu_pct int,
	ADD COLUMN mem_pct int,
	ADD COLUMN disk_pct int,
	ADD COLUMN disk_name text,
	ADD COLUMN disk_detail text,
	ADD COLUMN metrics_error text;
