INSERT INTO devices(id,hostname,platform,os_version,owner,last_sync_at,created_at,updated_at) VALUES
('10000000-0000-4000-8000-000000000001','sales-win-01','windows','11 24H2','alice@example.test',now()-interval '5 minutes',now(),now()),
('10000000-0000-4000-8000-000000000002','sales-win-02','windows','11 23H2','bob@example.test',now()-interval '2 hours',now(),now()),
('10000000-0000-4000-8000-000000000003','design-mac-01','macos','15.3','cara@example.test',now()-interval '1 day',now(),now()),
('10000000-0000-4000-8000-000000000004','eng-linux-01','linux','24.04','dan@example.test',now()-interval '7 days',now(),now()),
('10000000-0000-4000-8000-000000000005','old-win-01','windows','10 22H2','erin@example.test',now()-interval '90 days',now(),now()),
('10000000-0000-4000-8000-000000000006','old-mac-01','macos','14.7','finn@example.test',now()-interval '75 days',now(),now()),
('10000000-0000-4000-8000-000000000007','old-linux-01','linux','22.04','gia@example.test',now()-interval '120 days',now(),now()),
('10000000-0000-4000-8000-000000000008','never-win-01','windows','11 24H2','hari@example.test',NULL,now(),now()),
('10000000-0000-4000-8000-000000000009','never-mac-01','macos','15.3','ivy@example.test',NULL,now(),now()),
('10000000-0000-4000-8000-000000000010','never-linux-01','linux','24.04','jo@example.test',NULL,now(),now()),
('10000000-0000-4000-8000-000000000011','finance-win-01','windows','11 24H2','kim@example.test',now()-interval '12 hours',now(),now()),
('10000000-0000-4000-8000-000000000012','ops-linux-01','linux','24.04','lee@example.test',now()-interval '3 days',now(),now())
ON CONFLICT(id) DO NOTHING;

