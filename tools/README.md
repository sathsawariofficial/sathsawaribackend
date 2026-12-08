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
    --target rideshare_rehearsal --binary /opt/rideshare-v2/rideshare --live-ok

# 3. cutover: STOP the old server first, then
PGPASSWORD=... tools/migrate_db.sh --host HOST --user USER --source rideshare \
    --target rideshare_v2 --binary /opt/rideshare-v2/rideshare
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
