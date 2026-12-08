#!/usr/bin/env python3
"""Writes the configuration for this branch's server from the one main is running on.

    tools/migrate_config.py /opt/rideshare/conf/configuration.json \\
        /opt/rideshare-v2/conf/configuration.json \\
        --db-name rideshare_v2 --media-path /opt/rideshare-v2/media

The old file is only read, so it stays as the rollback configuration. Everything in it
is carried over; only what this branch adds or needs to differ is set, and each change
is listed.
"""
import argparse
import json
import os
import secrets
import sys


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("old", help="the configuration main is running with")
    parser.add_argument("new", help="where to write the new configuration")
    parser.add_argument("--db-name", required=True, help="the database tools/migrate_db.sh created")
    parser.add_argument("--media-path", required=True,
                        help="folder for uploaded pictures; must survive restarts and redeploys "
                             "(with Docker, the path inside the container, mounted as a volume)")
    parser.add_argument("--media-url", help="public address pictures are linked under, "
                                            "default https://sathsawari.com")
    parser.add_argument("--docs-path", help="this branch's docs folder, if the old one is main's checkout")
    parser.add_argument("--rest-port", help="only if the new server must listen somewhere else")
    parser.add_argument("--socket-port", help="only if the new server must listen somewhere else")
    parser.add_argument("--force", action="store_true", help="overwrite the new file if it exists")
    args = parser.parse_args()

    if os.path.realpath(args.old) == os.path.realpath(args.new):
        sys.exit("ERROR: the new file must not be the old one, you need the old one to roll back")
    if os.path.exists(args.new) and not args.force:
        sys.exit(f"ERROR: {args.new} exists. Running again would also make a new encryptionKey and "
                 "sign everybody out. Use --force if that is what you want.")
    if not os.path.isabs(args.media_path):
        sys.exit("ERROR: --media-path must be absolute, a relative one moves with the working directory")

    with open(args.old) as f:
        config = json.load(f)

    changes, warnings = [], []

    def section(*path):
        node = config
        for key in path:
            node = node.setdefault(key, {})
        return node

    def put(path, value, why, secret=False):
        *parents, key = path.split(".")
        node = section(*parents)
        if key in node and node[key] == value:
            return
        shown = "<hidden>" if secret else json.dumps(value)
        was = "" if key not in node or secret else f" (was {json.dumps(node[key])})"
        node[key] = value
        changes.append(f"{path} = {shown}{was}  -- {why}")

    def default(path, value, why):
        *parents, key = path.split(".")
        if key not in section(*parents):
            put(path, value, why)

    auth = section("auth")
    for key, why in (("secret", "the apps' open token is signed with it"),
                     ("iv16", "the server's configuration has always carried it")):
        if not auth.get(key):
            sys.exit(f"ERROR: auth.{key} is missing from {args.old}; {why}. Is this the right file?")
    old_db = section("database", "postgres").get("name")
    if not old_db:
        sys.exit(f"ERROR: database.postgres.name is missing from {args.old}")
    if old_db == args.db_name:
        sys.exit("ERROR: --db-name is the old database; this branch would migrate it in place "
                 "and the old server could no longer use it")

    put("database.postgres.name", args.db_name, "the migrated copy")
    put("general.media_path", args.media_path, "profile and vehicle pictures are stored here")
    if args.media_url:
        put("general.media_url", args.media_url, "public address of the pictures")
    else:
        default("general.media_url", "", "empty means https://sathsawari.com")
    if args.docs_path:
        put("general.docs_path", os.path.join(args.docs_path, ""), "this branch's pages")

    if not auth.get("encryptionKey"):
        put("auth.encryptionKey", secrets.token_urlsafe(48),
            "new random key for the user id inside tokens", secret=True)
    put("auth.returnOtpInResponse", False, "one time codes must never come back in a response")
    for name, value in (("maxVerifyAttempts", 5), ("maxSendsPerWindow", 5), ("sendWindowSeconds", 3600)):
        default(f"auth.otp.{name}", value, "OTP limit")
    default("auth.login.maxFailedAttempts", 5, "wrong passwords before a lockout")
    default("auth.login.lockoutSeconds", 900, "lockout length")
    default("auth.rideCode.maxFailedAttempts", 10, "wrong booking codes before a pause")
    default("auth.rideCode.lockoutSeconds", 3600, "pause length")

    if args.rest_port:
        put("rest_port", args.rest_port, "requested; point the proxy at it too")
    if args.socket_port:
        put("socket_port", args.socket_port, "requested; point the proxy at it too")

    if str(config.get("envirnment", "")).lower() != "production":
        warnings.append(f"envirnment is {json.dumps(config.get('envirnment'))}, so the server speaks plain "
                        "HTTP. Right behind a proxy that does TLS, wrong if the server is exposed itself.")
    if config.get("integerations", {}).get("sms", {}).get("local_sms_service"):
        warnings.append("integerations.sms.local_sms_service is true: no real SMS will be sent")
    docs = config.get("general", {}).get("docs_path", "")
    if not os.path.isdir(docs):
        warnings.append(f"general.docs_path {json.dumps(docs)} is not a folder on this machine "
                        "(fine if it is a path inside a container)")

    os.makedirs(os.path.dirname(os.path.abspath(args.new)), exist_ok=True)
    # it holds the database password and the signing keys
    fd = os.open(args.new, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w") as f:
        json.dump(config, f, indent=2)
        f.write("\n")
    os.chmod(args.new, 0o600)

    print(f"wrote {args.new} (mode 600)\n\nchanged from {args.old}:")
    for line in changes:
        print("  " + line)
    if warnings:
        print("\ncheck before starting:")
        for line in warnings:
            print("  ! " + line)


if __name__ == "__main__":
    main()
