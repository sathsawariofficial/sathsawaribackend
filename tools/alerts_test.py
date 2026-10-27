#!/usr/bin/env python3
"""Place alerts: who actually gets told, and who should not.

A driver follows places and is pushed every new ride request starting or ending at
one; a passenger's device follows places and is pushed every new ride. The awkward
cases are the ones where the audience is decided from state that outlives the app
being open: a driver who logged out, a phone that changed hands, a role that was
switched off. Those are what this goes after.
"""
import datetime
import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.request

BASE = os.environ.get("SATH_BASE", "http://localhost:5107")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
DB = os.environ.get("QA_DB", "rideshare_qa")
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", "3001")
PLACE = f"Alertville {SUF}"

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
    out = subprocess.run(["psql", "-h", "localhost", "-U", "postgres", "-d", DB, "-tAc", q],
                         capture_output=True, text=True, env={**os.environ, "PGPASSWORD": "postgres"})
    return "ERR:" + out.stderr.strip() if out.returncode else out.stdout.strip()


def check(name, ok, detail=""):
    (PASS if ok else FAIL).append(name)
    print(("  ok   " if ok else "  FAIL ") + name + (("  — " + str(detail)[:260]) if not ok else ""))


def d(resp, *keys):
    cur = resp.get("data")
    for k in keys:
        if not isinstance(cur, dict):
            return None
        cur = cur.get(k)
    return cur


def M(n):
    return f"+9237{SUF}{n:04d}"


def section(t):
    print("\n" + "=" * 78 + "\n" + t + "\n" + "=" * 78)


def onboard(mobile, role, name, fcm=""):
    st, r = call("POST", f"/user/register/{role}", OPEN_TOKEN,
                 {"deviceId": "alerts", "mobile": mobile, "name": name, "gender": "male", "password": PW})
    call("POST", "/otp/verify", OPEN_TOKEN,
         {"mobile": mobile, "otp": d(r, "tempOTP"), "operation": "ACTIVATE_ROLE_" + role.upper()})
    body = {"deviceId": "alerts", "mobile": mobile, "password": PW}
    if fcm:
        body["fcm"] = fcm
    st, r = call("POST", "/user/login", OPEN_TOKEN, body)
    return d(r, "sessionId"), d(r, "user", "id")


# who the server would actually push a driver alert to, exactly as
# database.GetPlaceAlertRecipients selects them
def driver_audience(place):
    return sql(f"""SELECT count(*) FROM place_notification_settings s
      JOIN users u ON u.id = s.user_id AND u.status = 'active'
      JOIN user_roles r ON r.user_id = s.user_id AND r.role = 'driver' AND r.status = 'active'
      JOIN user_fcms f ON f.user_id = s.user_id AND f.fcm <> ''
      WHERE s.user_type = 'driver' AND s.enabled = true AND s.places && ARRAY['{place.lower()}']""")


def passenger_audience(place):
    return sql(f"""SELECT count(*) FROM place_notification_settings s
      WHERE s.user_type = 'passenger' AND s.enabled = true AND s.fcm <> ''
        AND s.places && ARRAY['{place.lower()}']""")


# =============================================================================
section("Y · a driver hears about ride requests at the places they follow")
# =============================================================================
drv_m = M(1)
DRV, DRV_ID = onboard(drv_m, "driver", "Alert Driver", fcm=f"fcm-driver-{SUF}")
st, r = call("PUT", "/driver/notification/settings", DRV, {"enabled": True, "places": [PLACE]})
check("Y1 a driver can follow a place", st == 200, (st, r))
check("Y1 the setting is stored against their account",
      sql(f"SELECT user_id FROM place_notification_settings WHERE user_id='{DRV_ID}'") == DRV_ID)
check("Y1 their device token was kept at login",
      sql(f"SELECT fcm FROM user_fcms WHERE user_id='{DRV_ID}'") == f"fcm-driver-{SUF}")
check("Y2 they are in the audience for that place", driver_audience(PLACE) == "1", driver_audience(PLACE))

st, r = call("GET", "/driver/notification/settings", DRV)
check("Y3 they can read their setting back", st == 200 and d(r, "enabled") is True, (st, r))

# =============================================================================
section("Z · a passenger's DEVICE hears about rides, with or without an account")
# =============================================================================
device = f"device-{SUF}"
st, r = call("PUT", "/passenger/notification/settings", OPEN_TOKEN,
             {"deviceId": device, "fcm": f"fcm-device-{SUF}", "enabled": True, "places": [PLACE]})
check("Z1 a device with no account at all can follow a place", st == 200, (st, r))
check("Z1 and is in the passenger audience", passenger_audience(PLACE) == "1", passenger_audience(PLACE))
st, r = call("GET", f"/passenger/notification/settings?device_id={device}", OPEN_TOKEN)
check("Z2 the device can read its setting back", st == 200 and d(r, "enabled") is True, (st, r))

# =============================================================================
section("AA · a driver who logged out")
# =============================================================================
before = driver_audience(PLACE)
st, r = call("GET", "/user/logout", DRV)
check("AA1 the driver logs out", st == 200, (st, r))
st, _ = call("GET", "/driver/info", DRV)
check("AA1 and their session really is over", st in (401, 403), st)

after = driver_audience(PLACE)
check("AA2 a logged out driver is NOT pushed ride requests any more",
      after == "0",
      f"audience was {before} before logging out and is {after} after — their fcm row survives logout")

# signing back in must put them back in the audience
st, r = call("POST", "/user/login", OPEN_TOKEN,
             {"deviceId": "alerts", "mobile": drv_m, "password": PW, "fcm": f"fcm-driver-{SUF}"})
DRV = d(r, "sessionId")
check("AA3 signing back in restores their alerts", driver_audience(PLACE) == "1", driver_audience(PLACE))
check("AA3 and their places were remembered",
      sql(f"SELECT enabled FROM place_notification_settings WHERE user_id='{DRV_ID}'") == "t")

# =============================================================================
section("AB · a phone that changes hands")
# =============================================================================
shared_fcm = f"fcm-shared-{SUF}"
a_m, b_m = M(2), M(3)
A_TOK, A_ID = onboard(a_m, "driver", "Phone Owner A", fcm=shared_fcm)
call("PUT", "/driver/notification/settings", A_TOK, {"enabled": True, "places": [PLACE]})
check("AB0 driver A follows the place from this phone", driver_audience(PLACE) == "2", driver_audience(PLACE))

# A logs out and hands the phone to B, who signs in with the same device token
call("GET", "/user/logout", A_TOK)
B_TOK, B_ID = onboard(b_m, "driver", "Phone Owner B", fcm=shared_fcm)
call("PUT", "/driver/notification/settings", B_TOK, {"enabled": True, "places": [PLACE]})

holders = sql(f"SELECT count(*) FROM user_fcms WHERE fcm='{shared_fcm}'")
check("AB1 one device token belongs to exactly one account",
      holders == "1",
      f"{holders} accounts hold the same fcm — the phone would get alerts for whoever used it before")

leaked = sql(f"""SELECT count(*) FROM place_notification_settings s
  JOIN user_fcms f ON f.user_id = s.user_id AND f.fcm = '{shared_fcm}'
  WHERE s.user_type='driver' AND s.enabled = true AND s.user_id <> '{B_ID}'""")
check("AB2 the previous owner's alerts do not reach the new owner's phone",
      leaked == "0",
      f"{leaked} setting(s) belonging to somebody else still point at this phone")

# =============================================================================
section("AC · a driver who stopped driving")
# =============================================================================
c_m = M(4)
C_TOK, C_ID = onboard(c_m, "driver", "Quitting Driver", fcm=f"fcm-quit-{SUF}")
call("PUT", "/driver/notification/settings", C_TOK, {"enabled": True, "places": [PLACE]})
base = int(driver_audience(PLACE))
check("AC0 they are in the audience", base >= 1, base)

# they take up riding too, so switching driving off is allowed
call("POST", "/user/register/passenger", OPEN_TOKEN,
     {"deviceId": "alerts", "mobile": c_m, "name": "Quitting Driver", "gender": "male", "password": PW})
st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "alerts", "mobile": c_m, "password": PW, "fcm": f"fcm-quit-{SUF}"})
C_TOK = d(r, "sessionId")
call("PATCH", "/user/role/status", C_TOK, {"role": "driver", "status": "inactive"})
check("AC1 switching driving off takes them out of the audience",
      int(driver_audience(PLACE)) == base - 1, driver_audience(PLACE))

call("PATCH", "/user/role/status", C_TOK, {"role": "driver", "status": "active"})
check("AC2 switching it back on puts them back", int(driver_audience(PLACE)) == base, driver_audience(PLACE))

# giving the role up entirely must take the setting with it
call("POST", "/driver/pin", C_TOK, {"pin": "272727"})
st, r = call("DELETE", "/driver/delete", C_TOK, {"pin": "272727"})
check("AC3 giving up driving is accepted", st == 200, (st, r))
check("AC4 and their place setting goes with the role",
      sql(f"SELECT count(*) FROM place_notification_settings WHERE user_id='{C_ID}' AND user_type='driver'") == "0",
      sql(f"SELECT count(*) FROM place_notification_settings WHERE user_id='{C_ID}' AND user_type='driver'"))
check("AC4 so they are out of the audience", int(driver_audience(PLACE)) == base - 1, driver_audience(PLACE))

# =============================================================================
section("AD · the alerts actually fire end to end")
# =============================================================================
# place alerts are never written to the database on purpose, so the server log is the
# only place the fan-out leaves a mark. When there is no log to read the assertion is
# skipped out loud rather than passing quietly or failing for the wrong reason.
log = os.environ.get("SERVER_LOG", "")
have_log = bool(log) and os.path.exists(log)


def alert_lines():
    if not have_log:
        return []
    with open(log, errors="replace") as f:
        return [l for l in f if "place alert" in l]


before_lines = len(alert_lines())

# a passenger posts a ride request starting at the followed place: drivers hear it
soon = (datetime.date.today() + datetime.timedelta(days=3)).isoformat()
st, r = call("POST", "/passenger/ride/request", OPEN_TOKEN, {
    "startDatetime": f"{soon} 08:00:00", "estimatedEndDatetime": f"{soon} 09:00:00",
    "numberOfSeats": 2, "startLocation": PLACE, "endLocation": "Somewhere Else",
    "routeDetails": "posted by the alerts suite", "contactNumber": M(9)})
check("AD1 a ride request at the followed place is accepted", st == 200, (st, r))

time.sleep(2)
if not have_log:
    print(f"  skip AD2 fan-out not checked, no readable server log at {log or '(SERVER_LOG unset)'}")
else:
    fired = alert_lines()[before_lines:]
    req_alerts = [l for l in fired if "ride_request_place_alert" in l]
    check("AD2 it fanned out a ride request alert", len(req_alerts) >= 1,
          "no 'ride_request_place_alert' line in the server log")
    if req_alerts:
        print("      " + req_alerts[-1].strip()[-90:])

print("\n" + "=" * 78)
print(f"RESULT: {len(PASS)} passed, {len(FAIL)} failed")
if FAIL:
    print("\nFAILED:")
    for f in FAIL:
        print("  - " + f)
print("=" * 78)
sys.exit(1 if FAIL else 0)
