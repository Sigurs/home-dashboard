-- 002_device_address.sql: the new-devices panel (PLAN.md §6 MikroTik) shows
-- the address a device's DHCP lease currently holds; the §5 initial schema
-- has no such column.

ALTER TABLE devices ADD COLUMN address text;
