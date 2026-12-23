#!/usr/bin/env python3
"""End to end tests for the driver verified badge.

A driver asks to be verified, an admin approves, rejects or later revokes, and the
badge follows from the approved requests. This goes after the lifecycle (apply,
withdraw, reject, approve, revoke, reapply), who may do what, the badge showing where
riders and the console look, the races (two applications, an approve against a
reject), and the request being archived when the driver gives driving up.
"""
import concurrent.futures
import datetime
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request

BASE = os.environ.get("SATH_BASE", "http://localhost:5000")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
DB = os.environ.get("QA_DB", "rideshare")
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", "8001")

PASS, FAIL = [], []


def call(method, path, token, body=None):
    url = API + path
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, data=data, method=method)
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


def section(title):
    print("\n" + "=" * 78 + "\n" + title + "\n" + "=" * 78)


def M(n):
    return f"+9231{SUF}{n:04d}"


def onboard(mobile, role, name, gender="male", fcm=""):
    st, r = call("POST", f"/user/register/{role}", OPEN_TOKEN,
                 {"deviceId": "qa", "mobile": mobile, "name": name, "gender": gender, "password": PW})
    call("POST", "/otp/verify", OPEN_TOKEN,
         {"mobile": mobile, "otp": d(r, "tempOTP"), "operation": "ACTIVATE_ROLE_" + role.upper()})
    body = {"deviceId": "qa", "mobile": mobile, "password": PW}
    if fcm:
        body["fcm"] = fcm
    st, r = call("POST", "/user/login", OPEN_TOKEN, body)
    return d(r, "sessionId"), d(r, "user", "id")


def with_vehicle(token, tag, pin):
    call("POST", "/driver/pin", token, {"pin": pin})
    st, r = call("POST", "/vehicle/register", token,
                 {"vehicleNumber": f"VF-{SUF}-{tag}", "vehicleInfo": "Corolla", "numberOfSeats": 4,
                  "hasAC": True, "hasHeating": False, "pin": pin})
    return d(r, "vehicleId")


def apply(token, body=None):
    return call("POST", "/driver/verification", token, body)


def status(token):
    return call("GET", "/driver/verification", token)


def decide(admin, request_id, action, note=""):
    body = {"action": action}
    if note:
        body["note"] = note
    return call("PATCH", f"/admin/verification?request_id={request_id}", admin, body)


def notice_types(user_id):
    import time
    time.sleep(1.5)  # the worker stores them off a queue
    return sql(f"SELECT coalesce(string_agg(notification_type, ',' ORDER BY created_at), '') "
               f"FROM notification_requests WHERE user_id='{user_id}'")


st, r = call("POST", "/admin/login", OPEN_TOKEN,
             {"username": os.environ.get("SATH_ADMIN_USER", "sathsawariTesting"),
              "password": os.environ.get("SATH_ADMIN_PASSWORD", "Sathsawari@admin.2026_")})
ADMIN = d(r, "sessionId")
check("00 the admin signs in", bool(ADMIN), (st, r))

# =============================================================================
section("A · who may ask, and the starting position")
# =============================================================================
ada_m = M(1)
ADA, ADA_ID = onboard(ada_m, "driver", "Ada Driver", fcm="qa-fcm-ada")
PAX, PAX_ID = onboard(M(2), "passenger", "Pax Rider")

st, r = status(ADA)
check("A1 a new driver is not verified", st == 200 and d(r, "verified") is False, (st, r))
check("A1 and may apply", d(r, "canApply") is True, r)
check("A1 and has no request yet", d(r, "request") is None, r)

st, r = call("GET", "/driver/info", ADA)
check("A2 /driver/info carries the badge, off", d(r, "driverDetails", "verified") is False, r)
st, r = call("GET", "/user/info", ADA)
check("A2 /user/info carries it too", d(r, "user", "driver", "verified") is False, r)

check("A3 a passenger cannot ask", call("POST", "/driver/verification", PAX, {})[0] in (401, 403),
      call("POST", "/driver/verification", PAX, {}))
check("A3 nor look", call("GET", "/driver/verification", PAX)[0] in (401, 403))
check("A4 a driver cannot reach the console list", call("GET", "/admin/verifications", ADA)[0] in (401, 403))
check("A4 nor decide", call("PATCH", "/admin/verification?request_id=x", ADA, {"action": "approve"})[0] in (401, 403))
check("A5 the open token cannot ask", call("POST", "/driver/verification", OPEN_TOKEN, {})[0] in (401, 403))

# =============================================================================
section("B · applying")
# =============================================================================
st, r = apply(ADA, {"kind": "kyc"})
check("B1 an unknown kind is refused", st == 400, (st, r))
st, r = apply(ADA, {"message": "<script>alert(1)</script>"})
check("B2 markup in the message is refused", st == 400, (st, r))
st, r = apply(ADA, {"message": "x" * 301})
check("B3 a very long message is refused", st == 400, (st, r))
check("B4 none of those left a request behind",
      sql(f"SELECT count(*) FROM verification_requests WHERE user_id='{ADA_ID}'") == "0")

st, r = apply(ADA)
check("B5 a bare POST (no body) applies", st == 200 and d(r, "request", "status") == "pending", (st, r))
REQ1 = d(r, "request", "id")
check("B5 for the identity kind", d(r, "request", "kind") == "identity", r)
check("B5 and they cannot apply again meanwhile", d(r, "canApply") is False, r)
st, r = apply(ADA, {"message": "second"})
check("B6 a second application while one waits is refused", st == 400, (st, r))
check("B6 and says so", "waiting" in str(r.get("message", "")).lower(), r.get("message"))
check("B6 still exactly one open request",
      sql(f"SELECT count(*) FROM verification_requests WHERE user_id='{ADA_ID}' AND status='pending'") == "1")

# =============================================================================
section("C · the console sees it")
# =============================================================================
st, r = call("GET", "/admin/verifications", ADMIN)
rows = d(r, "verifications") or []
mine = [x for x in rows if x["id"] == REQ1]
check("C1 the pending list carries the request", st == 200 and len(mine) == 1, (st, r))
check("C1 with who is asking", mine and mine[0]["userName"] == "Ada Driver" and mine[0]["userMobile"] == ada_m, mine)
check("C1 and no documents yet", mine and mine[0]["documents"] == [], mine)
check("C1 totalPages is present", d(r, "totalPages") is not None, r)
check("C2 a bad status filter is refused", call("GET", "/admin/verifications?status=nope", ADMIN)[0] == 400)
check("C2 as is an unknown kind", call("GET", "/admin/verifications?kind=nope", ADMIN)[0] == 400)
check("C3 status=all works", call("GET", "/admin/verifications?status=all", ADMIN)[0] == 200)
check("C3 status=approved is empty of this one",
      REQ1 not in [x["id"] for x in (d(call("GET", "/admin/verifications?status=approved", ADMIN)[1], "verifications") or [])])

# =============================================================================
section("D · withdrawing")
# =============================================================================
BEN, BEN_ID = onboard(M(3), "driver", "Ben Other")
st, r = call("DELETE", f"/driver/verification?request_id={REQ1}", BEN)
check("D1 another driver cannot withdraw it", st == 400, (st, r))
check("D1 and it still waits", sql(f"SELECT status FROM verification_requests WHERE id='{REQ1}'") == "pending")
check("D2 a malformed id is refused", call("DELETE", "/driver/verification?request_id=zz", ADA)[0] == 400)
st, r = call("DELETE", f"/driver/verification?request_id={REQ1}", ADA)
check("D3 the owner withdraws it", st == 200 and d(r, "request", "status") == "withdrawn", (st, r))
check("D3 and may apply again", d(r, "canApply") is True, r)
st, r = call("DELETE", f"/driver/verification?request_id={REQ1}", ADA)
check("D4 withdrawing twice is refused", st == 400, (st, r))
st, r = decide(ADMIN, REQ1, "approve")
check("D5 a withdrawn request cannot be approved", st == 400, (st, r))
check("D5 so nobody got a badge", sql(f"SELECT verified FROM driver_profiles WHERE user_id='{ADA_ID}'") == "f")

# =============================================================================
section("E · rejecting")
# =============================================================================
st, r = apply(ADA, {"message": "Please verify me"})
REQ2 = d(r, "request", "id")
check("E1 reapplying after a withdrawal works", st == 200 and REQ2 != REQ1, (st, r))
check("E1 and keeps the message", d(r, "request", "message") == "Please verify me", r)

st, r = decide(ADMIN, REQ2, "reject")
check("E2 rejecting needs a reason", st == 400, (st, r))
st, r = decide(ADMIN, REQ2, "maybe")
check("E3 an unknown action is refused", st == 400, (st, r))
st, r = decide(ADMIN, "not-an-id", "approve")
check("E4 a malformed request id is refused", st == 400, (st, r))
st, r = decide(ADMIN, "00000000-0000-0000-0000-000000000000", "approve")
check("E5 an unknown request is refused", st == 400, (st, r))
st, r = decide(ADMIN, REQ2, "reject", "Photo is not clear")
check("E6 reject with a reason works", st == 200, (st, r))
st, r = status(ADA)
check("E7 the driver sees it was rejected", d(r, "request", "status") == "rejected", r)
check("E7 with the reason", d(r, "request", "reviewNote") == "Photo is not clear", r)
check("E7 still not verified, and may try again", d(r, "verified") is False and d(r, "canApply") is True, r)
st, r = decide(ADMIN, REQ2, "approve")
check("E8 an answered request cannot be answered again", st == 400, (st, r))
st, r = decide(ADMIN, REQ2, "revoke", "no")
check("E8 nor revoked, it was never approved", st == 400, (st, r))
check("E9 the reviewer is recorded",
      sql(f"SELECT reviewed_by <> '' AND reviewed_at IS NOT NULL FROM verification_requests WHERE id='{REQ2}'") == "t")
check("E10 the driver was told", "verification_decision" in notice_types(ADA_ID), notice_types(ADA_ID))

# =============================================================================
section("F · approving, and the badge where people look")
# =============================================================================
st, r = apply(ADA)
REQ3 = d(r, "request", "id")
VEH = with_vehicle(ADA, "A", "202020")
D1 = (datetime.date.today() + datetime.timedelta(days=3)).isoformat()


def new_ride(token, vehicle, start="09:00:00", end="10:00:00", place="Saddar"):
    return call("POST", "/ride/create", token, {
        "vehicleId": vehicle, "startDatetime": f"{D1} {start}", "estimatedEndDatetime": f"{D1} {end}",
        "numberOfSeats": 3, "startLocation": f"{place} Verification Start", "endLocation": "Faizabad Verification End",
        "routePoints": [], "routeDetails": "direct", "fare": 300, "makeTemplate": False,
        "isRecurring": False, "frequency": 1})


st, r = new_ride(ADA, VEH)
RIDE = d(r, "id")
check("F0 the driver has a ride to show the badge on", st == 200 and bool(RIDE), (st, r))
st, r = call("GET", f"/ride?ride_id={RIDE}", PAX)
check("F1 before approval a rider sees no badge", st == 200 and d(r, "ride", "driverVerified") in (None, False), (st, r))

st, r = decide(ADMIN, REQ3, "approve")
check("F2 the admin approves", st == 200, (st, r))
st, r = status(ADA)
check("F3 the driver is verified", d(r, "verified") is True and d(r, "request", "status") == "approved", r)
check("F3 with a date", bool(d(r, "verifiedAt")), r)
check("F3 and cannot apply any more", d(r, "canApply") is False, r)
st, r = apply(ADA)
check("F4 a verified driver applying is refused", st == 400 and "already verified" in str(r.get("message", "")).lower(), (st, r))
check("F5 /driver/info shows the badge", d(call("GET", "/driver/info", ADA)[1], "driverDetails", "verified") is True)
check("F5 /user/info too", d(call("GET", "/user/info", ADA)[1], "user", "driver", "verified") is True)
st, r = call("GET", f"/ride?ride_id={RIDE}", PAX)
check("F6 a rider now sees the badge on the ride", d(r, "ride", "driverVerified") is True, r)
st, r = call("GET", "/driver/rides?status=all", ADA)
check("F6 and the driver on their own list",
      any(x.get("driverVerified") is True for x in (d(r, "rides") or [])), r)
st, r = call("GET", "/ride/filtered?start_location=Saddar%20Verification&end_location=Faizabad%20Verification", PAX)
found = [x for x in (d(r, "rides") or []) if x.get("id") == RIDE]
check("F7 search results carry it", st == 200 and found and found[0].get("driverVerified") is True, (st, r))
st, r = call("GET", "/admin/drivers", ADMIN)
row = [x for x in (d(r, "drivers") or []) if x["id"] == ADA_ID]
check("F8 the console's driver list shows it", row and row[0].get("verified") is True, row)
check("F9 the approval was announced", "verification_decision" in notice_types(ADA_ID))
check("F10 the badge column agrees with the request",
      sql(f"SELECT verified AND verified_at IS NOT NULL FROM driver_profiles WHERE user_id='{ADA_ID}'") == "t")

# =============================================================================
section("G · revoking")
# =============================================================================
st, r = decide(ADMIN, REQ3, "revoke")
check("G1 revoking needs a reason", st == 400, (st, r))
st, r = decide(ADMIN, REQ3, "revoke", "Licence expired")
check("G2 revoking works", st == 200, (st, r))
st, r = status(ADA)
check("G3 the badge is gone", d(r, "verified") is False and d(r, "request", "status") == "revoked", r)
check("G3 with the reason", d(r, "request", "reviewNote") == "Licence expired", r)
check("G3 and no date left", d(r, "verifiedAt") is None, r)
check("G3 they may apply again", d(r, "canApply") is True, r)
st, r = call("GET", f"/ride?ride_id={RIDE}", PAX)
check("G4 riders stop seeing it", d(r, "ride", "driverVerified") in (None, False), r)
check("G5 the column is off and cleared",
      sql(f"SELECT NOT verified AND verified_at IS NULL FROM driver_profiles WHERE user_id='{ADA_ID}'") == "t")
st, r = decide(ADMIN, REQ3, "revoke", "again")
check("G6 revoking twice is refused", st == 400, (st, r))
st, r = apply(ADA)
REQ4 = d(r, "request", "id")
check("G7 after a revoke the driver can apply afresh", st == 200, (st, r))
st, r = decide(ADMIN, REQ4, "approve")
check("G8 and be approved again", st == 200 and d(status(ADA)[1], "verified") is True, (st, r))

# =============================================================================
section("H · races")
# =============================================================================
cat, CAT_ID = onboard(M(4), "driver", "Cat Racer")
with concurrent.futures.ThreadPoolExecutor(8) as pool:
    results = list(pool.map(lambda _: apply(cat)[0], range(8)))
check("H1 eight parallel applications make exactly one request", results.count(200) == 1 and results.count(400) == 7, results)
check("H1 in the table too",
      sql(f"SELECT count(*) FROM verification_requests WHERE user_id='{CAT_ID}'") == "1")
CAT_REQ = sql(f"SELECT id FROM verification_requests WHERE user_id='{CAT_ID}'")

actions = ["approve", "reject", "approve", "reject", "approve", "reject"]
with concurrent.futures.ThreadPoolExecutor(6) as pool:
    results = list(pool.map(lambda a: decide(ADMIN, CAT_REQ, a, "race")[0], actions))
check("H2 six parallel decisions on one request: exactly one wins", results.count(200) == 1, results)
final = sql(f"SELECT status FROM verification_requests WHERE id='{CAT_REQ}'")
check("H2 and the badge agrees with whichever won",
      sql(f"SELECT verified FROM driver_profiles WHERE user_id='{CAT_ID}'") == ("t" if final == "approved" else "f"), final)

# =============================================================================
section("I · giving driving up archives the requests, the badge does not survive")
# =============================================================================
dan_m = M(5)
DAN, DAN_ID = onboard(dan_m, "driver", "Dan Both")
call("POST", "/user/register/passenger", OPEN_TOKEN,
     {"deviceId": "qa", "mobile": dan_m, "name": "Dan Both", "gender": "male", "password": PW})
st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": dan_m, "password": PW})
DAN = d(r, "sessionId")
call("POST", "/driver/pin", DAN, {"pin": "313131"})
st, r = apply(DAN)
DAN_REQ = d(r, "request", "id")
decide(ADMIN, DAN_REQ, "approve")
check("I0 Dan is verified", d(status(DAN)[1], "verified") is True)
st, r = call("DELETE", "/driver/delete", DAN, {"pin": "313131"})
check("I1 Dan gives up driving", st == 200, (st, r))
check("I2 the request left the live table",
      sql(f"SELECT count(*) FROM verification_requests WHERE user_id='{DAN_ID}'") == "0")
check("I2 and is archived, outcome intact",
      sql(f"SELECT status FROM del_verification_requests WHERE id='{DAN_REQ}'") == "approved")
st, r = call("POST", "/user/role", DAN, {"role": "driver"})
DAN = d(r, "sessionId") or DAN
check("I3 taking driving up again", st == 200, (st, r))
st, r = status(DAN)
check("I4 starts unverified, the old badge did not come back", st == 200 and d(r, "verified") is False, (st, r))
check("I4 with a clean slate", d(r, "request") is None and d(r, "canApply") is True, r)

# =============================================================================
section("J · the console list pages and filters")
# =============================================================================
st, r = call("GET", "/admin/verifications?status=all&page=1", ADMIN)
check("J1 status=all lists every outcome",
      {x["status"] for x in (d(r, "verifications") or [])} >= {"approved", "rejected", "revoked"}
      or {"approved", "rejected", "withdrawn"} <= {x["status"] for x in (d(r, "verifications") or [])}, r)
check("J2 a bad page falls back to the first, like every list", call("GET", "/admin/verifications?page=0", ADMIN)[0] == 200)
check("J3 kind=identity filter works", call("GET", "/admin/verifications?kind=identity&status=all", ADMIN)[0] == 200)
total = int(sql("SELECT count(*) FROM verification_requests"))
st, r = call("GET", "/admin/verifications?status=all&limit=5", ADMIN)
check("J4 totalPages follows the real count (not the page limit)",
      d(r, "totalPages") == -(-total // 5) and d(r, "totalCount") == total, (total, d(r, "totalPages"), d(r, "totalCount")))

# =============================================================================
section("K · nothing is left disagreeing")
# =============================================================================
check("K1 no request outlives the role it was made in", sql("""SELECT count(*) FROM verification_requests vr
  WHERE NOT EXISTS (SELECT 1 FROM user_roles r WHERE r.user_id = vr.user_id AND r.role = vr.role)""") == "0")
check("K2 no driver carries a badge without an approved request", sql("""SELECT count(*) FROM driver_profiles dp
  WHERE dp.verified AND NOT EXISTS (SELECT 1 FROM verification_requests vr
    WHERE vr.user_id = dp.user_id AND vr.role = 'driver' AND vr.status = 'approved')""") == "0")
check("K3 and no approved request leaves its driver without the badge", sql("""SELECT count(*) FROM verification_requests vr
  JOIN driver_profiles dp ON dp.user_id = vr.user_id
  WHERE vr.role = 'driver' AND vr.status = 'approved' AND NOT dp.verified""") == "0")
check("K4 at most one open request per person", sql("""SELECT count(*) FROM (
  SELECT user_id FROM verification_requests WHERE status = 'pending' GROUP BY user_id, role, kind HAVING count(*) > 1) x""") == "0")

# =============================================================================
print("\n" + "=" * 78)
print(f"RESULT: {len(PASS)} passed, {len(FAIL)} failed")
if FAIL:
    print("\nFAILED:")
    for f in FAIL:
        print("  - " + f)
print("=" * 78)
sys.exit(1 if FAIL else 0)
