# start log cleanup
0 0 * * * /path/to/clean_logs.sh >> /var/log/cleanup.log 2>&1
chmod +x /path/to/clean_logs.sh

crontab -e // create
crontab -l // verify

# Rolling out feature/shift-management over main

The old database, config and binary are never modified, so rollback is: stop the new
server, start the old one.

```bash
# 1. build this branch (commit first)
go build -o /opt/rideshare-v2/rideshare .

# 2. rehearse while production is still running, then throw the copy away
PGPASSWORD=... tools/migrate_db.sh --host HOST --user USER --source rideshare \
    --target rideshare_rehearsal --live-ok

# 3. cutover: STOP the old server first, then
PGPASSWORD=... tools/migrate_db.sh --host HOST --user USER --source rideshare \
    --target rideshare_v2
tools/migrate_config.py /opt/rideshare/conf/configuration.json \
    /opt/rideshare-v2/conf/configuration.json \
    --db-name rideshare_v2 --media-path /opt/rideshare-v2/media

# 4. start the new server with the new config
```

- Never run old and new together: they share redis, so each would send the other's
  notifications, and their databases drift apart.
- Rollback loses whatever was written to the new database after cutover.
- Run `migrate_config.py` once. A second run makes a new `encryptionKey` and signs
  everybody out.
- Back up the media folder along with the database.

Migrated earlier and going live later? Stop the old server, then bring the new
database up to date before step 4. The config stays as it is.

```bash
PGPASSWORD=... tools/refresh_db.sh --host HOST --user USER --source rideshare --target rideshare_v2
```

It rebuilds the new database from the old one and keeps the previous copy as
`rideshare_v2_old_<time>`. It refuses if the new server has written data of its own;
`--discard-new` overrides that for test data. Never use it after going live.

`migrate_db.sh` needs only the PostgreSQL client tools and `tools/sql/`. The two
`schema_*.sql` files there are a dump of what this branch's server creates, so
regenerate them if the models or `postgress/bootstrap.go` change before the cutover:

```bash
createdb schema_gen
./rideshare -config CONFIG_POINTING_AT_schema_gen -migrate-only
pg_dump -d schema_gen --schema-only --no-owner --no-privileges --section=pre-data  # schema_tables.sql
# drop the \restrict and \unrestrict lines pg_dump adds, older psql rejects them
pg_dump -d schema_gen --schema-only --no-owner --no-privileges --section=post-data # schema_indexes.sql
dropdb schema_gen
```
