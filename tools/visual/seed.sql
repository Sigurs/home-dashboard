-- Mock data that mockapi cannot provide: links, todos, and 24 h of check
-- results and traffic. All times are relative to now().
SELECT setseed(0.7);  -- the same "random" values on every run

TRUNCATE shortlinks, bookmark_groups, bookmarks, todos, checks, check_results, wan_samples RESTART IDENTITY CASCADE;

INSERT INTO shortlinks (title, url, position) VALUES
	('Photos', 'https://photos.example.com', 0),
	('Media', 'https://media.example.com', 1),
	('Notes', 'https://notes.example.com', 2),
	('Git', 'https://git.example.com', 3),
	('Home Assistant', 'https://home.example.com', 4),
	('Grafana', 'https://grafana.example.com', 5);

INSERT INTO bookmark_groups (name, position) VALUES ('Homelab', 0), ('Reading', 1);
INSERT INTO bookmarks (group_id, title, url, description, position) VALUES
	(1, 'Router', 'https://router.example.com', 'Firewall, DHCP and wifi', 0),
	(1, 'NAS', 'https://nas.example.com', 'Files and backups', 1),
	(1, 'Printer', 'https://printer.example.com', 'Scan to the NAS', 2),
	(2, 'Go documentation', 'https://go.example.com', '', 0),
	(2, 'PostgreSQL manual', 'https://postgresql.example.com', '', 1);

INSERT INTO todos (title, due_date, priority, position) VALUES
	('Replace the UPS battery', current_date + 2, 'high', 0),
	('Test the backup restore', current_date + 9, 'medium', 1),
	('Label the patch panel', NULL, 'low', 2);

CREATE TEMP TABLE mock (position int, name text, grp text, ms int, cpu int, mem int, disk int, disk_name text);
INSERT INTO mock VALUES
	(0, 'NAS', 'Servers', 10, 12, 43, 81, '/data'),
	(1, 'Raspberry Pi', 'Servers', 29, 7, 38, 46, '/'),
	(2, 'Build server', 'Servers', 5, 64, 71, 58, '/'),
	(3, 'Photos', 'Services', 38, NULL, NULL, NULL, NULL),
	(4, 'Media', 'Services', 54, NULL, NULL, NULL, NULL),
	(5, 'Home Assistant', 'Services', 22, NULL, NULL, NULL, NULL),
	(6, 'Old printer', 'Services', 12, NULL, NULL, NULL, NULL);

-- The scheduler does not run a check with the interval 0s, so the results
-- below stay the latest ones.
INSERT INTO checks (name, type, target, grp, interval, position, snmp_enabled)
SELECT name, 'tcp', 'host.example.com:443', grp, '0s', position, cpu IS NOT NULL FROM mock;

-- One result every 5 minutes. The old printer is down, Media was for a while.
INSERT INTO check_results (check_name, checked_at, ok, latency_ms, detail, cpu_pct, mem_pct, disk_pct, disk_name, disk_detail)
SELECT name, now() - k * interval '298 s' - interval '5 s', ok,
	CASE WHEN ok THEN ms * (0.8 + 0.45 * random()) ELSE 5000 END,
	CASE WHEN ok THEN 'connected' ELSE 'timeout' END,
	cpu, mem, disk, disk_name, disk_name || ' ' || disk || '%'
FROM mock, generate_series(0, 287) AS k,
	LATERAL (SELECT NOT (name = 'Old printer' AND k < 9 OR name = 'Media' AND k IN (100, 101)) AS ok) AS state;

-- Traffic in bit/s with three peaks over the day; x runs from 0 to 1.
INSERT INTO wan_samples (sampled_at, rx_bps, tx_bps)
SELECT date_trunc('minute', now()) - k * interval '1 min',
	1e6 * (0.8 + 0.4 * random()) * (6 + 62 * exp(-(((x - 0.34) / 0.09) ^ 2)) + 40 * exp(-(((x - 0.69) / 0.07) ^ 2)) + 88 * exp(-(((x - 0.95) / 0.07) ^ 2))),
	1e6 * (0.8 + 0.4 * random()) * (2.5 + 10 * exp(-(((x - 0.5) / 0.04) ^ 2)) + 4 * exp(-(((x - 0.95) / 0.05) ^ 2)))
FROM generate_series(4, 1434, 5) AS k, LATERAL (SELECT 1 - k / 1435.0 AS x) AS t;
