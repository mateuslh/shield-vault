CREATE TABLE IF NOT EXISTS vaults (
 id text PRIMARY KEY, description text NOT NULL
);
CREATE TABLE IF NOT EXISTS secrets (
 vault text REFERENCES vaults ON DELETE RESTRICT, name text,
 kind text NOT NULL, payload bytea NOT NULL, published boolean NOT NULL,
 PRIMARY KEY(vault,name)
);
CREATE TABLE IF NOT EXISTS members (
 id text PRIMARY KEY, label text NOT NULL
);
CREATE TABLE IF NOT EXISTS tokens (
 digest bytea PRIMARY KEY, member text NOT NULL UNIQUE REFERENCES members ON DELETE CASCADE,
 expires timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS grants (
 member text REFERENCES members ON DELETE CASCADE, vault text, name text,
 PRIMARY KEY(member,vault,name),
 FOREIGN KEY(vault,name) REFERENCES secrets ON DELETE CASCADE
);
ALTER TABLE secrets ADD COLUMN IF NOT EXISTS field_names text[];
ALTER TABLE tokens ALTER COLUMN expires DROP NOT NULL;
CREATE TABLE IF NOT EXISTS sectors (
 id text PRIMARY KEY, label text NOT NULL
);
ALTER TABLE members ADD COLUMN IF NOT EXISTS sector text REFERENCES sectors ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS members_sector_idx ON members(sector) WHERE sector IS NOT NULL;
CREATE TABLE IF NOT EXISTS sector_grants (
 sector text REFERENCES sectors ON DELETE CASCADE, vault text, name text,
 PRIMARY KEY(sector,vault,name),
 FOREIGN KEY(vault,name) REFERENCES secrets ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS sector_grants_secret_idx ON sector_grants(vault,name);
CREATE TABLE IF NOT EXISTS member_sectors (
 member text REFERENCES members ON DELETE CASCADE,
 sector text REFERENCES sectors ON DELETE CASCADE,
 PRIMARY KEY(member,sector)
);
CREATE INDEX IF NOT EXISTS member_sectors_sector_idx ON member_sectors(sector,member);
CREATE TABLE IF NOT EXISTS browser_sessions (
 digest bytea PRIMARY KEY,
 credential_digest bytea NOT NULL,
 expires timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS browser_sessions_expires_idx ON browser_sessions(expires);
CREATE TABLE IF NOT EXISTS vault_member_grants (
 member text REFERENCES members ON DELETE CASCADE,
 vault text REFERENCES vaults ON DELETE CASCADE,
 PRIMARY KEY(member,vault)
);
CREATE INDEX IF NOT EXISTS vault_member_grants_vault_idx ON vault_member_grants(vault,member);
CREATE TABLE IF NOT EXISTS vault_sector_grants (
 sector text REFERENCES sectors ON DELETE CASCADE,
 vault text REFERENCES vaults ON DELETE CASCADE,
 PRIMARY KEY(sector,vault)
);
CREATE INDEX IF NOT EXISTS vault_sector_grants_vault_idx ON vault_sector_grants(vault,sector);
