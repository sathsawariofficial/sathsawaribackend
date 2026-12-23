#!/usr/bin/env python3
"""End to end tests for the admin console: roles and permissions, admin accounts, the
audit log, complaints, broadcast history and server side settings.

Needs an admin that exists (SATH_ADMIN_USER / SATH_ADMIN_PASSWORD, a super admin) and
OPEN_TOKEN_FILE. Run it against a scratch server, it creates admins and complaints.
"""
import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timedelta, timezone

BASE = os.environ.get("SATH_BASE", "http://localhost:5000")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
ADMIN_USER = os.environ.get("SATH_ADMIN_USER", "sathsawariTesting")
ADMIN_PASSWORD = os.environ.get("SATH_ADMIN_PASSWORD", "Sathsawari@admin.2026_")
DB = os.environ.get("QA_DB", "rideshare")
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", str(int(time.time()) % 100000))

PASS, FAIL = [], []


RECORDED = []
RECORD_PATH = os.environ.get("ADMIN_RECORD", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".sath", "admin_console_responses.json"))


def scrub(body):
    """Passwords never go into the recording the Postman examples are built from."""
    if isinstance(body, dict):
        return {k: ("<password>" if "assword" in k else scrub(v)) for k, v in body.items()}
    return body


def call(method, path, token, body=None, label=None):
    status, resp = _call(method, path, token, body)
    if label:
        RECORDED.append({"label": label, "method": method, "path": "/api/v1" + path, "headers": {},
                         "request": scrub(body), "status": status, "response": resp})
    return status, resp


def _call(method, path, token, body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(API + path, data=data, method=method)
    req.add_header("Authorization", "Bearer " + token)
    if data:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=20) as r:
            return r.status, json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw or b"{}")
        except Exception:
            return e.code, {"raw": raw.decode(errors="replace")}


def check(name, ok, detail=""):
    (PASS if ok else FAIL).append(name)
    print(("  ok   " if ok else "  FAIL ") + name + (("  — " + str(detail)[:300]) if not ok else ""))


def d(resp, *keys):
    cur = resp.get("data")
    for k in keys:
        if not isinstance(cur, dict):
            return None
        cur = cur.get(k)
    return cur


def sql(q):
    out = subprocess.run(["psql", "-h", "localhost", "-U", "postgres", "-d", DB, "-tAc", q],
                         capture_output=True, text=True, env={**os.environ, "PGPASSWORD": "postgres"})
    return "ERR:" + out.stderr.strip() if out.returncode != 0 else out.stdout.strip()


def admin_login(username, password):
    st, r = call("POST", "/admin/login", OPEN_TOKEN, {"username": username, "password": password})
    return st, r, d(r, "sessionId")


def onboard(mobile, role, name):
    st, r = call("POST", f"/user/register/{role}", OPEN_TOKEN,
                 {"deviceId": "qa", "mobile": mobile, "name": name, "gender": "female", "password": PW})
    call("POST", "/otp/verify", OPEN_TOKEN,
         {"mobile": mobile, "otp": d(r, "tempOTP"), "operation": "ACTIVATE_ROLE_" + role.upper()})
    st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": mobile, "password": PW})
    return d(r, "sessionId"), d(r, "user", "id")


def main():
    print("== login, identity and permissions")
    st, r, root = admin_login(ADMIN_USER, ADMIN_PASSWORD)
    check("super admin logs in", st == 200 and root, r)
    check("login carries role and permissions",
          d(r, "admin", "role") == "super_admin" and "admins.manage" in (d(r, "admin", "permissions") or []), r)
    st, r = call("GET", "/admin/me", root, label="Console · me")
    check("me returns role", st == 200 and d(r, "admin", "role") == "super_admin" and d(r, "admin", "username") == ADMIN_USER, r)

    pw = "Admin@" + SUF + "xY"
    people = {}
    for role in ("operations", "support", "finance"):
        st, r = call("POST", "/admin/admin", root, {"username": f"qa_{role}_{SUF}", "name": f"QA {role}", "password": pw, "role": role},
                     label="Console · create admin" if role == "support" else None)
        check(f"create {role} admin", st == 200 and d(r, "id"), r)
        people[role] = d(r, "id")

    st, r = call("POST", "/admin/admin", root, {"username": f"qa_support_{SUF}".upper(), "name": "Dup", "password": pw, "role": "support"})
    check("username unique, case insensitive", st == 409, r)
    st, r = call("POST", "/admin/admin", root, {"username": f"qa_weak_{SUF}", "name": "Weak", "password": "weakpass", "role": "support"}, label="Console · weak password refused")
    check("weak password refused", st == 400, r)
    st, r = call("POST", "/admin/admin", root, {"username": f"qa_role_{SUF}", "name": "Bad Role", "password": pw, "role": "owner"}, label="Console · unknown role refused")
    check("unknown role refused", st == 400, r)

    tokens = {}
    for role in people:
        st, r, tokens[role] = admin_login(f"qa_{role}_{SUF}", pw)
        check(f"{role} logs in", st == 200 and d(r, "admin", "role") == role, r)

    matrix = [
        ("support", "GET", "/admin/admins", 403), ("operations", "GET", "/admin/audit", 403),
        ("finance", "POST", "/admin/broadcast", 403), ("operations", "GET", "/admin/settings", 403),
        ("finance", "GET", "/admin/settings", 200), ("finance", "GET", "/admin/complaints", 403),
        ("support", "GET", "/admin/complaints", 200), ("operations", "GET", "/admin/passengers", 200),
        ("support", "PATCH", "/admin/passenger/status?passenger_id=x", 403),
        ("finance", "DELETE", "/admin/passenger?passenger_id=x", 403),
        ("operations", "GET", "/admin/broadcasts", 200), ("support", "GET", "/admin/me", 200),
    ]
    for role, method, path, want in matrix:
        st, r = call(method, path, tokens[role], {} if method in ("POST", "PATCH") else None,
                     label="Console · support is refused the admin list" if (role, path) == ("support", "/admin/admins") else
                     "Console · finance is refused a broadcast" if (role, path) == ("finance", "/admin/broadcast") else None)
        check(f"{role} {method} {path.split('?')[0]} -> {want}", st == want, (st, r))

    print("== account guards")
    st, r = call("PATCH", f"/admin/admin?admin_id={d(call('GET', '/admin/me', root)[1], 'admin', 'id')}", root, {"role": "support"}, label="Console · cannot change own role")
    check("cannot change own role", st == 400, r)
    me = d(call("GET", "/admin/me", root)[1], "admin", "id")
    st, r = call("DELETE", f"/admin/admin?admin_id={me}", root, label="Console · cannot delete self")
    check("cannot delete self", st == 400, r)

    st, r = call("PATCH", f"/admin/admin?admin_id={people['finance']}", root, {"role": "support"}, label="Console · change an admin role")
    check("promote or move a role", st == 200, r)
    st, r = call("GET", "/admin/settings", tokens["finance"])
    check("old session ends when the role changes", st == 401, (st, r))
    st, r, tokens["finance"] = admin_login(f"qa_finance_{SUF}", pw)
    check("new role applies at next login", d(r, "admin", "role") == "support", r)
    st, r = call("GET", "/admin/settings", tokens["finance"])
    check("and the old permission is gone", st == 403, (st, r))

    st, r = call("PATCH", f"/admin/admin?admin_id={people['operations']}", root, {"status": "inactive"})
    check("suspend an admin", st == 200, r)
    st, r = call("GET", "/admin/me", tokens["operations"])
    check("suspended admin session ended", st == 401, (st, r))
    st, r, _ = admin_login(f"qa_operations_{SUF}", pw)
    check("suspended admin cannot log in", st != 200, r)
    st, r = call("PATCH", f"/admin/admin?admin_id={people['operations']}", root, {"status": "active"})
    check("reactivate", st == 200, r)

    st, r = call("GET", "/admin/admins?role=support", root, label="Console · list admins")
    check("list admins filters by role", st == 200 and all(a["role"] == "support" for a in d(r, "admins")) and d(r, "admins"), r)
    st, r = call("GET", f"/admin/admins?search=qa_operations_{SUF}", root)
    check("list admins search", st == 200 and len(d(r, "admins")) == 1, r)

    print("== passwords")
    st, r = call("POST", "/admin/password", tokens["support"], {"currentPassword": "wrong", "newPassword": pw + "1"}, label="Console · wrong current password refused")
    check("wrong current password refused", st == 400, r)
    st, r = call("POST", "/admin/password", tokens["support"], {"currentPassword": pw, "newPassword": "short"})
    check("weak new password refused", st == 400, r)
    new_pw = pw + "z!"
    st, r = call("POST", "/admin/password", tokens["support"], {"currentPassword": pw, "newPassword": new_pw}, label="Console · change own password")
    check("change own password", st == 200, r)
    st, r = call("GET", "/admin/me", tokens["support"])
    check("session survives own change", st == 200, (st, r))
    st, r, _ = admin_login(f"qa_support_{SUF}", pw)
    check("old password stops working", st != 200, r)
    st, r, tokens["support"] = admin_login(f"qa_support_{SUF}", new_pw)
    check("new password works", st == 200, r)

    st, r = call("POST", f"/admin/password/reset?admin_id={people['support']}", root, {"newPassword": pw}, label="Console · reset an admin password")
    check("super admin resets a password", st == 200, r)
    st, r = call("GET", "/admin/me", tokens["support"])
    check("reset signs the admin out", st == 401, (st, r))
    st, r, tokens["support"] = admin_login(f"qa_support_{SUF}", pw)
    check("reset password works", st == 200, r)
    st, r = call("POST", f"/admin/password/reset?admin_id={people['support']}", tokens["support"], {"newPassword": pw})
    check("support cannot reset passwords", st == 403, r)

    print("== complaints")
    passenger, pid = onboard(f"+9234{SUF.zfill(5)}0011", "passenger", "Complaint Rider")
    st, r = call("POST", "/user/complaint", passenger, {"category": "bogus", "subject": "s", "message": "m"})
    check("bad category refused", st == 400, r)
    st, r = call("POST", "/user/complaint", passenger, {"category": "ride", "subject": "<b>x</b>", "message": "m"})
    check("markup refused", st == 400, r)
    ids = []
    for i in range(5):
        st, r = call("POST", "/user/complaint", passenger, {"category": "ride", "subject": f"Late {i}", "message": "Driver was late"},
                     label="Console · file a complaint" if i == 0 else None)
        check(f"complaint {i} filed", st == 200 and d(r, "id"), r)
        ids.append(d(r, "id"))
    st, r = call("POST", "/user/complaint", passenger, {"category": "ride", "subject": "Six", "message": "too many"}, label="Console · sixth open complaint refused")
    check("sixth open complaint refused", st == 400, r)

    cid = ids[0]
    st, r = call("GET", "/admin/complaints?status=open&search=Late%200", tokens["support"], label="Console · list complaints")
    check("support lists and searches", st == 200 and any(c["id"] == cid for c in d(r, "complaints")), r)
    st, r = call("GET", "/admin/complaints?assigned=none", tokens["support"])
    check("filter unassigned", st == 200 and d(r, "complaints"), r)
    st, r = call("PATCH", f"/admin/complaint?complaint_id={cid}", tokens["operations"], {"status": "in_progress"})
    check("operations cannot edit complaints", st in (401, 403), (st, r))
    st, r, tokens["operations"] = admin_login(f"qa_operations_{SUF}", pw)
    st, r = call("PATCH", f"/admin/complaint?complaint_id={cid}", tokens["operations"], {"status": "in_progress"})
    check("operations still cannot edit complaints", st == 403, r)
    st, r = call("PATCH", f"/admin/complaint?complaint_id={cid}", tokens["support"], {"assignedTo": people["support"]}, label="Console · assign a complaint")
    check("assign to an admin", st == 200, r)
    st, r = call("PATCH", f"/admin/complaint?complaint_id={cid}", tokens["support"], {"assignedTo": pid})
    check("cannot assign to a non admin", st == 400, r)
    st, r = call("POST", f"/admin/complaint/note?complaint_id={cid}", tokens["support"], {"body": "Called the driver"}, label="Console · internal note")
    check("internal note", st == 200, r)
    st, r = call("POST", f"/admin/complaint/reply?complaint_id={cid}", tokens["support"], {"body": "We have spoken to the driver"}, label="Console · reply to the user")
    check("reply to the user", st == 200, r)
    st, r = call("GET", f"/admin/complaint?complaint_id={cid}", tokens["support"], label="Console · complaint detail")
    thread = d(r, "messages") or []
    check("admin sees note and reply, status moved on",
          [t["kind"] for t in thread] == ["note", "reply"] and d(r, "complaint", "status") == "in_progress"
          and d(r, "complaint", "assignedToName") == "QA support", r)
    st, r = call("GET", f"/user/complaint?complaint_id={cid}", passenger, label="Console · user reads own complaint")
    thread = d(r, "thread") or []
    check("user sees the reply but not the note", len(thread) == 1 and thread[0]["fromAdmin"] and "driver" in thread[0]["body"], r)
    check("a push was queued for the reply", sql(f"select count(*) from notification_requests where user_id='{pid}' and title like 'Reply to%'") not in ("0", ""),
          sql(f"select count(*) from notification_requests where user_id='{pid}'"))
    st, r = call("GET", f"/user/complaint?complaint_id={cid}", tokens["support"])
    check("another account cannot read it", st in (401, 404), (st, r))
    other, _ = onboard(f"+9234{SUF.zfill(5)}0022", "passenger", "Other Rider")
    st, r = call("GET", f"/user/complaint?complaint_id={cid}", other)
    check("other user cannot read it", st == 404, (st, r))
    st, r = call("POST", f"/user/complaint/message?complaint_id={cid}", other, {"body": "hi"})
    check("other user cannot follow up", st == 400, (st, r))

    st, r = call("PATCH", f"/admin/complaint?complaint_id={cid}", tokens["support"], {"status": "resolved"}, label="Console · resolve a complaint")
    check("resolve", st == 200, r)
    st, r = call("GET", f"/admin/complaint?complaint_id={cid}", tokens["support"])
    check("resolved time set", d(r, "complaint", "resolvedAt"), r)
    st, r = call("POST", f"/user/complaint/message?complaint_id={cid}", passenger, {"body": "Still not fixed"}, label="Console · user follows up")
    check("follow up", st == 200, r)
    st, r = call("GET", f"/user/complaint?complaint_id={cid}", passenger)
    check("follow up reopens", d(r, "complaint", "status") == "open" and d(r, "complaint", "resolvedAt") is None, r)
    st, r = call("GET", "/user/complaints", passenger, label="Console · user lists own complaints")
    check("user lists own complaints", st == 200 and len(d(r, "complaints")) == 5, r)

    print("== settings")
    st, r = call("GET", "/admin/settings", root, label="Console · settings")
    check("defaults served", st == 200 and d(r, "settings", "maintenanceMode") is False and len(d(r, "definitions")) >= 8, r)
    bad = [{"commissionPercent": 101}, {"otpMaxAttempts": 2.5}, {"maintenanceMode": "yes"}, {"nope": 1},
           {"serviceAreas": "Lahore"}, {"minAppVersion": "<1>"}, {}]
    for payload in bad:
        st, r = call("PUT", "/admin/settings", root, {"settings": payload},
                     label="Console · invalid setting refused" if payload == {"commissionPercent": 101} else None)
        check(f"refuse {json.dumps(payload)}", st == 400, (st, r))
    st, r = call("PUT", "/admin/settings", tokens["finance"],
                 {"settings": {"farePerKm": 42.5, "commissionPercent": 12, "serviceAreas": ["Lahore", "Islamabad"]}})
    check("finance-role-less (now support) cannot edit", st == 403, (st, r))
    st, r, fin = admin_login(f"qa_finance_{SUF}", pw)
    call("PATCH", f"/admin/admin?admin_id={people['finance']}", root, {"role": "finance"})
    st, r, fin = admin_login(f"qa_finance_{SUF}", pw)
    st, r = call("PUT", "/admin/settings", fin,
                 {"settings": {"farePerKm": 42.5, "commissionPercent": 12, "serviceAreas": ["Lahore", "Islamabad"]}},
                 label="Console · save settings")
    check("finance edits pricing", st == 200 and d(r, "settings", "commissionPercent") == 12 and d(r, "settings", "serviceAreas") == ["Lahore", "Islamabad"], r)
    st, r = call("GET", "/app/config", OPEN_TOKEN, label="Console · app config")
    check("app config is public and leaves pricing out",
          st == 200 and d(r, "serviceAreas") == ["Lahore", "Islamabad"] and "commissionPercent" not in (r.get("data") or {}), r)
    st, r = call("PUT", "/admin/settings", fin, {"settings": {"maintenanceMode": True, "maintenanceMessage": "Back soon"}})
    check("maintenance mode saved", st == 200, r)
    st, r = call("GET", "/app/config", OPEN_TOKEN)
    check("maintenance visible to apps", d(r, "maintenanceMode") is True and d(r, "maintenanceMessage") == "Back soon", r)
    call("PUT", "/admin/settings", fin, {"settings": {"maintenanceMode": False}})

    print("== broadcasts and announcements")
    soon = (datetime.now(timezone.utc) + timedelta(days=2)).strftime("%Y-%m-%dT%H:%M:%SZ")
    past = (datetime.now(timezone.utc) - timedelta(days=1)).strftime("%Y-%m-%dT%H:%M:%SZ")
    st, r = call("POST", "/admin/announcement", tokens["support"],
                 {"title": f"Old {SUF}", "message": "m", "type": "general", "scheduleAt": past}, label="Console · past schedule refused")
    check("past schedule refused", st == 400, r)
    st, r = call("POST", "/admin/announcement", tokens["support"],
                 {"title": f"Now {SUF}", "message": "Live now", "type": "general"})
    check("announce now", st == 200, r)
    st, r = call("POST", "/admin/announcement", tokens["support"],
                 {"title": f"Later {SUF}", "message": "Scheduled", "type": "general", "scheduleAt": soon}, label="Console · schedule an announcement")
    check("schedule an announcement", st == 200, r)
    st, r = call("POST", "/admin/broadcast", tokens["support"],
                 {"title": f"Push {SUF}", "message": "Scheduled push", "userType": "driver",
                  "notificationType": "information", "scheduleAt": soon}, label="Console · schedule a broadcast")
    check("schedule a broadcast", st == 200, r)

    st, r = call("GET", "/announcements", OPEN_TOKEN)
    titles = [a["title"] for a in d(r, "announcements") or []]
    check("public list shows live, hides scheduled", f"Now {SUF}" in titles and f"Later {SUF}" not in titles, titles)

    st, r = call("GET", "/admin/broadcasts", tokens["support"], label="Console · broadcast history")
    msgs = d(r, "messages") or []
    later = next((m for m in msgs if m["title"] == f"Later {SUF}"), None)
    push = next((m for m in msgs if m["title"] == f"Push {SUF}"), None)
    now = next((m for m in msgs if m["title"] == f"Now {SUF}"), None)
    check("history lists both kinds with sender",
          later and push and now and push["kind"] == "broadcast" and now["kind"] == "announcement"
          and now["sent"] is True and later["sent"] is False and push["sent"] is False
          and now["sentByName"] == "QA support" and push["scheduleAt"], msgs[:3])
    st, r = call("GET", "/admin/broadcasts?kind=broadcast", tokens["support"])
    check("history filters by kind", st == 200 and all(m["kind"] == "broadcast" for m in d(r, "messages")), r)

    time.sleep(1)
    st, r = call("PATCH", f"/admin/announcement?announcement_id={later['id']}", tokens["support"],
                 {"title": f"Edited {SUF}", "message": "New text"}, label="Console · edit an announcement")
    check("edit an announcement", st == 200, r)
    st, r = call("PATCH", f"/admin/announcement?announcement_id={later['id']}", tokens["support"], {"type": "nope"})
    check("bad edit refused", st == 400, r)
    st, r = call("PATCH", "/admin/announcement?announcement_id=nothere", tokens["support"], {"title": "x"})
    check("edit unknown announcement", st == 400, r)
    st, r = call("DELETE", f"/admin/announcement?announcement_id={later['id']}", tokens["support"], label="Console · delete an announcement")
    check("delete an announcement", st == 200, r)
    st, r = call("DELETE", f"/admin/broadcast?broadcast_id={push['id']}", tokens["support"], label="Console · cancel a scheduled broadcast")
    check("cancel a scheduled broadcast", st == 200, r)
    sql(f"update broadcast_notification_requests set processed=true where title='Push {SUF}'")
    st, r = call("POST", "/admin/broadcast", tokens["support"],
                 {"title": f"Sent {SUF}", "message": "m", "userType": "driver", "notificationType": "information"})
    sql(f"update broadcast_notification_requests set processed=true where title='Sent {SUF}'")
    sent_id = sql(f"select id from broadcast_notification_requests where title='Sent {SUF}'")
    st, r = call("DELETE", f"/admin/broadcast?broadcast_id={sent_id}", tokens["support"], label="Console · a sent broadcast cannot be taken back")
    check("a sent broadcast cannot be taken back", st == 400, r)
    st, r = call("DELETE", f"/admin/announcement?announcement_id={now['id']}", tokens["finance"])
    check("finance role cannot delete announcements", st in (401, 403), (st, r))

    print("== audit log")
    st, r = call("GET", "/admin/audit?action=admin.create", root)
    check("audit has admin.create", st == 200 and d(r, "entries") and all(e["action"] == "admin.create" for e in d(r, "entries")), r)
    st, r = call("GET", "/admin/audit?action=admin.login", root)
    check("audit has admin.login", st == 200 and d(r, "entries"), r)
    st, r = call("GET", "/admin/audit?action=complaint.&target_type=complaint", root, label="Console · audit log")
    check("audit has complaint actions with admin name",
          st == 200 and any(e["action"] == "complaint.reply" and e["adminUsername"] == f"qa_support_{SUF}" for e in d(r, "entries")), r)
    st, r = call("GET", f"/admin/audit?target_id={cid}", root)
    check("audit filters by target", st == 200 and d(r, "entries") and all(e["targetId"] == cid for e in d(r, "entries")), r)
    st, r = call("GET", "/admin/audit?action=settings.update", root)
    check("settings change recorded with before and after",
          st == 200 and any("commissionPercent: " in e["detail"] and "-> 12" in e["detail"] for e in d(r, "entries")), r)
    today = datetime.now(timezone.utc).strftime("%Y-%m-%d")
    st, r = call("GET", f"/admin/audit?from={today}&to={today}", root)
    check("audit date range", st == 200 and d(r, "entries"), r)
    st, r = call("GET", "/admin/audit?from=yesterday", root)
    check("bad date refused", st == 400, r)
    st, r = call("GET", "/admin/audit", tokens["support"], label="Console · support is refused the audit log")
    check("audit is super admin only", st == 403, r)

    # existing actions write audit lines
    st, r = call("PATCH", f"/admin/passenger/status?passenger_id={pid}", root, {"status": "active"})
    st, r = call("GET", f"/admin/audit?target_id={pid}", root)
    check("existing admin actions are audited", any(e["action"] == "passenger.status" for e in d(r, "entries") or []), r)

    print("== deleting an admin")
    st, r = call("DELETE", f"/admin/admin?admin_id={people['finance']}", root, label="Console · delete an admin")
    check("delete an admin", st == 200, r)
    check("their account is gone", sql(f"select count(*) from users where id='{people['finance']}'") == "0")
    st, r = call("GET", "/admin/audit?action=settings.update", root)
    check("their audit trail stays", any(e["adminId"] == people["finance"] for e in d(r, "entries") or []), r)
    st, r = call("DELETE", f"/admin/admin?admin_id={people['finance']}", root)
    check("deleting twice is refused", st == 400, r)

    os.makedirs(os.path.dirname(os.path.abspath(RECORD_PATH)), exist_ok=True)
    with open(RECORD_PATH, "w") as f:
        json.dump({"results": RECORDED}, f, indent=1)

    print(f"\n{len(PASS)} passed, {len(FAIL)} failed")
    for name in FAIL:
        print("  FAILED: " + name)
    sys.exit(1 if FAIL else 0)


if __name__ == "__main__":
    main()
