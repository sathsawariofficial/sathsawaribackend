-- =============================================================================
-- Moving drivers, passengers and admins onto one users table
-- =============================================================================
--
-- The server runs this for you. `migrateIdentityToUsers` in
-- pkgs/database/postgress/bootstrap.go is the same steps in the same order, inside
-- one transaction, and it runs on the first boot after this change. This file is
-- here so the migration can be read, reviewed and if you prefer run by hand against
-- a copy of production before the new build ever points at it.
--
-- It is safe to run twice. The last thing it does is rename the old tables out of
-- the way, so a second run finds nothing to do.
--
-- WHAT IT DOES
--
--   drivers     -> users + user_roles('driver')    + driver_profiles(pin, rating)
--   passengers  -> users + user_roles('passenger') + passenger_profiles
--   admins      -> users + user_roles('admin')     + admin_profiles(username)
--
-- Ids are preserved. That is the whole trick: rides.driver_id, vehicles.driver_id,
-- shift_passengers.passenger_id and every other reference keeps pointing at the same
-- person without being touched.
--
-- THE ONE CASE THAT CANNOT KEEP BOTH IDS
--
-- A mobile number registered as a driver AND, separately, as a passenger is one
-- person with two rows, and has to become one user. The driver's id wins, because
-- far more rows hang off it, and every passenger_id column in the database is
-- rewritten from the passenger's old id to it. Where the two rows disagree the
-- driver's name and password win, and the passenger's gender fills in what the
-- driver row never stored.
--
-- Run this first to see how many people that affects:
--
--   SELECT d.id AS driver_id, p.id AS passenger_id, d.driver_mobile
--   FROM drivers d JOIN passengers p ON p.passenger_mobile = d.driver_mobile;
--
-- BEFORE YOU START: take a backup. The renames at the end are reversible, the
-- passenger id rewrite is not.
-- =============================================================================

BEGIN;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- -----------------------------------------------------------------------------
-- 0. The tables the new design needs. AutoMigrate creates these on boot; they are
--    spelled out here so this file can be run on its own.
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS users (
    id         TEXT PRIMARY KEY,
    mobile     TEXT UNIQUE,              -- nullable: an admin signs in by username
    name       TEXT NOT NULL,
    gender     TEXT,
    password   TEXT NOT NULL,
    status     TEXT NOT NULL,
    update_by  TEXT,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS user_roles (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    role       TEXT NOT NULL,
    status     TEXT NOT NULL,
    update_by  TEXT,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ,
    CONSTRAINT idx_user_roles_user_role UNIQUE (user_id, role)
);

CREATE TABLE IF NOT EXISTS driver_profiles (
    user_id         TEXT PRIMARY KEY,
    pin             TEXT,
    rating          TEXT,
    number_of_votes TEXT,
    created_at      TIMESTAMPTZ,
    updated_at      TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS passenger_profiles (
    user_id    TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS admin_profiles (
    user_id    TEXT PRIMARY KEY,
    username   TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS del_users (
    id         TEXT PRIMARY KEY,
    mobile     TEXT,
    name       TEXT,
    gender     TEXT,
    password   TEXT,
    status     TEXT,
    roles      TEXT,
    deleted_by TEXT,
    created_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_users_status ON users (status);
CREATE INDEX IF NOT EXISTS idx_user_roles_role ON user_roles (role);
CREATE INDEX IF NOT EXISTS idx_user_roles_status ON user_roles (status);

-- -----------------------------------------------------------------------------
-- 1. user_type stops being a number and becomes the role name. Do this before the
--    new build touches the column, or AutoMigrate turns 1 and 2 into the strings
--    "1" and "2" and the names are lost.
-- -----------------------------------------------------------------------------
DO $$
DECLARE target RECORD;
BEGIN
    FOR target IN
        SELECT table_name FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND column_name = 'user_type'
          AND data_type IN ('integer', 'bigint', 'smallint')
    LOOP
        EXECUTE format(
            'ALTER TABLE %I ALTER COLUMN user_type TYPE TEXT USING (
                 CASE user_type WHEN 1 THEN ''driver'' WHEN 2 THEN ''passenger'' ELSE '''' END)',
            target.table_name);
    END LOOP;
END $$;

-- -----------------------------------------------------------------------------
-- 2. Drivers. Id preserved, pin and rating into the profile only drivers have.
-- -----------------------------------------------------------------------------
INSERT INTO users (id, mobile, name, gender, password, status, update_by, created_at, updated_at)
SELECT id, driver_mobile, driver_name, '', password, status, update_by, created_at, updated_at
FROM drivers
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_roles (id, user_id, role, status, update_by, created_at, updated_at)
SELECT gen_random_uuid()::text, id, 'driver', status, update_by, created_at, updated_at
FROM drivers
ON CONFLICT (user_id, role) DO NOTHING;

INSERT INTO driver_profiles (user_id, pin, rating, number_of_votes, created_at, updated_at)
SELECT id, pin, rating, number_of_votes, created_at, updated_at
FROM drivers
ON CONFLICT (user_id) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 3. Passengers. The numbers that are already here as drivers are merged onto the
--    account that exists, everybody else keeps their own id.
-- -----------------------------------------------------------------------------
CREATE TEMPORARY TABLE merged_passengers ON COMMIT DROP AS
SELECT p.id AS old_id, u.id AS user_id, p.gender
FROM passengers p
JOIN users u ON u.mobile = p.passenger_mobile AND u.id <> p.id;

-- every passenger_id column in the database, found in the catalogue so a table
-- added later is caught too
DO $$
DECLARE target RECORD;
BEGIN
    FOR target IN
        SELECT table_name FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND column_name = 'passenger_id'
          AND table_name NOT IN ('passengers', 'del_passengers')
    LOOP
        EXECUTE format(
            'UPDATE %I target SET passenger_id = merged.user_id
             FROM merged_passengers merged WHERE target.passenger_id = merged.old_id',
            target.table_name);
    END LOOP;
END $$;

-- notifications are addressed by user_id with the role beside it
UPDATE notification_requests target SET user_id = merged.user_id
FROM merged_passengers merged
WHERE target.user_id = merged.old_id AND target.user_type = 'passenger';

-- a merged person keeps the driver's name and password, and finally gets the gender
-- that passenger registration asked for and driver registration threw away
UPDATE users SET gender = merged.gender, updated_at = NOW()
FROM merged_passengers merged
WHERE users.id = merged.user_id AND users.gender = '';

INSERT INTO users (id, mobile, name, gender, password, status, update_by, created_at, updated_at)
SELECT p.id, p.passenger_mobile, p.passenger_name, p.gender, p.password, p.status, p.update_by, p.created_at, p.updated_at
FROM passengers p
WHERE NOT EXISTS (SELECT 1 FROM merged_passengers m WHERE m.old_id = p.id)
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_roles (id, user_id, role, status, update_by, created_at, updated_at)
SELECT gen_random_uuid()::text, COALESCE(m.user_id, p.id), 'passenger', p.status, p.update_by, p.created_at, p.updated_at
FROM passengers p
LEFT JOIN merged_passengers m ON m.old_id = p.id
ON CONFLICT (user_id, role) DO NOTHING;

INSERT INTO passenger_profiles (user_id, created_at, updated_at)
SELECT COALESCE(m.user_id, p.id), p.created_at, p.updated_at
FROM passengers p
LEFT JOIN merged_passengers m ON m.old_id = p.id
ON CONFLICT (user_id) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 4. Admins. No mobile number, known by the username their profile keeps.
-- -----------------------------------------------------------------------------
INSERT INTO users (id, mobile, name, gender, password, status, created_at, updated_at)
SELECT id, NULL, username, '', password, 'active', created_at, updated_at
FROM admins
ON CONFLICT (id) DO NOTHING;

INSERT INTO user_roles (id, user_id, role, status, created_at, updated_at)
SELECT gen_random_uuid()::text, id, 'admin', 'active', created_at, updated_at
FROM admins
ON CONFLICT (user_id, role) DO NOTHING;

INSERT INTO admin_profiles (user_id, username, created_at, updated_at)
SELECT id, username, created_at, updated_at
FROM admins
ON CONFLICT (user_id) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 5. The archives of accounts that were already deleted, so history survives.
-- -----------------------------------------------------------------------------
INSERT INTO del_users (id, mobile, name, gender, password, status, roles, deleted_by, created_at, updated_at)
SELECT id, driver_mobile, driver_name, '', password, status, 'driver', update_by, created_at, updated_at
FROM del_drivers
ON CONFLICT (id) DO NOTHING;

INSERT INTO del_users (id, mobile, name, gender, password, status, roles, deleted_by, created_at, updated_at)
SELECT id, passenger_mobile, passenger_name, gender, password, status, 'passenger', update_by, created_at, updated_at
FROM del_passengers
ON CONFLICT (id) DO NOTHING;

-- -----------------------------------------------------------------------------
-- 6. The old design's foreign keys still point at the old tables. Renaming a table
--    takes its constraints with it, so vehicles would stay tied to a table nothing
--    writes to and every new vehicle would be refused. They go first.
-- -----------------------------------------------------------------------------
DO $$
DECLARE stale RECORD;
BEGIN
    FOR stale IN
        SELECT rel.relname AS table_name, con.conname AS constraint_name
        FROM pg_constraint con
        JOIN pg_class rel ON rel.oid = con.conrelid
        JOIN pg_class ref ON ref.oid = con.confrelid
        WHERE con.contype = 'f'
          AND ref.relname IN ('drivers', 'passengers', 'admins', 'del_drivers', 'del_passengers')
    LOOP
        EXECUTE format('ALTER TABLE %I DROP CONSTRAINT IF EXISTS %I', stale.table_name, stale.constraint_name);
    END LOOP;
END $$;

-- -----------------------------------------------------------------------------
-- 7. Nothing reads the old tables from here on. They are kept under another name so
--    the data is still there to look at, and so a second run knows it is done.
--    Once you are satisfied, dropping them is a separate, deliberate step.
-- -----------------------------------------------------------------------------
ALTER TABLE IF EXISTS drivers        RENAME TO legacy_drivers;
ALTER TABLE IF EXISTS passengers     RENAME TO legacy_passengers;
ALTER TABLE IF EXISTS admins         RENAME TO legacy_admins;
ALTER TABLE IF EXISTS del_drivers    RENAME TO legacy_del_drivers;
ALTER TABLE IF EXISTS del_passengers RENAME TO legacy_del_passengers;

COMMIT;

-- =============================================================================
-- Checks worth running afterwards
-- =============================================================================
--
-- Every old row arrived, and the difference is exactly the people who were both:
--   SELECT (SELECT COUNT(*) FROM legacy_drivers)    AS drivers,
--          (SELECT COUNT(*) FROM legacy_passengers) AS passengers,
--          (SELECT COUNT(*) FROM legacy_admins)     AS admins,
--          (SELECT COUNT(*) FROM users)             AS users,
--          (SELECT COUNT(*) FROM user_roles)        AS roles;
--
-- The people who now wear more than one hat:
--   SELECT u.mobile, u.name, array_agg(r.role ORDER BY r.role)
--   FROM users u JOIN user_roles r ON r.user_id = u.id
--   GROUP BY u.id, u.mobile, u.name HAVING COUNT(*) > 1;
--
-- Nothing points at a person who is not there any more:
--   SELECT COUNT(*) FROM rides            WHERE driver_id    NOT IN (SELECT id FROM users);
--   SELECT COUNT(*) FROM vehicles         WHERE driver_id    NOT IN (SELECT id FROM users);
--   SELECT COUNT(*) FROM shift_passengers WHERE passenger_id NOT IN (SELECT id FROM users);
--
-- Every driver kept their pin and rating:
--   SELECT COUNT(*) FROM legacy_drivers d
--   JOIN driver_profiles p ON p.user_id = d.id
--   WHERE p.pin IS DISTINCT FROM d.pin OR p.rating IS DISTINCT FROM d.rating;
-- =============================================================================
