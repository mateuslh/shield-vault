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
