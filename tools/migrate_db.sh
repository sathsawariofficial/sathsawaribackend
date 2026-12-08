#!/usr/bin/env bash
# Copies the production database built by main into a NEW database and migrates the
# copy to this branch's schema. The source database is only ever read.
#
#   tools/migrate_db.sh --host localhost --port 5432 --user postgres \
#       --source rideshare --target rideshare_v2 --binary ./rideshare-new
#
# The password comes from PGPASSWORD, or is asked for. Use the same database user the
# server connects with, because that user ends up owning the new tables.
#
# --binary is this branch's server (go build -o rideshare-new .), or use --image NAME
# for a Docker image built from this branch. It is run with -migrate-only, so the
# migration is exactly the one the server would do, and nothing is served or sent.
#
# --live-ok allows copying while something is still connected to the source. Good for a
# rehearsal; for the real cutover stop the old server first, or whatever it writes
# after the copy starts is missing from the new database.

set -euo pipefail

HOST=localhost PORT=5432 DB_USER=postgres SOURCE="" TARGET="" BINARY="" IMAGE="" LIVE_OK=0

die()  { echo "ERROR: $*" >&2; exit 1; }
say()  { echo; echo "== $*"; }
usage() { sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'; exit "${1:-0}"; }

while [ $# -gt 0 ]; do
    case "$1" in
        --host)    HOST="${2:?}"; shift 2 ;;
        --port)    PORT="${2:?}"; shift 2 ;;
        --user)    DB_USER="${2:?}"; shift 2 ;;
        --source)  SOURCE="${2:?}"; shift 2 ;;
        --target)  TARGET="${2:?}"; shift 2 ;;
        --binary)  BINARY="${2:?}"; shift 2 ;;
        --image)   IMAGE="${2:?}"; shift 2 ;;
        --live-ok) LIVE_OK=1; shift ;;
        -h|--help) usage ;;
        *) echo "unknown option: $1" >&2; usage 1 ;;
    esac
done

[ -n "$SOURCE" ] && [ -n "$TARGET" ] || usage 1
[ "$SOURCE" != "$TARGET" ] || die "--target must be a new database, not the source"
[[ "$SOURCE" =~ ^[A-Za-z0-9_]+$ ]] || die "source name may only hold letters, digits and _"
[[ "$TARGET" =~ ^[a-z_][a-z0-9_]*$ ]] || die "target name may only hold lower case letters, digits and _"
if [ -n "$BINARY" ]; then
    [ -x "$BINARY" ] || die "$BINARY is not an executable file"
    BINARY="$(cd "$(dirname "$BINARY")" && pwd)/$(basename "$BINARY")"
elif [ -z "$IMAGE" ]; then
    die "give --binary or --image: the build of this branch that does the migration"
fi
for tool in psql pg_dump pg_restore python3; do
    command -v "$tool" >/dev/null || die "$tool is not installed"
done

if [ -z "${PGPASSWORD:-}" ]; then
    read -r -s -p "Password for $DB_USER@$HOST: " PGPASSWORD; echo
fi
export PGPASSWORD PGHOST="$HOST" PGPORT="$PORT" PGUSER="$DB_USER"

# q DATABASE SQL -> bare values
q() { psql -X -v ON_ERROR_STOP=1 -d "$1" -tAc "$2"; }
has_table() { [ "$(q "$1" "SELECT to_regclass('public.$2') IS NOT NULL")" = t ]; }

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

########################################
say "checking $SOURCE (read only)"
########################################
q postgres "SELECT 1" >/dev/null || die "cannot connect to $HOST:$PORT as $DB_USER"
[ "$(q postgres "SELECT COUNT(*) FROM pg_database WHERE datname='$SOURCE'")" = 1 ] || die "no database called $SOURCE"
[ "$(q postgres "SELECT COUNT(*) FROM pg_database WHERE datname='$TARGET'")" = 0 ] \
    || die "$TARGET already exists. Pick another name, or drop it yourself if it is an old attempt."

has_table "$SOURCE" drivers || die "$SOURCE has no drivers table, so it is not a database of the old (main) server"
! has_table "$SOURCE" users || die "$SOURCE already has a users table, so it is already migrated (or partly)"

problems=0
problem() { echo "  PROBLEM: $*"; problems=1; }

n=$(q "$SOURCE" "SELECT COUNT(*) FROM drivers WHERE status IS NULL OR status = ''")
[ "$n" = 0 ] || problem "$n driver(s) have no status; set them to active, inactive or pending"

if has_table "$SOURCE" admins; then
    n=$(q "$SOURCE" "SELECT COUNT(*) FROM (SELECT username FROM admins GROUP BY username HAVING COUNT(*) > 1) d")
    [ "$n" = 0 ] || problem "$n admin username(s) are used twice; the new schema needs them unique"
    n=$(q "$SOURCE" "SELECT COUNT(*) FROM admins a JOIN drivers d ON d.id = a.id")
    [ "$n" = 0 ] || problem "$n admin id(s) are also driver ids"
fi
[ "$problems" = 0 ] || die "fix the problems above first; nothing was created"

echo "  drivers: $(q "$SOURCE" "SELECT COUNT(*) FROM drivers")   by status: $(q "$SOURCE" "SELECT COALESCE(string_agg(status || '=' || c, ' '), 'none') FROM (SELECT status, COUNT(*) c FROM drivers GROUP BY status ORDER BY status) s")"

others=$(q postgres "SELECT COUNT(*) FROM pg_stat_activity WHERE datname='$SOURCE' AND pid <> pg_backend_pid()")
if [ "$others" != 0 ]; then
    [ "$LIVE_OK" = 1 ] || die "$others connection(s) are open on $SOURCE. Stop the old server, or pass --live-ok for a rehearsal."
    echo "  WARNING: $others connection(s) open. Anything written from now on will NOT be in $TARGET."
fi

settings=$(q postgres "SELECT array_to_string(s.setconfig, ', ') FROM pg_db_role_setting s JOIN pg_database d ON d.oid = s.setdatabase WHERE d.datname='$SOURCE'")
[ -z "$settings" ] || echo "  WARNING: $SOURCE has database settings a copy does not carry, set them on $TARGET by hand: $settings"

########################################
say "copying $SOURCE into $TARGET"
########################################
IFS='|' read -r ENCODING COLLATE CTYPE < <(q postgres \
    "SELECT pg_encoding_to_char(encoding), datcollate, datctype FROM pg_database WHERE datname='$SOURCE'")

# one dump file, so the counts checked below come from the same data as the copy
pg_dump -Fc -d "$SOURCE" -f "$WORK/source.dump"
q postgres "CREATE DATABASE $TARGET TEMPLATE template0 ENCODING '$ENCODING' LC_COLLATE '$COLLATE' LC_CTYPE '$CTYPE'" >/dev/null

failed() {
    echo
    echo "The migration did not finish. $SOURCE is untouched and the old server can keep using it."
    echo "To try again, first remove the half made copy:  dropdb -h $HOST -p $PORT -U $DB_USER $TARGET"
}
trap 'status=$?; rm -rf "$WORK"; [ $status -eq 0 ] || failed' EXIT

pg_restore --no-owner --exit-on-error --single-transaction -d "$TARGET" "$WORK/source.dump"

# how many rows every table has before the migration touches the copy
tables=$(q "$TARGET" "SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY tablename")
declare -A BEFORE
for t in $tables; do BEFORE[$t]=$(q "$TARGET" "SELECT COUNT(*) FROM \"$t\""); done
user_types() { q "$TARGET" "SELECT COUNT(*) FROM $1 WHERE user_type::text = '$2'"; }
declare -A TYPES
for t in notification_requests broadcast_notification_requests place_notification_settings; do
    has_table "$TARGET" "$t" || continue
    TYPES[$t:driver]=$(user_types "$t" 1)
    TYPES[$t:passenger]=$(user_types "$t" 2)
done

########################################
say "migrating $TARGET"
########################################
# a config holding nothing but this database, so the migration cannot text, push or
# post to anybody whatever the real config says
mkdir -p "$WORK/logs"
LOG_PATH="$WORK/logs/"
[ -z "$IMAGE" ] || LOG_PATH="/tmp/"
LOG_PATH="$LOG_PATH" TARGET="$TARGET" python3 - "$WORK/migrate.json" <<'PY'
import json, os, secrets, sys
config = {
    "database": {
        "postgres": {"host": os.environ["PGHOST"], "port": os.environ["PGPORT"],
                     "user": os.environ["PGUSER"], "password": os.environ["PGPASSWORD"],
                     "name": os.environ["TARGET"]},
        "redis": {"host": "127.0.0.1", "port": "6379"},
    },
    "auth": {"secret": secrets.token_hex(16), "iv16": secrets.token_hex(8), "expTime": 60},
    "tracing": {"level": ["error"], "path": os.environ["LOG_PATH"], "name": "migrate",
                "rotationtime": 300, "maxSize": 100},
}
with open(sys.argv[1], "w") as f:
    json.dump(config, f)
PY

# the server prints its connection string, password included, so that line is dropped
run_migration() {
    if [ -n "$BINARY" ]; then
        (cd "$WORK" && "$BINARY" -config "$WORK/migrate.json" -migrate-only)
    else
        chmod 644 "$WORK/migrate.json"
        docker run --rm --network host -v "$WORK/migrate.json:/configuration.json:ro" "$IMAGE" -migrate-only
    fi
}
if ! run_migration >"$WORK/migrate.out" 2>&1; then
    grep -v 'password=' "$WORK/migrate.out" | tail -40
    die "the server could not migrate the database"
fi
grep -q "migration complete" "$WORK/migrate.out" || die "the build given did not report a completed migration"

########################################
say "verifying"
########################################
bad=0
expect() { # label wanted got
    if [ "$2" = "$3" ]; then printf '  ok    %-62s %s\n' "$1" "$3"
    else printf '  FAIL  %-62s wanted %s, got %s\n' "$1" "$2" "$3"; bad=1; fi
}

for t in drivers admins del_drivers; do
    [ -n "${BEFORE[$t]:-}" ] || continue
    expect "$t kept as legacy_$t" "${BEFORE[$t]}" "$(q "$TARGET" "SELECT COUNT(*) FROM legacy_$t")"
done

# every other table keeps every row. ride_searches is rebuilt from rides, checked below
changed=0
for t in $tables; do
    case "$t" in drivers|admins|del_drivers|passengers|del_passengers|ride_searches) continue ;; esac
    now=$(q "$TARGET" "SELECT COUNT(*) FROM \"$t\"")
    [ "$now" = "${BEFORE[$t]}" ] || { expect "rows in $t" "${BEFORE[$t]}" "$now"; changed=1; }
done
[ "$changed" = 1 ] || echo "  ok    every other table has the same number of rows"

expect "drivers now accounts with the same login, name and password" 0 "$(q "$TARGET" "
    SELECT COUNT(*) FROM legacy_drivers d LEFT JOIN users u ON u.id = d.id
    WHERE u.id IS NULL OR u.mobile IS DISTINCT FROM d.driver_mobile OR u.name IS DISTINCT FROM d.driver_name
       OR u.password IS DISTINCT FROM d.password OR u.status IS DISTINCT FROM d.status")"
expect "drivers holding the driver role with the same status" 0 "$(q "$TARGET" "
    SELECT COUNT(*) FROM legacy_drivers d
    LEFT JOIN user_roles r ON r.user_id = d.id AND r.role = 'driver'
    WHERE r.user_id IS NULL OR r.status IS DISTINCT FROM d.status")"
expect "drivers with the same pin, rating and votes" 0 "$(q "$TARGET" "
    SELECT COUNT(*) FROM legacy_drivers d LEFT JOIN driver_profiles p ON p.user_id = d.id
    WHERE p.user_id IS NULL OR p.pin IS DISTINCT FROM d.pin OR p.rating IS DISTINCT FROM d.rating
       OR p.number_of_votes IS DISTINCT FROM d.number_of_votes")"

if has_table "$TARGET" legacy_admins; then
    expect "admins with the same username and password, as super admin" 0 "$(q "$TARGET" "
        SELECT COUNT(*) FROM legacy_admins a
        LEFT JOIN users u ON u.id = a.id
        LEFT JOIN admin_profiles p ON p.user_id = a.id
        LEFT JOIN user_roles r ON r.user_id = a.id AND r.role = 'admin' AND r.status = 'active'
        WHERE u.password IS DISTINCT FROM a.password OR p.username IS DISTINCT FROM a.username
           OR p.admin_role IS DISTINCT FROM 'super_admin' OR r.user_id IS NULL")"
fi
if has_table "$TARGET" legacy_del_drivers; then
    expect "deleted drivers kept in the archive" 0 "$(q "$TARGET" "
        SELECT COUNT(*) FROM legacy_del_drivers d WHERE NOT EXISTS (SELECT 1 FROM del_users u WHERE u.id = d.id)")"
fi

for t in vehicles rides ride_templates; do
    has_table "$TARGET" "$t" || continue
    expect "$t that lost their driver" 0 "$(q "$TARGET" "
        SELECT COUNT(*) FROM $t x JOIN legacy_drivers d ON d.id = x.driver_id
        WHERE NOT EXISTS (SELECT 1 FROM users u WHERE u.id = x.driver_id)")"
done

for key in "${!TYPES[@]}"; do
    t=${key%:*} role=${key#*:}
    expect "$t addressed to ${role}s" "${TYPES[$key]}" "$(user_types "$t" "$role")"
done

expect "active rides present in search" \
    "$(q "$TARGET" "SELECT COUNT(*) FROM rides WHERE is_active")" \
    "$(q "$TARGET" "SELECT COUNT(*) FROM ride_searches")"
expect "foreign keys still pointing at the old tables" 0 "$(q "$TARGET" "
    SELECT COUNT(*) FROM pg_constraint c JOIN pg_class r ON r.oid = c.confrelid
    WHERE c.contype = 'f' AND r.relname LIKE 'legacy\_%' AND c.conrelid::regclass::text NOT LIKE 'legacy\_%'")"
# the server ignores a failure to create some of these, so they are looked for here
for index in idx_rides_route_points idx_place_notification_settings_places idx_verification_requests_open \
             idx_pick_drop_services_active_owner idx_shift_passengers_active idx_search_start_loc; do
    expect "index $index" 1 "$(q "$TARGET" "SELECT COUNT(*) FROM pg_indexes WHERE indexname='$index'")"
done

[ "$bad" = 0 ] || die "verification failed, do not use $TARGET"

q "$TARGET" "ANALYZE" >/dev/null
say "done: $TARGET is migrated and verified, $SOURCE is untouched"
echo "  accounts: $(q "$TARGET" "SELECT COUNT(*) FROM users")"
echo "  next:     tools/migrate_config.py <old config> <new config> --db-name $TARGET --media-path <folder>"
