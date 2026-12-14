#!/usr/bin/env bash
# Brings a database made by migrate_db.sh up to date with the old production database,
# for when time has passed between migrating and going live.
#
#   tools/refresh_db.sh --host localhost --port 5432 --user postgres \
#       --source rideshare --target rideshare_v2
#
# The new database is built again from the old one, so it gets everything added,
# changed and deleted since. It is built and verified under another name first and then
# takes the target's name, so the new config does not change. The previous copy is kept
# as <target>_old_<time>. The source database is only ever read.
#
# This is for BEFORE the new server goes live. If the target holds things only the new
# server could have written, the script stops, because a rebuild would leave them
# behind. --discard-new goes ahead anyway, for example after trying the new server out.
#
# --live-ok allows copying while the old server is still connected to the source. For
# the last refresh before going live, stop the old server and leave --live-ok out.

set -euo pipefail

HOST=localhost PORT=5432 DB_USER=postgres SOURCE="" TARGET="" LIVE_OK=0 DISCARD=0

die()  { echo "ERROR: $*" >&2; exit 1; }
say()  { echo; echo "== $*"; }
usage() { sed -n '2,19p' "$0" | sed 's/^# \{0,1\}//'; exit "${1:-0}"; }

while [ $# -gt 0 ]; do
    case "$1" in
        --host)        HOST="${2:?}"; shift 2 ;;
        --port)        PORT="${2:?}"; shift 2 ;;
        --user)        DB_USER="${2:?}"; shift 2 ;;
        --source)      SOURCE="${2:?}"; shift 2 ;;
        --target)      TARGET="${2:?}"; shift 2 ;;
        --live-ok)     LIVE_OK=1; shift ;;
        --discard-new) DISCARD=1; shift ;;
        -h|--help) usage ;;
        *) echo "unknown option: $1" >&2; usage 1 ;;
    esac
done

[ -n "$SOURCE" ] && [ -n "$TARGET" ] || usage 1
[ "$SOURCE" != "$TARGET" ] || die "--target is the migrated database, not the source"
[[ "$SOURCE" =~ ^[A-Za-z0-9_]+$ ]] || die "source name may only hold letters, digits and _"
[[ "$TARGET" =~ ^[a-z_][a-z0-9_]*$ ]] || die "target name may only hold lower case letters, digits and _"
[ "${#TARGET}" -le 40 ] || die "target name is too long to keep a dated copy of it"
MIGRATE="$(cd "$(dirname "$0")" && pwd)/migrate_db.sh"
[ -f "$MIGRATE" ] || die "$MIGRATE is missing"

if [ -z "${PGPASSWORD:-}" ]; then
    read -r -s -p "Password for $DB_USER@$HOST: " PGPASSWORD; echo
fi
export PGPASSWORD PGHOST="$HOST" PGPORT="$PORT" PGUSER="$DB_USER"

q() { psql -X -v ON_ERROR_STOP=1 -d "$1" -tAc "$2"; }
exists() { [ "$(q postgres "SELECT COUNT(*) FROM pg_database WHERE datname='$1'")" = 1 ]; }
connections() { q postgres "SELECT COUNT(*) FROM pg_stat_activity WHERE datname='$1' AND pid <> pg_backend_pid()"; }
tables() { q "$1" "SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY 1"; }

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

FRESH="${TARGET}_fresh"
KEPT="${TARGET}_old_$(date +%Y%m%d_%H%M%S)"

########################################
say "checking $TARGET"
########################################
q postgres "SELECT 1" >/dev/null || die "cannot connect to $HOST:$PORT as $DB_USER"
exists "$SOURCE" || die "no database called $SOURCE"
exists "$TARGET" || die "no database called $TARGET; make it with migrate_db.sh first"
! exists "$FRESH" || die "$FRESH is left over from an earlier try, remove it:  dropdb -h $HOST -p $PORT -U $DB_USER $FRESH"
[ "$(q "$TARGET" "SELECT to_regclass('public.legacy_drivers') IS NOT NULL")" = t ] \
    || die "$TARGET was not made by migrate_db.sh"
[ "$(q "$SOURCE" "SELECT to_regclass('public.drivers') IS NOT NULL")" = t ] \
    || die "$SOURCE has no drivers table, so it is not the old server's database. Is --source the right name, or was it migrated in place?"
[ "$(connections "$TARGET")" = 0 ] || die "something is connected to $TARGET. Stop the new server first."

# what the migration never writes, so any row there came from the new server
found=0
old_tables=" $(tables "$SOURCE" | tr '\n' ' ') "
for t in $(tables "$TARGET"); do
    case "$t" in users|user_roles|driver_profiles|admin_profiles|del_users|legacy_*|ride_searches) continue ;; esac
    [[ "$old_tables" == *" $t "* ]] && continue
    n=$(q "$TARGET" "SELECT COUNT(*) FROM \"$t\"")
    [ "$n" = 0 ] || { echo "  $t: $n row(s) written by the new server"; found=1; }
done
# accounts the old database has never heard of
old_ids="SELECT id FROM drivers"
for t in admins del_drivers; do
    [[ "$old_tables" == *" $t "* ]] && old_ids="$old_ids UNION SELECT id FROM $t"
done
# read into files first, so a failed query stops the script instead of counting as empty
q "$TARGET" "SELECT id FROM users" | LC_ALL=C sort > "$WORK/new_ids"
q "$SOURCE" "$old_ids" | LC_ALL=C sort > "$WORK/old_ids"
n=$(comm -23 "$WORK/new_ids" "$WORK/old_ids" | wc -l)
[ "$n" = 0 ] || { echo "  users: $n account(s) registered on the new server"; found=1; }

if [ "$found" = 1 ]; then
    [ "$DISCARD" = 1 ] || die "$TARGET has data of its own, nothing was changed. If it is only test data, pass --discard-new."
    echo "  --discard-new: this stays in $KEPT and will not be in the new $TARGET"
fi

########################################
# migrate_db.sh does the work and the checks, under the temporary name
########################################
args=(--host "$HOST" --port "$PORT" --user "$DB_USER" --source "$SOURCE" --target "$FRESH")
[ "$LIVE_OK" = 0 ] || args+=(--live-ok)
bash "$MIGRATE" "${args[@]}" | sed '/^  next:/d' \
    || die "$TARGET was not changed. Remove $FRESH if it was created, then try again."

########################################
say "putting the fresh copy in place of $TARGET"
########################################
q postgres "ALTER DATABASE $TARGET RENAME TO $KEPT" >/dev/null
if ! q postgres "ALTER DATABASE $FRESH RENAME TO $TARGET" >/dev/null; then
    q postgres "ALTER DATABASE $KEPT RENAME TO $TARGET" >/dev/null
    die "could not rename $FRESH; $TARGET is as it was"
fi

say "done: $TARGET is up to date with $SOURCE"
echo "  previous copy: $KEPT (drop it once you are happy)"
