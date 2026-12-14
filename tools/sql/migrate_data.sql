-- Step 3 of migrate_db.sh: the old data goes into the new tables. The old tables are
-- in the schema "old", the new ones in "public" without their indexes yet.

SET search_path = public;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- every table both servers have, column by column under the same name
DO $$
DECLARE
    t text;
    c record;
    targets text;
    sources text;
BEGIN
    FOR t IN
        SELECT tablename FROM pg_tables
        WHERE schemaname = 'old'
          -- the accounts are handled below, ride_searches is rebuilt from rides
          AND tablename NOT IN ('drivers', 'admins', 'del_drivers', 'ride_searches')
    LOOP
        -- a table this branch knows nothing about is kept as it is
        IF to_regclass(format('public.%I', t)) IS NULL THEN
            EXECUTE format('ALTER TABLE old.%I SET SCHEMA public', t);
            CONTINUE;
        END IF;

        targets := NULL;
        sources := NULL;
        FOR c IN
            SELECT a.attname AS name, format_type(a.atttypid, a.atttypmod) AS type,
                   EXISTS (SELECT 1 FROM pg_attribute n
                           WHERE n.attrelid = format('public.%I', t)::regclass
                             AND n.attname = a.attname AND NOT n.attisdropped) AS in_new
            FROM pg_attribute a
            WHERE a.attrelid = format('old.%I', t)::regclass AND a.attnum > 0 AND NOT a.attisdropped
            ORDER BY a.attnum
        LOOP
            -- a column this branch no longer uses is kept, so nothing is lost
            IF NOT c.in_new THEN
                EXECUTE format('ALTER TABLE public.%I ADD COLUMN %I %s', t, c.name, c.type);
            END IF;

            targets := concat_ws(', ', targets, quote_ident(c.name));
            -- user_type was 1 for a driver and 2 for a passenger, now it is the role name
            IF c.name = 'user_type' AND c.type IN ('integer', 'bigint', 'smallint') THEN
                sources := concat_ws(', ', sources,
                    'CASE user_type WHEN 1 THEN ''driver'' WHEN 2 THEN ''passenger'' ELSE '''' END');
            ELSE
                sources := concat_ws(', ', sources, quote_ident(c.name));
            END IF;
        END LOOP;

        EXECUTE format('INSERT INTO public.%I (%s) SELECT %s FROM old.%I', t, targets, sources, t);
    END LOOP;
END $$;

-- a driver becomes a user keeping their id, so every driver_id still points at them,
-- with a driver role and a driver profile
INSERT INTO users (id, mobile, name, gender, password, status, update_by, created_at, updated_at)
SELECT id, driver_mobile, driver_name, '', password, status, update_by, created_at, updated_at
FROM old.drivers;

INSERT INTO user_roles (id, user_id, role, status, update_by, created_at, updated_at)
SELECT gen_random_uuid()::text, id, 'driver', status, update_by, created_at, updated_at
FROM old.drivers;

INSERT INTO driver_profiles (user_id, pin, rating, number_of_votes, created_at, updated_at)
SELECT id, pin, rating, number_of_votes, created_at, updated_at
FROM old.drivers;

-- an admin has no mobile number, they are known by their username
DO $$
BEGIN
    IF to_regclass('old.admins') IS NULL THEN
        RETURN;
    END IF;

    INSERT INTO users (id, mobile, name, gender, password, status, created_at, updated_at)
    SELECT id, NULL, username, '', password, 'active', created_at, updated_at
    FROM old.admins;

    INSERT INTO user_roles (id, user_id, role, status, created_at, updated_at)
    SELECT gen_random_uuid()::text, id, 'admin', 'active', created_at, updated_at
    FROM old.admins;

    INSERT INTO admin_profiles (user_id, username, created_at, updated_at)
    SELECT id, username, created_at, updated_at
    FROM old.admins;
END $$;

-- the archive of deleted accounts
DO $$
BEGIN
    IF to_regclass('old.del_drivers') IS NULL THEN
        RETURN;
    END IF;

    INSERT INTO del_users (id, mobile, name, gender, password, status, roles, deleted_by, created_at, updated_at)
    SELECT id, driver_mobile, driver_name, '', password, status, 'driver', update_by, created_at, updated_at
    FROM old.del_drivers;
END $$;

INSERT INTO ride_searches (ride_id, start_location, end_location, route_points, start_datetime, available_seats, is_active)
SELECT id, start_location, end_location, route_points, start_datetime, number_of_seats - seats_taken, is_active
FROM rides
WHERE is_active;

-- the old account tables are kept under another name, to look at
DO $$
DECLARE
    t text;
    f record;
BEGIN
    FOREACH t IN ARRAY ARRAY['drivers', 'admins', 'del_drivers'] LOOP
        IF to_regclass('old.' || t) IS NULL THEN
            CONTINUE;
        END IF;

        FOR f IN SELECT conname FROM pg_constraint
                 WHERE conrelid = ('old.' || t)::regclass AND contype = 'f' LOOP
            EXECUTE format('ALTER TABLE old.%I DROP CONSTRAINT %I', t, f.conname);
        END LOOP;

        EXECUTE format('ALTER TABLE old.%I SET SCHEMA public', t);
        EXECUTE format('ALTER TABLE public.%I RENAME TO %I', t, 'legacy_' || t);
    END LOOP;
END $$;

-- what is left in "old" has been copied
DROP SCHEMA old CASCADE;
