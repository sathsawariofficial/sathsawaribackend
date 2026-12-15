#!/usr/bin/env python3
"""End to end tests for term shifts and what a passenger sees of a service's shifts.

A passenger sees every shift of the services they belong to, not only their own. The
owner may change a running shift (driver, vehicle, route, passengers) and everybody on
it is told. A term shift is the long running kind: it needs an end date, the owner is
warned as it nears and can extend it, and passengers of the service can ask for a seat
on it, which the owner approves or rejects.
"""
import time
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
TODAY_DT = datetime.now(PKT)
TODAY = TODAY_DT.strftime("%Y-%m-%d")
SOON = (TODAY_DT + timedelta(days=3)).strftime("%Y-%m-%d")
LATER = (TODAY_DT + timedelta(days=25)).strftime("%Y-%m-%d")
LATER2 = (TODAY_DT + timedelta(days=40)).strftime("%Y-%m-%d")
TOO_FAR = (TODAY_DT + timedelta(days=500)).strftime("%Y-%m-%d")
START = (TODAY_DT + timedelta(days=2)).strftime("%Y-%m-%d")
ALL_DAYS = [1, 2, 3, 4, 5, 6, 7]


def route(a, b, ta, tb):
    return [{"location": a, "lat": 33.6, "lng": 73.0, "time": ta},
            {"location": b, "lat": 33.7, "lng": 73.1, "time": tb}]


def notices(user_id, kind=None):
    time.sleep(1.5)  # the worker stores them off a queue
    extra = f" AND notification_type='{kind}'" if kind else ""
    return int(sql(f"SELECT count(*) FROM notification_requests WHERE user_id='{user_id}'{extra}") or 0)


def join_service(owner, service, token):
    call("POST", "/passenger/pickdrop/request", token, {"serviceId": service})
    st, r = call("GET", "/pickdrop/requests?type=passenger&page=1", owner)
    decisions = [{"type": "passenger", "requestId": x["requestId"], "action": "approve"} for x in (d(r, "requests") or [])]
    return call("PATCH", "/pickdrop/requests", owner, {"decisions": decisions})


# =============================================================================
section("setup · an owner, a second driver, three members and an outsider")
# =============================================================================
OWNER, OWNER_ID, VO = driver_with_vehicle(1, "Term Owner", f"TM-{SUF}-O")
D2, D2_ID, V2 = driver_with_vehicle(2, "Term Second", f"TM-{SUF}-2")
OTHER, OTHER_ID, VX = driver_with_vehicle(3, "Term Other", f"TM-{SUF}-X")
P1, P1_ID = onboard(M(4), "passenger", "Term Rider One")
P2, P2_ID = onboard(M(5), "passenger", "Term Rider Two")
P3, P3_ID = onboard(M(6), "passenger", "Term Rider Three")
OUT, OUT_ID = onboard(M(7), "passenger", "Term Outsider")

st, r = call("POST", "/pickdrop", OWNER, {"name": f"Term QA {SUF}", "description": "", "vehicleIds": [VO], "advertisement": {"title": "QA school run", "description": "", "fare": 6000, "daysOfWeek": [1, 2, 3, 4, 5],
    "startTime": "06:30", "endTime": "08:30", "locations": [{"location": "Stop A", "lat": 33.6, "lng": 73.0},
                                                             {"location": "Stop B", "lat": 33.7, "lng": 73.1}]}})
S = d(r, "serviceId")
check("S0 the service is enabled", st == 200 and bool(S), (st, r))

call("POST", "/pickdrop/request", D2, {"serviceId": S, "vehicleIds": [V2]})
st, r = call("GET", "/pickdrop/requests?type=driver&page=1", OWNER)
dec = [{"type": "driver", "requestId": x["requestId"], "action": "approve"} for x in (d(r, "requests") or [])]
st, r = call("GET", "/pickdrop/requests?type=vehicle&page=1", OWNER)
dec += [{"type": "vehicle", "requestId": x["requestId"], "action": "approve"} for x in (d(r, "requests") or [])]
call("PATCH", "/pickdrop/requests", OWNER, {"decisions": dec})
for token in (P1, P2, P3):
    join_service(OWNER, S, token)
check("S1 the members are in", sql(f"SELECT count(*) FROM pick_drop_passengers WHERE service_id='{S}' AND status='approved'") == "3")

# a plain shift with P1 on it, and a term shift nobody is on yet
st, r = call("POST", "/shift", OWNER, {
    "driverId": OWNER_ID, "vehicleId": VO, "daysOfWeek": ALL_DAYS, "startDate": START, "endDate": "",
    "locations": route("Plain A", "Plain B", "07:00", "07:45"),
    "passengers": [{"passengerId": P1_ID, "locationSequence": 1}]})
PLAIN = d(r, "shiftId")
check("S2 a plain shift is made", st == 200 and bool(PLAIN), (st, r))

# =============================================================================
section("A · a term shift needs an end date and keeps it sane")
# =============================================================================
term_body = {"driverId": D2_ID, "vehicleId": V2, "daysOfWeek": ALL_DAYS, "startDate": START, "endDate": LATER,
             "term": True, "locations": route("Term A", "Term B", "09:00", "09:45"), "passengers": []}
st, r = call("POST", "/shift", OWNER, {**term_body, "endDate": ""})
check("A1 a term shift without an end date is refused", st == 400, (st, r))
st, r = call("POST", "/shift", OWNER, {**term_body, "endDate": TOO_FAR})
check("A2 one that runs past a year is refused", st == 400, (st, r))
st, r = call("POST", "/shift", OWNER, term_body)
TERM = d(r, "shiftId")
check("A3 a term shift is made", st == 200 and bool(TERM), (st, r))
st, r = call("GET", f"/shift/detail?shift_id={TERM}", OWNER)
check("A4 it says it is a term shift", d(r, "shift", "term") is True and d(r, "shift", "endingSoon") is False, (st, r))
st, r = call("GET", f"/shift/detail?shift_id={PLAIN}", OWNER)
check("A5 the plain one says it is not", d(r, "shift", "term") is False, (st, r))
st, r = call("PATCH", "/shift", OWNER, {"shiftId": TERM, "endDate": ""})
check("A6 a term shift cannot be made open ended", st == 400, (st, r))
st, r = call("GET", "/shift?term=true&page=1", OWNER)
ids = [x["id"] for x in (d(r, "shifts") or [])]
check("A7 the owner can filter term shifts", TERM in ids and PLAIN not in ids, (st, r))
st, r = call("GET", "/shift?term=maybe&page=1", OWNER)
check("A8 a bad term filter is refused", st == 400, (st, r))

# =============================================================================
section("B · a passenger sees every shift of the services they are in")
# =============================================================================
st, r = call("GET", "/passenger/pickdrop/shifts?page=1", P2)
by_id = {x["id"]: x for x in (d(r, "shifts") or [])}
check("B1 a member not on any shift still sees the service's shifts", st == 200 and PLAIN in by_id and TERM in by_id, (st, r))
check("B2 the term one can be asked for", by_id.get(TERM, {}).get("canRequestSeat") is True, by_id.get(TERM))
check("B3 the plain one cannot", not by_id.get(PLAIN, {}).get("canRequestSeat"), by_id.get(PLAIN))
check("B4 the driver's number is kept from somebody not riding", all(not x.get("driverMobile") for x in by_id.values()), by_id)
st, r = call("GET", "/passenger/pickdrop/shifts?page=1", P1)
mine = {x["id"]: x for x in (d(r, "shifts") or [])}
check("B5 a rider sees where they stand", mine.get(PLAIN, {}).get("myStatus") == "on_shift" and bool(mine.get(PLAIN, {}).get("driverMobile")), mine.get(PLAIN))
st, r = call("GET", "/passenger/pickdrop/shifts?term=true&page=1", P2)
check("B6 term=true narrows it", [x["id"] for x in (d(r, "shifts") or [])] == [TERM], (st, r))
st, r = call("GET", f"/passenger/pickdrop/shifts?service_id={S}&page=1", P2)
check("B7 one service can be asked for", st == 200 and len(d(r, "shifts") or []) == 2, (st, r))
st, r = call("GET", "/passenger/pickdrop/shifts?page=1", OUT)
check("B8 an outsider sees none", st == 200 and (d(r, "shifts") or []) == [], (st, r))
st, r = call("GET", f"/passenger/pickdrop/shifts?service_id={S}&page=1", OUT)
check("B9 and cannot ask for the service by id", st == 400, (st, r))
st, r = call("GET", "/passenger/pickdrop/shifts?service_id=zz", P2)
check("B10 a malformed service id is refused", st == 400, (st, r))
st, r = call("GET", "/passenger/pickdrop/shifts?page=1", OWNER)
check("B11 a driver token cannot use the passenger list", st in (401, 403), (st, r))

st, r = call("GET", f"/passenger/shift/detail?shift_id={PLAIN}", P2)
check("B12 a member can open a shift they are not on", st == 200 and d(r, "shift", "id") == PLAIN, (st, r))
check("B13 and sees its route but not who rides it", len(d(r, "route") or []) == 2 and (d(r, "passengers") or []) == [], r)
check("B14 nor what is announced to the riders", (d(r, "announcements") or []) == [] and not d(r, "shift", "driverMobile"), r)
st, r = call("GET", f"/passenger/shift/detail?shift_id={PLAIN}", OUT)
check("B15 an outsider cannot", st == 400, (st, r))
st, r = call("GET", f"/passenger/shift/detail?shift_id={PLAIN}", P1)
check("B16 a rider still sees the riders and their own stop", len(d(r, "passengers") or []) == 1 and d(r, "myStop") is not None, (st, r))

# =============================================================================
section("C · asking for a seat on a term shift")
# =============================================================================
j = {"shiftId": TERM, "locationSequence": 1, "note": "near the market"}
st, r = call("POST", "/passenger/shift/join", P2, {**j, "shiftId": PLAIN})
check("C1 a plain shift takes no requests", st == 400, (st, r))
st, r = call("POST", "/passenger/shift/join", OUT, j)
check("C2 an outsider cannot ask", st == 400, (st, r))
st, r = call("POST", "/passenger/shift/join", P2, {**j, "locationSequence": 9})
check("C3 a stop the route does not have is refused", st == 400, (st, r))
st, r = call("POST", "/passenger/shift/join", P2, {**j, "locationSequence": 0})
check("C4 stop zero is refused", st == 400, (st, r))
st, r = call("POST", "/passenger/shift/join", P2, {**j, "note": "<b>hi</b>"})
check("C5 markup in the note is refused", st == 400, (st, r))
st, r = call("POST", "/passenger/shift/join", OWNER, j)
check("C6 a driver token cannot ask", st in (401, 403), (st, r))
st, r = call("POST", "/passenger/shift/join", P2, {**j, "shiftId": "nope"})
check("C7 a malformed shift id is refused", st == 400, (st, r))

st, r = call("POST", "/passenger/shift/join", P2, j)
REQ2 = d(r, "requestId")
check("C8 a member asks for a seat", st == 200 and bool(REQ2), (st, r))
st, r = call("POST", "/passenger/shift/join", P2, j)
check("C9 asking twice is refused", st == 400 and "waiting" in str(r.get("message", "")), (st, r))
check("C10 the owner was told", notices(OWNER_ID, "shift_join_request") == 1)

st, r = call("GET", f"/passenger/pickdrop/shifts?term=true&page=1", P2)
row = (d(r, "shifts") or [{}])[0]
check("C11 the shift now shows the request is pending", row.get("myStatus") == "request_pending" and not row.get("canRequestSeat"), row)

st, r = call("GET", "/shift/joins?page=1", OWNER)
rows = d(r, "requests") or []
check("C12 the owner sees it waiting", len(rows) == 1 and rows[0]["id"] == REQ2 and rows[0]["passengerName"] == "Term Rider Two", (st, r))
check("C13 with the stop and the seats left", rows and rows[0]["location"] == "Term A" and rows[0]["seats"]["remainingSeats"] > 0 and rows[0]["passengerMobile"], rows)
st, r = call("GET", "/shift/joins?page=1", OTHER)
check("C14 another driver sees nothing of it", (d(r, "requests") or []) == [], (st, r))
st, r = call("GET", f"/shift/joins?shift_id={TERM}&status=all&page=1", OWNER)
check("C15 the owner can look at one shift, any status", len(d(r, "requests") or []) == 1, (st, r))
st, r = call("GET", "/shift/joins?status=nope", OWNER)
check("C16 a bad status is refused", st == 400, (st, r))
st, r = call("GET", "/passenger/shift/joins?page=1", P2)
mine = d(r, "requests") or []
check("C17 the passenger sees their own", len(mine) == 1 and mine[0]["status"] == "pending" and not mine[0].get("passengerMobile"), (st, r))
st, r = call("GET", "/passenger/shift/joins?page=1", P3)
check("C18 and nobody else's", (d(r, "requests") or []) == [], (st, r))

st, r = call("DELETE", f"/passenger/shift/join?request_id={REQ2}", P3)
check("C19 somebody else cannot withdraw it", st == 400, (st, r))
st, r = call("DELETE", f"/passenger/shift/join?request_id={REQ2}", P2)
check("C20 the passenger withdraws it", st == 200, (st, r))
st, r = call("DELETE", f"/passenger/shift/join?request_id={REQ2}", P2)
check("C21 once", st == 400, (st, r))
st, r = call("PATCH", "/shift/joins", OWNER, {"decisions": [{"requestId": REQ2, "approve": True}]})
check("C22 a withdrawn request cannot be approved", len(d(r, "applied") or []) == 0 and len(d(r, "skipped") or []) == 1, (st, r))

st, r = call("POST", "/passenger/shift/join", P2, j)
REQ2 = d(r, "requestId")
st, r = call("POST", "/passenger/shift/join", P3, {**j, "locationSequence": 2, "note": ""})
REQ3 = d(r, "requestId")
check("C23 two passengers have asked", bool(REQ2) and bool(REQ3), (st, r))

st, r = call("PATCH", "/shift/joins", OTHER, {"decisions": [{"requestId": REQ2, "approve": True}]})
check("C24 another driver cannot decide", len(d(r, "applied") or []) == 0, (st, r))
st, r = call("PATCH", "/shift/joins", P2, {"decisions": [{"requestId": REQ2, "approve": True}]})
check("C25 a passenger cannot decide", st in (401, 403), (st, r))
st, r = call("PATCH", "/shift/joins", OWNER, {"decisions": []})
check("C26 an empty decision list is refused", st == 400, (st, r))
st, r = call("PATCH", "/shift/joins", OWNER, {"decisions": [{"requestId": REQ2, "approve": True}, {"requestId": REQ2, "approve": False}]})
check("C27 deciding one twice in a call is refused", st == 400, (st, r))

before = notices(P2_ID)
st, r = call("PATCH", "/shift/joins", OWNER, {"decisions": [
    {"requestId": REQ2, "approve": True},
    {"requestId": REQ3, "approve": False, "reason": "no room at that stop"}]})
check("C28 the owner approves one and rejects the other", len(d(r, "applied") or []) == 2, (st, r))
st, r = call("GET", f"/shift/detail?shift_id={TERM}", OWNER)
check("C29 the approved one is on the shift", [x["passengerId"] for x in (d(r, "passengers") or [])] == [P2_ID], (st, r))
check("C30 the seat count followed", d(r, "shift", "seats", "occupiedSeats") == 1, r)
check("C31 the approved passenger was told", notices(P2_ID) > before)
check("C32 the rejected one was told, with the reason",
      sql(f"SELECT count(*) FROM notification_requests WHERE user_id='{P3_ID}' AND notification_type='shift_join_decision' AND message LIKE '%no room at that stop%'") == "1")
st, r = call("GET", "/passenger/shift/joins?status=approved&page=1", P2)
check("C33 their list says approved", [x["status"] for x in (d(r, "requests") or [])] == ["approved"], (st, r))
st, r = call("GET", "/passenger/shift/joins?status=rejected&page=1", P3)
rej = d(r, "requests") or []
check("C34 and the other says rejected, with why", len(rej) == 1 and rej[0]["decisionNote"] == "no room at that stop", (st, r))
st, r = call("PATCH", "/shift/joins", OWNER, {"decisions": [{"requestId": REQ2, "approve": False}]})
check("C35 a decided request cannot be decided again", len(d(r, "skipped") or []) == 1, (st, r))
st, r = call("GET", f"/passenger/pickdrop/shifts?term=true&page=1", P2)
check("C36 the passenger now shows as on it", (d(r, "shifts") or [{}])[0].get("myStatus") == "on_shift", r)
st, r = call("POST", "/passenger/shift/join", P2, j)
check("C37 somebody already on it cannot ask", st == 400, (st, r))
st, r = call("POST", "/passenger/shift/join", P3, {**j, "locationSequence": 2})
REQ3B = d(r, "requestId")
check("C38 a rejected passenger may ask again", st == 200 and REQ3B != REQ3, (st, r))

# a full shift takes no more requests, and an approval that cannot be given leaves the request waiting
sql(f"UPDATE shifts SET seat_capacity = occupied_seats WHERE id='{TERM}'")
st, r = call("PATCH", "/shift/joins", OWNER, {"decisions": [{"requestId": REQ3B, "approve": True}]})
check("C39 approving into a full shift is skipped", len(d(r, "skipped") or []) == 1, (st, r))
check("C40 and the request keeps waiting", sql(f"SELECT status FROM shift_join_requests WHERE id='{REQ3B}'") == "pending")
st, r = call("DELETE", f"/passenger/shift/join?request_id={REQ3B}", P3)
OUT2, OUT2_ID = onboard(M(8), "passenger", "Term Fourth")
join_service(OWNER, S, OUT2)
st, r = call("POST", "/passenger/shift/join", OUT2, j)
check("C41 a full shift takes no request", st == 400 and "seat" in str(r.get("message", "")).lower(), (st, r))
st, r = call("GET", "/passenger/pickdrop/shifts?term=true&page=1", OUT2)
check("C42 and does not offer one", not (d(r, "shifts") or [{}])[0].get("canRequestSeat"), r)
sql(f"UPDATE shifts SET seat_capacity = 6 WHERE id='{TERM}'")

# =============================================================================
section("D · the owner changes a shift that is already running")
# =============================================================================
sql(f"UPDATE shifts SET start_date='{(TODAY_DT - timedelta(days=5)).strftime('%Y-%m-%d')}' WHERE id='{PLAIN}'")
st, r = call("GET", f"/shift/detail?shift_id={PLAIN}", OWNER)
check("D0 (setup) the plain shift started days ago", d(r, "shift", "startDate") < TODAY, (st, r))

old_driver_notes = notices(OWNER_ID, "shift_updated")
p1_notes = notices(P1_ID)
d2_notes = notices(D2_ID)

st, r = call("PATCH", "/shift", OWNER, {"shiftId": PLAIN, "driverId": D2_ID})
check("D1 the driver changes on a running shift", st == 200 and d(r, "shift", "driverId") == D2_ID, (st, r))
check("D2 the passenger was told", notices(P1_ID) > p1_notes)
check("D3 the new driver was told", notices(D2_ID) > d2_notes)

st, r = call("PATCH", "/shift", OWNER, {"shiftId": PLAIN, "vehicleId": VO, "driverId": OWNER_ID})
check("D4 and back, driver and vehicle together", st == 200 and d(r, "shift", "driverId") == OWNER_ID, (st, r))
p1_notes = notices(P1_ID)
st, r = call("PATCH", "/shift", OWNER, {"shiftId": PLAIN, "locations": route("Plain A", "Plain C", "07:00", "07:50")})
check("D5 the route changes on a running shift", st == 200 and d(r, "route")[1]["location"] == "Plain C", (st, r))
check("D6 the passenger was told again", notices(P1_ID) > p1_notes)

p2_before = notices(P2_ID, "shift_passenger")
st, r = call("PUT", "/shift/passengers", OWNER, {"shiftId": PLAIN, "add": [{"passengerId": P3_ID, "locationSequence": 2}], "remove": [P1_ID]})
check("D7 a passenger is added and another removed on a running shift", st == 200 and d(r, "added") == [P3_ID] and d(r, "removed") == [P1_ID], (st, r))
check("D8 both were told",
      sql(f"SELECT count(*) FROM notification_requests WHERE user_id IN ('{P3_ID}','{P1_ID}') AND notification_type='shift_passenger'") == "2")
st, r = call("GET", f"/shift/detail?shift_id={PLAIN}", OWNER)
check("D9 the seats follow", d(r, "shift", "seats", "occupiedSeats") == 1, r)

# =============================================================================
section("E · a term shift is extended, and the owner is warned as it ends")
# =============================================================================
st, r = call("PATCH", "/shift/extend", OWNER, {"shiftId": PLAIN, "endDate": LATER})
check("E1 a plain shift cannot be extended", st == 400, (st, r))
st, r = call("PATCH", "/shift/extend", OWNER, {"shiftId": TERM, "endDate": SOON if SOON < LATER else TODAY})
check("E2 an earlier end date is refused", st == 400, (st, r))
st, r = call("PATCH", "/shift/extend", OWNER, {"shiftId": TERM, "endDate": LATER})
check("E3 the same end date is refused", st == 400, (st, r))
st, r = call("PATCH", "/shift/extend", OWNER, {"shiftId": TERM, "endDate": TOO_FAR})
check("E4 one past a year is refused", st == 400, (st, r))
st, r = call("PATCH", "/shift/extend", OTHER, {"shiftId": TERM, "endDate": LATER2})
check("E5 another driver cannot extend it", st == 400, (st, r))
st, r = call("PATCH", "/shift/extend", P2, {"shiftId": TERM, "endDate": LATER2})
check("E6 a passenger cannot", st in (401, 403), (st, r))
st, r = call("PATCH", "/shift/extend", OWNER, {"shiftId": TERM})
check("E7 an end date is needed", st == 400, (st, r))

# the end comes within the warning window, the worker warns the owner once
sql(f"UPDATE shifts SET end_date='{SOON}' WHERE id='{TERM}'")
st, r = call("GET", f"/shift/detail?shift_id={TERM}", OWNER)
check("E8 a term shift nearing its end says so", d(r, "shift", "endingSoon") is True, (st, r))
st, r = call("GET", f"/passenger/pickdrop/shifts?term=true&page=1", P2)
print("  ...waiting for the worker's next tick")
for _ in range(45):
    if sql(f"SELECT ending_notice_for FROM shifts WHERE id='{TERM}'") == SOON:
        break
    time.sleep(2)
check("E9 the worker claimed the warning", sql(f"SELECT ending_notice_for FROM shifts WHERE id='{TERM}'") == SOON)
check("E10 the owner was warned", notices(OWNER_ID, "shift_ending") == 1)
time.sleep(35)
check("E11 and only once", notices(OWNER_ID, "shift_ending") == 1)
check("E12 nobody else was bothered", notices(P2_ID, "shift_ending") == 0 and notices(D2_ID, "shift_ending") == 0)

p2_notes = notices(P2_ID, "shift_updated")
st, r = call("PATCH", "/shift/extend", OWNER, {"shiftId": TERM, "endDate": LATER2})
check("E13 the owner extends it", st == 200 and d(r, "shift", "endDate") == LATER2 and d(r, "shift", "endingSoon") is False, (st, r))
check("E14 its passenger was told", notices(P2_ID, "shift_updated") > p2_notes)
check("E15 and its driver", notices(D2_ID, "shift_updated") >= 1)

# extending re-arms the warning for the new end date
sql(f"UPDATE shifts SET end_date='{SOON}' WHERE id='{TERM}'")
sql(f"UPDATE shifts SET ending_notice_for='{SOON}' WHERE id='{TERM}'")
st, r = call("PATCH", "/shift/extend", OWNER, {"shiftId": TERM, "endDate": (TODAY_DT + timedelta(days=6)).strftime("%Y-%m-%d")})
check("E16 extended again, still within the window", st == 200, (st, r))
for _ in range(45):
    if notices(OWNER_ID, "shift_ending") == 2:
        break
    time.sleep(2)
check("E17 the new end date is warned about too", notices(OWNER_ID, "shift_ending") == 2)

# =============================================================================
section("F · requests die with the shift, the membership or the clock")
# =============================================================================
sql(f"UPDATE shifts SET seat_capacity = 6, end_date='{LATER2}' WHERE id='{TERM}'")
st, r = call("POST", "/passenger/shift/join", OUT2, j)
REQ4 = d(r, "requestId")
check("F1 a fourth passenger asks", st == 200 and bool(REQ4), (st, r))
st, r = call("DELETE", f"/passenger/pickdrop/leave?service_id={S}", OUT2)
check("F2 they leave the service", st == 200, (st, r))
check("F3 their waiting request is cancelled", sql(f"SELECT status FROM shift_join_requests WHERE id='{REQ4}'") == "cancelled")

st, r = call("POST", "/passenger/shift/join", P3, {**j, "locationSequence": 1})
REQ5 = d(r, "requestId")
check("F4 a passenger asks again", st == 200 and bool(REQ5), (st, r))
sql(f"UPDATE shifts SET end_date='{(TODAY_DT - timedelta(days=1)).strftime('%Y-%m-%d')}' WHERE id='{TERM}'")
for _ in range(45):
    if sql(f"SELECT status FROM shifts WHERE id='{TERM}'") == "completed":
        break
    time.sleep(2)
check("F5 the clock retires the shift", sql(f"SELECT status FROM shifts WHERE id='{TERM}'") == "completed")
time.sleep(3)
check("F6 and cancels what was left waiting", sql(f"SELECT status FROM shift_join_requests WHERE id='{REQ5}'") == "cancelled")
st, r = call("POST", "/passenger/shift/join", P3, {**j, "locationSequence": 1})
check("F7 a retired shift takes no requests", st == 400, (st, r))
st, r = call("PATCH", "/shift/extend", OWNER, {"shiftId": TERM, "endDate": LATER2})
check("F8 nor can it be extended", st == 400, (st, r))

st, r = call("POST", "/shift", OWNER, {**term_body, "driverId": OWNER_ID, "vehicleId": VO,
             "locations": route("Gone A", "Gone B", "12:00", "12:45")})
GONE = d(r, "shiftId")
st, r = call("POST", "/passenger/shift/join", P3, {"shiftId": GONE, "locationSequence": 1})
REQ6 = d(r, "requestId")
st, r = call("DELETE", f"/shift?shift_id={GONE}", OWNER)
check("F9 the owner deletes a shift with a request on it", st == 200, (st, r))
check("F10 the request is cancelled", sql(f"SELECT status FROM shift_join_requests WHERE id='{REQ6}'") == "cancelled")

# =============================================================================
section("H · a return shift built together with the shift")
# =============================================================================
back = [{"location": "Ret B", "lat": 33.7, "lng": 73.1, "time": "17:00"},
        {"location": "Ret A", "lat": 33.6, "lng": 73.0, "time": "17:45"}]
ret_body = {"driverId": OWNER_ID, "vehicleId": VO, "daysOfWeek": [1, 2, 3], "startDate": START, "endDate": "",
            "locations": route("Out A", "Out B", "08:00", "08:45"),
            "passengers": [{"passengerId": P3_ID, "locationSequence": 1}],
            "returnShift": {"locations": back}}
st, r = call("POST", "/shift", OWNER, {**ret_body, "returnShift": {"locations": back[:1]}})
check("H1 a return route with one stop is refused", st == 400, (st, r))
st, r = call("POST", "/shift", OWNER, {**ret_body, "returnShift": {"locations": [back[0], {**back[0], "time": "17:30"}]}})
check("H2 a return route that goes nowhere is refused", st == 400, (st, r))
st, r = call("POST", "/shift", OWNER, {**ret_body, "returnShift": {"locations": back + [back[0]]}})
check("H3 a return route with another number of stops is refused while it carries passengers", st == 400, (st, r))
check("H4 nothing was built by the refusals", sql(f"SELECT count(*) FROM shifts WHERE service_id='{S}' AND name='{f'TM-{SUF}-O'}' AND start_time='08:00'") == "0")

# the way back clashing with the outbound (same driver, same vehicle, same days) refuses both
st, r = call("POST", "/shift", OWNER, {**ret_body, "returnShift": {"locations": route("Ret B", "Ret A", "08:30", "09:15")}})
check("H5 a way back that overlaps the shift itself is refused", st == 400, (st, r))
check("H6 and the shift was not built either", sql(f"SELECT count(*) FROM shifts WHERE service_id='{S}' AND start_time='08:00'") == "0")

st, r = call("POST", "/shift", OWNER, ret_body)
OUTB, RET = d(r, "shiftId"), d(r, "returnShiftId")
check("H7 the shift and its way back are built together", st == 200 and bool(OUTB) and bool(RET) and OUTB != RET and bool(d(r, "returnOpenUrl")), (st, r))
st, r = call("GET", f"/shift/detail?shift_id={RET}", OWNER)
route_back = d(r, "route") or []
check("H8 the return is a shift of its own with the return route", [x["location"] for x in route_back] == ["Ret B", "Ret A"] and d(r, "shift", "startTime") == "17:00", (st, r))
check("H9 it says which shift it returns", d(r, "shift", "returnOfShiftId") == OUTB, r)
check("H10 it keeps the driver, vehicle and days", d(r, "shift", "driverId") == OWNER_ID and d(r, "shift", "vehicleId") == VO and d(r, "shift", "daysOfWeek") == [1, 2, 3], r)
check("H11 the passenger rides back at the mirrored stop", [(x["passengerId"], x["locationSequence"]) for x in (d(r, "passengers") or [])] == [(P3_ID, 2)], r)
check("H12 its seats follow", d(r, "shift", "seats", "occupiedSeats") == 1, r)
st, r = call("GET", f"/shift/detail?shift_id={OUTB}", OWNER)
check("H13 the outbound shift is not a return itself", not d(r, "shift", "returnOfShiftId"), r)

# it is edited like any other shift
st, r = call("PATCH", "/shift", OWNER, {"shiftId": RET, "locations": [{**back[0], "time": "17:15"}, back[1]]})
check("H14 the return can be updated on its own", st == 200 and d(r, "shift", "startTime") == "17:15", (st, r))
st, r = call("GET", f"/shift/detail?shift_id={OUTB}", OWNER)
check("H15 and the outbound shift stayed as it was", d(r, "shift", "startTime") == "08:00", r)
st, r = call("GET", "/shift?page=1", OWNER)
check("H16 both are listed", {OUTB, RET} <= {x["id"] for x in (d(r, "shifts") or [])}, (st, r))

# a term shift gets a term return, a return without anybody on it may have any route
st, r = call("POST", "/shift", OWNER, {"driverId": D2_ID, "vehicleId": V2, "daysOfWeek": [4], "startDate": START, "endDate": LATER,
                                        "term": True, "locations": route("T Out A", "T Out B", "10:00", "10:30"), "passengers": [],
                                        "returnShift": {"locations": route("T Ret B", "T Ret C", "11:00", "11:30") + [
                                            {"location": "T Ret D", "lat": 33.8, "lng": 73.2, "time": "12:00"}]}})
TOUT, TRET = d(r, "shiftId"), d(r, "returnShiftId")
check("H17 a term shift builds a return of the same kind, with any route when nobody rides", st == 200 and bool(TRET), (st, r))
st, r = call("GET", f"/shift/detail?shift_id={TRET}", OWNER)
check("H18 the return is a term shift with the same end", d(r, "shift", "term") is True and d(r, "shift", "endDate") == LATER, r)

# deleting the outbound shift leaves the return standing, with nothing pointing at what is gone
st, r = call("DELETE", f"/shift?shift_id={OUTB}", OWNER)
check("H19 the shift is deleted on its own", st == 200, (st, r))
st, r = call("GET", f"/shift/detail?shift_id={RET}", OWNER)
check("H20 its way back stays, pointing at nothing", st == 200 and not d(r, "shift", "returnOfShiftId"), (st, r))
check("H21 no shift points at a shift that is gone",
      sql("SELECT count(*) FROM shifts r WHERE r.return_of_shift_id <> '' AND NOT EXISTS (SELECT 1 FROM shifts o WHERE o.id=r.return_of_shift_id)") == "0")

# =============================================================================
section("G · integrity")
# =============================================================================
check("G1 no shift is over its seats", sql("SELECT count(*) FROM shifts WHERE occupied_seats > seat_capacity") == "0")
check("G2 no passenger is waiting twice on a shift",
      sql("SELECT count(*) FROM (SELECT 1 FROM shift_join_requests WHERE status='pending' GROUP BY shift_id, passenger_id HAVING count(*) > 1) x") == "0")
check("G3 no waiting request is on a finished shift",
      sql("SELECT count(*) FROM shift_join_requests r JOIN shifts s ON s.id=r.shift_id WHERE r.status='pending' AND s.status<>'active'") == "0")
check("G4 every approved request has a rider",
      sql(f"SELECT count(*) FROM shift_join_requests r WHERE r.status='approved' AND r.service_id='{S}' AND NOT EXISTS (SELECT 1 FROM shift_passengers p WHERE p.shift_id=r.shift_id AND p.passenger_id=r.passenger_id)") == "0")

print(f"\n{len(PASS)} passed, {len(FAIL)} failed")
if FAIL:
    print("FAILED:\n  " + "\n  ".join(FAIL))
    sys.exit(1)
