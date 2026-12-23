#!/usr/bin/env python3
"""Second pass: what the database looks like after the api has been used, and the
races and leftovers an api-only test cannot see."""
import json
import os
import subprocess
import sys
import threading
import urllib.error
import urllib.request

BASE = os.environ.get("SATH_BASE", "http://localhost:5107")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
DB = os.environ.get("QA_DB", "rideshare_qa")
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", "8001")

PASS, FAIL = [], []


def call(method, path, token, body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(API + path, data=data, method=method)
    req.add_header("Authorization", "Bearer " + token)
    if data:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=25) as r:
            return r.status, json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw or b"{}")
        except Exception:
            return e.code, {"raw": raw.decode(errors="replace")}


def sql(q):
    out = subprocess.run(
        ["psql", "-h", "localhost", "-U", "postgres", "-d", DB, "-tAc", q],
        capture_output=True, text=True, env={**os.environ, "PGPASSWORD": "postgres"})
    if out.returncode != 0:
        return "ERR:" + out.stderr.strip()
    return out.stdout.strip()


def check(name, ok, detail=""):
    (PASS if ok else FAIL).append(name)
    print(("  ok   " if ok else "  FAIL ") + name + (("  — " + str(detail)[:240]) if not ok else ""))


def d(resp, *keys):
    cur = resp.get("data")
    for k in keys:
        if not isinstance(cur, dict):
            return None
        cur = cur.get(k)
    return cur


def M(n):
    return f"+9232{SUF}{n:04d}"


def register(mobile, role, name="QA", gender="male", password=PW):
    return call("POST", f"/user/register/{role}", OPEN_TOKEN,
                {"deviceId": "qa", "mobile": mobile, "name": name, "gender": gender, "password": password})


def onboard(mobile, role, name="QA", fcm=""):
    st, r = register(mobile, role, name)
    call("POST", "/otp/verify", OPEN_TOKEN,
         {"mobile": mobile, "otp": d(r, "tempOTP"), "operation": "ACTIVATE_ROLE_" + role.upper()})
    body = {"deviceId": "qa", "mobile": mobile, "password": PW}
    if fcm:
        body["fcm"] = fcm
    st, r = call("POST", "/user/login", OPEN_TOKEN, body)
    return d(r, "sessionId"), d(r, "user", "id")


def section(t):
    print("\n" + "=" * 78 + "\n" + t + "\n" + "=" * 78)


# =============================================================================
section("L · what giving up driving takes with it")
# =============================================================================
a = M(1)
tok, uid = onboard(a, "driver", "Vehicle Owner")
register(a, "passenger", "Vehicle Owner")
st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": a, "password": PW})
tok = d(r, "sessionId")
call("POST", "/driver/pin", tok, {"pin": "202020"})
st, r = call("POST", "/vehicle/register", tok,
             {"vehicleNumber": f"QA-{SUF}-1", "vehicleInfo": "Van", "numberOfSeats": 6,
              "hasAC": True, "hasHeating": False, "pin": "202020"})
check("L0 the vehicle registers", st == 200, (st, r))

check("L1 a driver profile exists", sql(f"SELECT count(*) FROM driver_profiles WHERE user_id='{uid}'") == "1")
check("L1 with the pin set", sql(f"SELECT pin <> '' FROM driver_profiles WHERE user_id='{uid}'") == "t")
check("L1 and a vehicle", sql(f"SELECT count(*) FROM vehicles WHERE driver_id='{uid}'") == "1")

st, r = call("DELETE", "/driver/delete", tok, {"pin": "202020"})
check("L2 giving up driving is accepted", st == 200, (st, r))
check("L2 the driver profile is gone", sql(f"SELECT count(*) FROM driver_profiles WHERE user_id='{uid}'") == "0")
check("L2 the driver role is gone", sql(f"SELECT count(*) FROM user_roles WHERE user_id='{uid}' AND role='driver'") == "0")
check("L2 the vehicle is archived, not orphaned",
      sql(f"SELECT count(*) FROM vehicles WHERE driver_id='{uid}'") == "0" and
      int(sql(f"SELECT count(*) FROM del_vehicles WHERE driver_id='{uid}'")) >= 1,
      (sql(f"SELECT count(*) FROM vehicles WHERE driver_id='{uid}'"),
       sql(f"SELECT count(*) FROM del_vehicles WHERE driver_id='{uid}'")))
check("L2 the person survives", sql(f"SELECT count(*) FROM users WHERE id='{uid}'") == "1")
check("L2 with the riding role", sql(f"SELECT count(*) FROM user_roles WHERE user_id='{uid}' AND role='passenger'") == "1")
check("L2 and their mobile is NOT freed", sql(f"SELECT mobile FROM users WHERE id='{uid}'") == a)

# picking driving back up must start clean, not resurrect the old pin
st, r = call("POST", "/user/role", tok, {"role": "driver"})
check("L3 they can take driving up again", st == 200, (st, r))
check("L3 with a fresh blank pin",
      sql(f"SELECT coalesce(pin,'') = '' FROM driver_profiles WHERE user_id='{uid}'") == "t",
      sql(f"SELECT pin FROM driver_profiles WHERE user_id='{uid}'"))
check("L3 and the same account id", sql(f"SELECT count(*) FROM users WHERE id='{uid}'") == "1")

# =============================================================================
section("M · the archive records what was lost")
# =============================================================================
b = M(2)
tok_b, uid_b = onboard(b, "passenger", "Solo Rider")
st, r = call("DELETE", "/passenger/delete", tok_b)
check("M1 giving up the only role is accepted", st == 200, (st, r))
check("M1 the account is archived", sql(f"SELECT count(*) FROM del_users WHERE id='{uid_b}'") == "1")
check("M1 with the number prefixed so it is free again",
      sql(f"SELECT mobile LIKE 'DEL_%' FROM del_users WHERE id='{uid_b}'") == "t")
check("M2 and the archive records which roles they held",
      sql(f"SELECT roles FROM del_users WHERE id='{uid_b}'") == "passenger",
      "roles column = " + repr(sql(f"SELECT roles FROM del_users WHERE id='{uid_b}'")))

# somebody who held two roles and gave up both
c = M(3)
tok_c, uid_c = onboard(c, "driver", "Two Hats")
register(c, "passenger", "Two Hats")
st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": c, "password": PW})
tok_c = d(r, "sessionId")
call("POST", "/driver/pin", tok_c, {"pin": "212121"})
call("DELETE", "/passenger/delete", tok_c)
call("DELETE", "/driver/delete", tok_c, {"pin": "212121"})
check("M3 giving up both roles archives the account", sql(f"SELECT count(*) FROM del_users WHERE id='{uid_c}'") == "1")
check("M3 and the archive names the last role held",
      sql(f"SELECT roles FROM del_users WHERE id='{uid_c}'") != "",
      "roles column = " + repr(sql(f"SELECT roles FROM del_users WHERE id='{uid_c}'")))

# =============================================================================
section("N · notifications are addressed by role name")
# =============================================================================
bad = sql("SELECT count(*) FROM notification_requests WHERE user_type NOT IN ('driver','passenger','admin','agent','')")
check("N1 no notification carries a stale numeric user_type", bad == "0", bad)
bad2 = sql("SELECT count(*) FROM place_notification_settings WHERE user_type NOT IN ('driver','passenger')")
check("N2 no place setting carries a stale numeric user_type", bad2 == "0", bad2)
bad3 = sql("SELECT count(*) FROM broadcast_notification_requests WHERE user_type NOT IN ('driver','passenger','')")
check("N3 no broadcast carries a stale numeric user_type", bad3 == "0", bad3)

# a notification must reach the account, so it must name a user that exists
orphan = sql("""SELECT count(*) FROM notification_requests n
  WHERE n.user_id <> ''
    AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id=n.user_id)
    AND NOT EXISTS (SELECT 1 FROM del_users x WHERE x.id=n.user_id)""")
check("N4 every notification names a person who exists or is archived", orphan == "0", orphan)

# =============================================================================
section("O · two registrations of one number, at the same time")
# =============================================================================
race_mobile = M(4)
results = []


def racer():
    results.append(register(race_mobile, "driver", "Racer"))


threads = [threading.Thread(target=racer) for _ in range(6)]
for t in threads:
    t.start()
for t in threads:
    t.join()

rows = sql(f"SELECT count(*) FROM users WHERE mobile='{race_mobile}'")
check("O1 six simultaneous registrations make exactly one account", rows == "1",
      f"{rows} accounts, statuses {[s for s, _ in results]}")
roles = sql(f"SELECT count(*) FROM user_roles r JOIN users u ON u.id=r.user_id WHERE u.mobile='{race_mobile}'")
check("O2 and exactly one role row", roles == "1", roles)
profiles = sql(f"SELECT count(*) FROM driver_profiles p JOIN users u ON u.id=p.user_id WHERE u.mobile='{race_mobile}'")
check("O3 and exactly one driver profile", profiles == "1", profiles)

# the same race on adding a role to an account that already exists
race2 = M(5)
tok_r, uid_r = onboard(race2, "driver", "Racer Two")
add_results = []


def adder():
    add_results.append(call("POST", "/user/role", tok_r, {"role": "passenger"}))


threads = [threading.Thread(target=adder) for _ in range(6)]
for t in threads:
    t.start()
for t in threads:
    t.join()
prole = sql(f"SELECT count(*) FROM user_roles WHERE user_id='{uid_r}' AND role='passenger'")
check("O4 six simultaneous role adds make exactly one role row", prole == "1",
      f"{prole} rows, statuses {[s for s, _ in add_results]}")

# =============================================================================
section("P · place alerts follow the role, not just the account")
# =============================================================================
e = M(6)
tok_e, uid_e = onboard(e, "driver", "Follower", fcm="qa-fcm-token")
st, r = call("PUT", "/driver/notification/settings", tok_e,
             {"enabled": True, "places": ["Bahria Town"]})
check("P1 a driver can follow a place", st == 200, (st, r))
check("P1 the setting is keyed to the account and the role",
      sql(f"SELECT user_type FROM place_notification_settings WHERE user_id='{uid_e}'") == "driver",
      sql(f"SELECT user_type FROM place_notification_settings WHERE user_id='{uid_e}'"))
check("P1 and their fcm was stored", sql(f"SELECT count(*) FROM user_fcms WHERE user_id='{uid_e}' AND fcm<>''") == "1")

# switching driving off must take them out of the driver alert audience. They pick up
# riding first because an account is not allowed to switch off the last thing it does.
register(e, "passenger", "Follower")
st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": e, "password": PW})
tok_e = d(r, "sessionId")
st, r = call("PATCH", "/user/role/status", tok_e, {"role": "driver", "status": "inactive"})
check("P2 switching driving off is allowed once they also ride", st == 200, (st, r))
reachable = sql(f"""SELECT count(*) FROM place_notification_settings s
  JOIN users u ON u.id = s.user_id AND u.status='active'
  JOIN user_roles r ON r.user_id = s.user_id AND r.role='driver' AND r.status='active'
  JOIN user_fcms f ON f.user_id = s.user_id AND f.fcm <> ''
  WHERE s.user_id='{uid_e}' AND s.enabled = true""")
check("P2 a switched off driver is no longer in the alert audience", reachable == "0", reachable)

# =============================================================================
section("Q · admin deletion of a person")
# =============================================================================
st, r = call("POST", "/admin/login", OPEN_TOKEN,
             {"username": os.environ.get("SATH_ADMIN_USER", "twssawari"),
              "password": os.environ.get("SATH_ADMIN_PASSWORD", "vR7!xK2@pQ9#Lm4$Zw8^Ty1&Nc5*Hs3%Df6!Ba")})
admin_tok = d(r, "sessionId")

f = M(7)
tok_f, uid_f = onboard(f, "passenger", "Admin Deletes Me")
st, r = call("DELETE", f"/admin/passenger?passenger_id={uid_f}", admin_tok)
check("Q1 an admin can remove a passenger", st == 200, (st, r))
check("Q1 the account is gone", sql(f"SELECT count(*) FROM users WHERE id='{uid_f}'") == "0")
check("Q1 and archived", sql(f"SELECT count(*) FROM del_users WHERE id='{uid_f}'") == "1")
st, r = call("GET", "/user/info", tok_f)
check("Q1 their live token stops working", st in (401, 403), (st, r))

# a person who also drives must keep their account when the admin removes the rider
g = M(8)
tok_g, uid_g = onboard(g, "driver", "Admin Halves Me")
register(g, "passenger", "Admin Halves Me")
st, r = call("DELETE", f"/admin/passenger?passenger_id={uid_g}", admin_tok)
check("Q2 removing the rider half is accepted", st == 200, (st, r))
check("Q2 the account survives because they still drive",
      sql(f"SELECT count(*) FROM users WHERE id='{uid_g}'") == "1",
      sql(f"SELECT count(*) FROM users WHERE id='{uid_g}'"))
check("Q2 with only the driver role left",
      sql(f"SELECT string_agg(role,',' ORDER BY role) FROM user_roles WHERE user_id='{uid_g}'") == "driver",
      sql(f"SELECT string_agg(role,',' ORDER BY role) FROM user_roles WHERE user_id='{uid_g}'"))
st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": g, "password": PW})
check("Q2 and they can still sign in to drive", st == 200, (st, r))

# =============================================================================
section("R · the whole database, after all of that")
# =============================================================================
checks = [
    ("orphan roles", "SELECT count(*) FROM user_roles r WHERE NOT EXISTS (SELECT 1 FROM users u WHERE u.id=r.user_id)"),
    ("accounts with no role", "SELECT count(*) FROM users u WHERE NOT EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id=u.id)"),
    ("driver profiles without the role", "SELECT count(*) FROM driver_profiles p WHERE NOT EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id=p.user_id AND r.role='driver')"),
    ("passenger profiles without the role", "SELECT count(*) FROM passenger_profiles p WHERE NOT EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id=p.user_id AND r.role='passenger')"),
    ("driver roles without a profile", "SELECT count(*) FROM user_roles r WHERE r.role='driver' AND NOT EXISTS (SELECT 1 FROM driver_profiles p WHERE p.user_id=r.user_id)"),
    ("passenger roles without a profile", "SELECT count(*) FROM user_roles r WHERE r.role='passenger' AND NOT EXISTS (SELECT 1 FROM passenger_profiles p WHERE p.user_id=r.user_id)"),
    ("fcms of accounts that are gone", "SELECT count(*) FROM user_fcms f WHERE NOT EXISTS (SELECT 1 FROM users u WHERE u.id=f.user_id)"),
    ("vehicles of drivers that are gone", "SELECT count(*) FROM vehicles v WHERE NOT EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id=v.driver_id AND r.role='driver')"),
    ("active rides of drivers that are gone", "SELECT count(*) FROM rides d WHERE d.is_active AND NOT EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id=d.driver_id AND r.role='driver')"),
    ("duplicate mobiles", "SELECT count(*) FROM (SELECT mobile FROM users WHERE mobile IS NOT NULL GROUP BY mobile HAVING count(*)>1) x"),
    ("duplicate (user, role) pairs", "SELECT count(*) FROM (SELECT user_id, role FROM user_roles GROUP BY user_id, role HAVING count(*)>1) x"),
]
for name, q in checks:
    got = sql(q)
    check("R · " + name + " = 0", got == "0", got)

print("\n" + "=" * 78)
print(f"RESULT: {len(PASS)} passed, {len(FAIL)} failed")
if FAIL:
    print("\nFAILED:")
    for f_ in FAIL:
        print("  - " + f_)
print("=" * 78)
sys.exit(1 if FAIL else 0)
