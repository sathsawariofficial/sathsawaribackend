#!/usr/bin/env python3
"""End to end tests for share links on shifts, shift requests and Pick & Drop services.

A shift and a shift request are linked like a ride is: a short code kept in redis that
stops opening anything once the shift ends or is deleted, or the request is taken back.
A Pick & Drop service's link is its own for good: it lives in the database, survives
redis being wiped, and opens the service for as long as its owner offers it.
"""
import http.client
import json
import os
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime, timedelta, timezone

BASE = os.environ.get("SATH_BASE", "http://localhost:5000")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
DB = os.environ.get("QA_DB", "rideshare")
REDIS_PORT = os.environ.get("QA_REDIS_PORT", "6379")
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", "9001")

PASS, FAIL = [], []


def call(method, path, token, body=None):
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


def open_link(url):
    """Follow a share link one hop without following the redirect; returns the Location."""
    parts = urllib.parse.urlparse(url)
    conn = http.client.HTTPConnection(urllib.parse.urlparse(BASE).netloc, timeout=20)
    conn.request("GET", parts.path)
    resp = conn.getresponse()
    resp.read()
    return resp.status, resp.getheader("Location") or ""


def local(url):
    """A link as the app hands it out points at the public site, the test hits this server."""
    return urllib.parse.urlparse(url).path


def sql(q):
    out = subprocess.run(["psql", "-h", "localhost", "-U", "postgres", "-d", DB, "-tAc", q],
                         capture_output=True, text=True, env={**os.environ, "PGPASSWORD": "postgres"})
    return "ERR:" + out.stderr.strip() if out.returncode != 0 else out.stdout.strip()


def redis(*args):
    out = subprocess.run(["redis-cli", "-p", REDIS_PORT, *args], capture_output=True, text=True)
    return out.stdout.strip()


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


def section(t):
    print("\n" + "=" * 78 + "\n" + t + "\n" + "=" * 78)


def M(n):
    return f"+9234{SUF}{n:04d}"


def onboard(mobile, role, name):
    st, r = call("POST", f"/user/register/{role}", OPEN_TOKEN,
                 {"deviceId": "qa", "mobile": mobile, "name": name, "gender": "female", "password": PW})
    call("POST", "/otp/verify", OPEN_TOKEN,
         {"mobile": mobile, "otp": d(r, "tempOTP"), "operation": "ACTIVATE_ROLE_" + role.upper()})
    st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": mobile, "password": PW})
    return d(r, "sessionId"), d(r, "user", "id")


def login(mobile):
    st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": mobile, "password": PW})
    return d(r, "sessionId")


def driver_with_vehicle(n, name, plate):
    token, user_id = onboard(M(n), "driver", name)
    call("POST", "/driver/pin", token, {"pin": "303030"})
    st, r = call("POST", "/vehicle/register", token,
                 {"vehicleNumber": plate, "vehicleInfo": "Van", "numberOfSeats": 6,
                  "hasAC": True, "hasHeating": False, "pin": "303030"})
    return token, user_id, d(r, "vehicleId")


PKT = timezone(timedelta(hours=5))
FUTURE = (datetime.now(PKT) + timedelta(days=3))
FUTURE_DATE = FUTURE.strftime("%Y-%m-%d")
FUTURE_DOW = FUTURE.isoweekday()


def stops():
    return [{"location": "Share Stop A", "lat": 33.6, "lng": 73.0, "time": "07:30"},
            {"location": "Share Stop B", "lat": 33.7, "lng": 73.1, "time": "08:15"}]


# =============================================================================
section("setup · an owner with a van, a member passenger")
# =============================================================================
OWNER, OWNER_ID, VO = driver_with_vehicle(1, "Share Owner", f"SH-{SUF}-O")
OTHER, OTHER_ID, VX = driver_with_vehicle(2, "Share Other", f"SH-{SUF}-X")
RIDER, RIDER_ID = onboard(M(3), "passenger", "Share Rider")

st, r = call("POST", "/pickdrop", OWNER, {"name": f"Share QA {SUF}", "description": "", "vehicleIds": [VO], "advertisement": {"title": "QA school run", "description": "", "fare": 6000, "daysOfWeek": [1, 2, 3, 4, 5],
    "startTime": "06:30", "endTime": "08:30", "locations": [{"location": "Stop A", "lat": 33.6, "lng": 73.0},
                                                             {"location": "Stop B", "lat": 33.7, "lng": 73.1}]}})
S = d(r, "serviceId")
S_LINK = d(r, "openUrl")
check("S0 enabling a service gives its link back", st == 200 and bool(S_LINK) and "/p/" in S_LINK, (st, r))

# =============================================================================
section("A · a Pick & Drop service's link is persistent")
# =============================================================================
st, r = call("GET", "/pickdrop", OWNER)
check("A1 the owner's service carries the same link", d(r, "service", "openUrl") == S_LINK, (st, r))

code = S_LINK.rsplit("/", 1)[1]
check("A2 the code is stored on the service",
      sql(f"SELECT share_code FROM pick_drop_services WHERE id='{S}'") == code)

st, loc = open_link(S_LINK)
check("A3 opening the link sends the browser to the service", st == 302 and loc.endswith(f"?page=pickdrop&service_id={S}"), (st, loc))

st, r = call("GET", "/passenger/pickdrop/search?search=Share%20QA&page=1", RIDER)
found = [x for x in (d(r, "services") or []) if x.get("id") == S]
check("A4 a passenger finding the service in a search gets its link", bool(found) and found[0].get("openUrl") == S_LINK, (st, r))

st, r = call("GET", "/pickdrop/search?search=Share%20QA&page=1", OTHER)
found = [x for x in (d(r, "services") or []) if x.get("id") == S]
check("A5 a driver finding it gets the same link", bool(found) and found[0].get("openUrl") == S_LINK, (st, r))

redis("FLUSHALL")  # sessions go with it, everybody signs in again
OWNER, OTHER, RIDER = login(M(1)), login(M(2)), login(M(3))
st, loc = open_link(S_LINK)
check("A6 wiping redis does not break it", st == 302 and loc.endswith(f"service_id={S}"), (st, loc))

st, loc = open_link(S_LINK + "x")
check("A7 a code nobody owns lands on the expired page", st == 302 and loc.endswith("?page=expired"), (st, loc))
st, loc = open_link(S_LINK.rsplit("/", 1)[0] + "/")
check("A8 an empty code is not found", st in (301, 302, 404), (st, loc))

st, r = call("PATCH", "/pickdrop", OWNER, {"name": f"Share QA {SUF} renamed"})
st, loc = open_link(S_LINK)
check("A9 renaming the service keeps its link", st == 302 and loc.endswith(f"service_id={S}"), (st, loc))

st, r = call("DELETE", "/pickdrop", OWNER)
check("A10 the owner stops offering the service", st == 200, (st, r))
st, loc = open_link(S_LINK)
check("A11 its link stops opening it", st == 302 and loc.endswith("?page=expired"), (st, loc))
check("A12 the code is kept on the disabled service",
      sql(f"SELECT share_code FROM pick_drop_services WHERE id='{S}'") == code)

st, r = call("GET", "/passenger/pickdrop/search?search=Share%20QA&page=1", RIDER)
check("A13 a disabled service is no longer found", not [x for x in (d(r, "services") or []) if x.get("id") == S], (st, r))

st, r = call("POST", "/pickdrop", OWNER, {"name": f"Share QA again {SUF}", "description": "", "vehicleIds": [VO], "advertisement": {"title": "QA school run", "description": "", "fare": 6000, "daysOfWeek": [1, 2, 3, 4, 5],
    "startTime": "06:30", "endTime": "08:30", "locations": [{"location": "Stop A", "lat": 33.6, "lng": 73.0},
                                                             {"location": "Stop B", "lat": 33.7, "lng": 73.1}]}})
S2 = d(r, "serviceId")
S2_LINK = d(r, "openUrl")
check("A14 offering a service again makes a new one with its own link", st == 200 and S2 != S and S2_LINK != S_LINK, (st, r))
st, loc = open_link(S2_LINK)
check("A15 the new link opens the new service", st == 302 and loc.endswith(f"service_id={S2}"), (st, loc))
st, loc = open_link(S_LINK)
check("A16 the old link still does not open the old one", st == 302 and loc.endswith("?page=expired"), (st, loc))

check("A17 no two services share a code",
      sql("SELECT count(*) - count(DISTINCT share_code) FROM pick_drop_services WHERE share_code <> ''") == "0")
check("A18 every service has a code", sql("SELECT count(*) FROM pick_drop_services WHERE COALESCE(share_code,'')=''") == "0")

# a service made before links existed has no code: the next start gives it one
sql(f"UPDATE pick_drop_services SET share_code='' WHERE id='{S}'")
check("A19 (setup) a service is left without a code", sql(f"SELECT share_code FROM pick_drop_services WHERE id='{S}'") == "")

# =============================================================================
section("B · a shift's link lives as long as the shift")
# =============================================================================
st, r = call("POST", "/shift", OWNER, {
    "driverId": OWNER_ID, "vehicleId": VO, "daysOfWeek": [FUTURE_DOW], "startDate": FUTURE_DATE,
    "endDate": FUTURE_DATE, "locations": stops(), "passengers": []})
SH = d(r, "shiftId")
SH_LINK = d(r, "openUrl")
check("B1 creating a shift gives its link", st == 200 and bool(SH_LINK) and "/s/" in SH_LINK, (st, r))

st, r = call("GET", f"/shift/detail?shift_id={SH}", OWNER)
check("B2 the shift detail carries the link", d(r, "shift", "openUrl") == SH_LINK, (st, r))
st, r = call("GET", "/shift?page=1", OWNER)
listed = [x for x in (d(r, "shifts") or []) if x.get("id") == SH]
check("B3 the owner's shift list carries it", bool(listed) and listed[0].get("openUrl") == SH_LINK, (st, r))
st, r = call("GET", "/shift/mine?page=1", OWNER)
listed = [x for x in (d(r, "shifts") or []) if x.get("id") == SH]
check("B4 the driver's own list carries it", bool(listed) and listed[0].get("openUrl") == SH_LINK, (st, r))

st, loc = open_link(SH_LINK)
check("B5 opening it sends the browser to the shift", st == 302 and loc.endswith(f"?page=shift&shift_id={SH}"), (st, loc))
shift_code = SH_LINK.rsplit("/", 1)[1]
check("B6 opening the shift link as a request link finds nothing",
      open_link(SH_LINK.replace("/s/", "/sr/"))[1].endswith("?page=expired"))
check("B6b and trying it leaves the shift's own link working", open_link(SH_LINK)[1].endswith(f"shift_id={SH}"))

st, r = call("DELETE", f"/shift?shift_id={SH}", OWNER)
check("B7 the owner deletes the shift", st == 200, (st, r))
st, loc = open_link(SH_LINK)
check("B8 its link stops opening it", st == 302 and loc.endswith("?page=expired"), (st, loc))
check("B9 and the code is gone from redis", redis("EXISTS", "SHIFT_URL:" + shift_code) == "0")

st, r = call("POST", "/shift", OWNER, {
    "driverId": OWNER_ID, "vehicleId": VO, "daysOfWeek": [FUTURE_DOW], "startDate": FUTURE_DATE,
    "endDate": FUTURE_DATE, "locations": stops(), "passengers": []})
SH2 = d(r, "shiftId")
SH2_LINK = d(r, "openUrl")
check("B10 a new shift gets a new link", st == 200 and SH2_LINK and SH2_LINK != SH_LINK, (st, r))
sql(f"UPDATE shifts SET status='completed' WHERE id='{SH2}'")
st, loc = open_link(SH2_LINK)
check("B11 a shift the clock retired stops opening, though nothing removed its link",
      st == 302 and loc.endswith("?page=expired"), (st, loc))
check("B12 and opening it cleans the code up", redis("EXISTS", "SHIFT_URL:" + SH2_LINK.rsplit("/", 1)[1]) == "0")
st, r = call("GET", f"/shift/detail?shift_id={SH2}", OWNER)
check("B13 a retired shift is shown without a link", d(r, "shift", "openUrl") in (None, ""), (st, r))

# =============================================================================
section("C · a shift request's link lives as long as the request")
# =============================================================================
st, r = call("POST", "/passenger/shift/request", RIDER,
             {"daysOfWeek": [1, 2, 3], "contactNumber": "+923001234599", "note": "share me", "locations": stops()})
RQ = d(r, "requestId")
RQ_LINK = d(r, "openUrl")
check("C1 creating a request gives its link", st == 200 and bool(RQ_LINK) and "/sr/" in RQ_LINK, (st, r))

st, r = call("GET", "/passenger/shift/requests?page=1", RIDER)
mine = [x for x in (d(r, "requests") or []) if x.get("id") == RQ]
check("C2 the passenger's own list carries it", bool(mine) and mine[0].get("openUrl") == RQ_LINK, (st, r))
st, r = call("GET", "/shift/requests?page=1", OWNER)
seen = [x for x in (d(r, "requests") or []) if x.get("id") == RQ]
check("C3 an owner searching requests gets it too", bool(seen) and seen[0].get("openUrl") == RQ_LINK, (st, r))

st, loc = open_link(RQ_LINK)
check("C4 opening it sends the browser to the request", st == 302 and loc.endswith(f"request_id={RQ}") and "page=shiftrequests" in loc, (st, loc))
check("C5 a request's code does not open a shift", open_link(RQ_LINK.replace("/sr/", "/s/"))[1].endswith("?page=expired"))
check("C5b and trying it leaves the request's own link working", open_link(RQ_LINK)[1].endswith(f"request_id={RQ}"))

st, r = call("DELETE", f"/passenger/shift/request?request_id={RQ}", RIDER)
check("C6 the passenger takes the request back", st == 200, (st, r))
st, loc = open_link(RQ_LINK)
check("C7 its link stops opening it", st == 302 and loc.endswith("?page=expired"), (st, loc))
check("C8 and the code is gone from redis", redis("EXISTS", "SHIFT_REQUEST_URL:" + RQ_LINK.rsplit("/", 1)[1]) == "0")

st, r = call("POST", "/passenger/shift/request", RIDER,
             {"daysOfWeek": [4], "contactNumber": "+923001234598", "note": "", "locations": stops()})
RQ2, RQ2_LINK = d(r, "requestId"), d(r, "openUrl")
sql(f"DELETE FROM shift_request_locations WHERE shift_request_id='{RQ2}'")
sql(f"DELETE FROM shift_requests WHERE id='{RQ2}'")
st, loc = open_link(RQ2_LINK)
check("C9 a request that went with its account stops opening", st == 302 and loc.endswith("?page=expired"), (st, loc))

# =============================================================================
section("E · an advertisement's link is persistent too")
# =============================================================================
st, r = call("GET", "/pickdrop/advertisements?page=1", OWNER)
ads = d(r, "advertisements") or []
AD = ads[0]["id"] if ads else ""
AD_LINK = ads[0].get("openUrl", "") if ads else ""
check("E1 the owner's advertisement carries a link", bool(AD_LINK) and "/ad/" in AD_LINK, (st, r))
check("E2 its code is stored on the advertisement",
      sql(f"SELECT share_code FROM pick_drop_advertisements WHERE id='{AD}'") == AD_LINK.rsplit("/", 1)[-1])
st, loc = open_link(AD_LINK)
check("E3 opening it sends the browser to the advertisement", st == 302 and loc.endswith(f"?page=advertisement&advertisement_id={AD}"), (st, loc))
RIDER = login(M(3))
st, r = call("GET", "/pickdrop/advertisements/search?search=Stop&page=1", OPEN_TOKEN)
found = [x for x in (d(r, "advertisements") or []) if x.get("id") == AD]
check("E4 a passenger finding it in the search gets the same link", bool(found) and found[0].get("openUrl") == AD_LINK, (st, r))
st, r = call("POST", "/pickdrop/advertisement", OWNER, {"title": "QA second run", "description": "", "fare": 100, "daysOfWeek": [1],
    "startTime": "06:30", "endTime": "08:30", "locations": [{"location": "Stop A", "lat": 33.6, "lng": 73.0}, {"location": "Stop B", "lat": 33.7, "lng": 73.1}]})
AD2_LINK = d(r, "openUrl")
check("E5 creating an advertisement gives its link back", st == 200 and "/ad/" in (AD2_LINK or "") and AD2_LINK != AD_LINK, (st, r))
check("E6 a service's code does not open an advertisement", open_link(S_LINK.replace("/p/", "/ad/"))[1].endswith("?page=expired"))
st, r = call("PATCH", "/pickdrop", OWNER, {"name": f"Share QA {SUF} again"})
check("E7 renaming the service leaves the link working", open_link(AD_LINK)[1].endswith(f"advertisement_id={AD}"))
AD2 = sql(f"SELECT id FROM pick_drop_advertisements WHERE share_code='{AD2_LINK.rsplit('/', 1)[-1]}'")
st, r = call("DELETE", f"/pickdrop/advertisement?advertisement_id={AD2}", OWNER)
check("E8 a deleted advertisement's link lands on the expired page", st == 200 and open_link(AD2_LINK)[1].endswith("?page=expired"), (st, r))

# =============================================================================
section("D · nothing else leaks through a link")
# =============================================================================
for path in ("/s/zzzz", "/sr/zzzz", "/p/zzzz", "/ad/zzzz", "/s/..%2f..%2fetc", "/p/%27%20OR%201=1--"):
    st, loc = open_link("http://x" + path)
    check(f"D {path} lands on the expired page", st in (302, 404) and (st == 404 or loc.endswith("?page=expired")), (st, loc))
st, loc = open_link(SH_LINK)
check("D· a link needs no sign in and gives out only a redirect", st == 302 and "mobile" not in loc and "name" not in loc, loc)

# =============================================================================
print("\n" + "=" * 78)
print(f"{len(PASS)} passed, {len(FAIL)} failed")
for name in FAIL:
    print("  FAILED:", name)
sys.exit(1 if FAIL else 0)
