-- Step 1 of migrate_db.sh: the restored tables of the old server are put aside in the
-- schema "old", so that this branch's tables can be created where they were.

SET client_min_messages = warning;

CREATE SCHEMA old;

-- the search triggers are created again with the new tables
DROP FUNCTION IF EXISTS public.sync_rides_to_search_replica() CASCADE;
DROP FUNCTION IF EXISTS public.sync_delete_rides_to_search_replica() CASCADE;

DO $$
DECLARE
    t text;
BEGIN
    FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' LOOP
        EXECUTE format('ALTER TABLE public.%I SET SCHEMA old', t);
    END LOOP;
END $$;
