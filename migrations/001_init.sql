CREATE TABLE IF NOT EXISTS devices (
  id UUID PRIMARY KEY,
  hostname VARCHAR(255) NOT NULL,
  platform VARCHAR(16) NOT NULL CHECK (platform IN ('windows','macos','linux')),
  os_version VARCHAR(100) NOT NULL,
  owner VARCHAR(255) NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
  last_sync_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT devices_last_sync_not_future CHECK (last_sync_at IS NULL OR last_sync_at <= updated_at + interval '1 minute')
);
CREATE INDEX IF NOT EXISTS devices_platform_status_idx ON devices(platform,status);
CREATE INDEX IF NOT EXISTS devices_last_sync_idx ON devices(last_sync_at) WHERE status='active';
CREATE INDEX IF NOT EXISTS devices_created_id_idx ON devices(created_at DESC,id);

