#!/usr/bin/env python3
"""Trip tracking under pressure: the races, the owner changing a shift while its trip is
under way, the rule that a vehicle is on one trip at a time, and the scheduler closing
the trips nobody finished. flow_test walks the happy path and its refusals, this tries
to break it, and reads the database to see what really happened."""
import json
import os
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request
import uuid
from datetime import datetime, timedelta, timezone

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
    return f"+9233{SUF}{n:04d}"


def section(t):
    print("\n" + "=" * 78 + "\n" + t + "\n" + "=" * 78)


def onboard(mobile, role, name):
    st, r = call("POST", f"/user/register/{role}", OPEN_TOKEN,
                 {"deviceId": "qa", "mobile": mobile, "name": name, "gender": "female", "password": PW})
    call("POST", "/otp/verify", OPEN_TOKEN,
         {"mobile": mobile, "otp": d(r, "tempOTP"), "operation": "ACTIVATE_ROLE_" + role.upper()})
    st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": mobile, "password": PW})
    return d(r, "sessionId"), d(r, "user", "id")


def driver_with_vehicle(n, name, plate, seats):
    token, user_id = onboard(M(n), "driver", name)
    call("POST", "/driver/pin", token, {"pin": "303030"})
    st, r = call("POST", "/vehicle/register", token,
                 {"vehicleNumber": plate, "vehicleInfo": "Van", "numberOfSeats": seats,
                  "hasAC": True, "hasHeating": False, "pin": "303030"})
    return token, user_id, d(r, "vehicleId")


def race(fn, n=6):
    results = []
    threads = [threading.Thread(target=lambda: results.append(fn())) for _ in range(n)]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    return [status for status, _ in results]


def notified(token, title, shift_id, timeout=20):
    deadline = time.time() + timeout
    while time.time() < deadline:
        st, r = call("GET", "/user/notifications?page=1", token)
        if any(n.get("title") == title and (n.get("data") or {}).get("shiftId") == shift_id
               for n in (d(r, "notifications") or [])):
            return True
        time.sleep(1)
    return False


PKT = timezone(timedelta(hours=5))
NOW = datetime.now(PKT)
TODAY = NOW.strftime("%Y-%m-%d")
DOW = NOW.isoweekday()


def clock(minutes):
    return (NOW + timedelta(minutes=minutes)).strftime("%H:%M")


def place(name, minutes):
    return {"location": name, "lat": 33.6, "lng": 73.0, "time": clock(minutes)}


if (NOW + timedelta(minutes=40)).date() != NOW.date():
    print("too close to midnight PKT for today's trips, rerun after 00:00")
    sys.exit(1)

# =============================================================================
section("setup · a service with three drivers, two vans and three passengers")
# =============================================================================
OWNER, OWNER_ID, VO = driver_with_vehicle(1, "Trip Owner", f"QT-{SUF}-O", 6)
D2, D2_ID, V2 = driver_with_vehicle(2, "Trip Driver Two", f"QT-{SUF}-2", 6)
D3, D3_ID, _ = driver_with_vehicle(3, "Trip Driver Three", f"QT-{SUF}-3", 4)
st, r = call("POST", "/pickdrop", OWNER, {"name": f"Trip QA {SUF}", "description": "", "vehicleIds": [VO]})
S = d(r, "serviceId")
check("S0 the service is enabled", st == 200, (st, r))

call("POST", "/pickdrop/request", D2, {"serviceId": S, "vehicleIds": [V2]})
call("POST", "/pickdrop/request", D3, {"serviceId": S, "vehicleIds": []})
riders = {}
for n, name in ((4, "Rider A"), (5, "Rider B"), (6, "Rider C")):
    token, user_id = onboard(M(n), "passenger", name)
    call("POST", "/passenger/pickdrop/request", token, {"serviceId": S})
    riders[name] = (token, user_id)
PA, PA_ID = riders["Rider A"]
PB, PB_ID = riders["Rider B"]
PC, PC_ID = riders["Rider C"]

decisions = []
for kind, key, value in (("driver", "driverId", "requestId"), ("vehicle", "vehicleId", "requestId"),
                         ("passenger", "passengerId", "requestId")):
    st, r = call("GET", f"/pickdrop/requests?type={kind}&page=1", OWNER)
    decisions += [{"type": kind, "requestId": x[value], "action": "approve"} for x in (d(r, "requests") or [])]
st, r = call("PATCH", "/pickdrop/requests", OWNER, {"decisions": decisions})
check("S1 every member is approved", len(d(r, "applied") or []) == 6, (st, r))


def today_shift(driver_id, vehicle_id, stops, passengers):
    st, r = call("POST", "/shift", OWNER, {
        "driverId": driver_id, "vehicleId": vehicle_id, "daysOfWeek": [DOW], "startDate": TODAY, "endDate": TODAY,
        "locations": stops, "passengers": passengers})
    return st, r, d(r, "shiftId")


# X: the member driver's run, a stop nobody travels from before the last one
st, r, X = today_shift(D2_ID, V2, [place("Stop X1", 10), place("Stop X2", 12), place("Stop X3", 14), place("Stop X4", 16)],
                       [{"passengerId": PA_ID, "locationSequence": 1}, {"passengerId": PB_ID, "locationSequence": 2}])
check("S2 today's run X is created", st == 200, (st, r))
# P and Q: one van, two drivers, one trip straight after the other
st, r, P = today_shift(OWNER_ID, VO, [place("Stop P1", 20), place("Stop P2", 22)],
                       [{"passengerId": PC_ID, "locationSequence": 1}])
check("S3 the owner's run P is created", st == 200, (st, r))
st, r, Q = today_shift(D3_ID, VO, [place("Stop Q1", 24), place("Stop Q2", 26)], [])
check("S4 run Q on the same van is created", st == 200, (st, r))


def occurrence(shift_id, column):
    return sql(f"SELECT {column} FROM shift_occurrences WHERE shift_id='{shift_id}' AND occurrence_date='{TODAY}'")


# =============================================================================
section("A · a double tapped start and a double tapped stop happen once")
# =============================================================================
statuses = race(lambda: call("POST", "/shift/trip/start", D2, {"shiftId": X}))
check("A1 six starts at once start the trip once", sorted(statuses) == [200] + [400] * 5, statuses)
check("A1 and it is under way", occurrence(X, "status") == "in_transit", occurrence(X, "status"))
check("A1 with when it started", occurrence(X, "started_at IS NOT NULL") == "t")

statuses = race(lambda: call("POST", "/shift/trip/reached", D2, {"shiftId": X, "sequence": 1}))
check("A2 six marks of one stop reach it once", sorted(statuses) == [200] + [400] * 5, statuses)
check("A2 one stop row is kept",
      sql(f"SELECT count(*) FROM shift_occurrence_stops s JOIN shift_occurrences o ON o.id = s.occurrence_id "
          f"WHERE o.shift_id='{X}' AND o.occurrence_date='{TODAY}'") == "1")
check("A2 and the trip remembers the stop", occurrence(X, "reached_sequence") == "1")

st, r = call("POST", "/passenger/shift/rating", PA, {"shiftId": X, "date": TODAY, "rating": 5, "comment": "On time"})
check("A3 a trip its driver started early can be rated before its start time", st == 200, (st, r))

# =============================================================================
section("B · the owner changing the shift leaves the trip under way alone")
# =============================================================================
route_before = occurrence(X, "route")
st, r = call("PATCH", "/shift", OWNER, {"shiftId": X, "locations": [
    place("Stop X1", 10), place("Stop X2", 12), place("Stop X3", 14), place("Stop X4", 18)]})
check("B1 the owner edits the route while the trip is under way", st == 200, (st, r))
check("B1 the trip keeps the route it started with", occurrence(X, "route") == route_before)
check("B1 and its times", occurrence(X, "ends_at") == f"{TODAY} {clock(16)}", occurrence(X, "ends_at"))
check("B1 and is still under way", occurrence(X, "status") == "in_transit")

st, r = call("PUT", "/shift/passengers", OWNER, {"shiftId": X, "remove": [PB_ID]})
check("B2 the owner takes a passenger off while the trip is under way", st == 200, (st, r))
check("B2 who was on the trip stays on it",
      sql(f"SELECT count(*) FROM shift_attendances a JOIN shift_occurrences o ON o.id = a.occurrence_id "
          f"WHERE o.shift_id='{X}' AND o.occurrence_date='{TODAY}' AND a.passenger_id='{PB_ID}'") == "1")

st, r = call("PUT", "/shift/passengers", OWNER, {"shiftId": X, "add": [{"passengerId": PC_ID, "locationSequence": 3}]})
check("B3 the owner puts a passenger on while the trip is under way", st == 200, (st, r))
check("B3 they join the shift but not the trip already driven",
      sql(f"SELECT count(*) FROM shift_attendances a JOIN shift_occurrences o ON o.id = a.occurrence_id "
          f"WHERE o.shift_id='{X}' AND o.occurrence_date='{TODAY}' AND a.passenger_id='{PC_ID}'") == "0")

# the trip is under way and its van breaks down, or its driver cannot go on: the owner hands it over
import time as _t
before_d3 = int(sql(f"SELECT count(*) FROM notification_requests WHERE user_id='{D3_ID}'") or 0)
st, r = call("PATCH", "/shift", OWNER, {"shiftId": X, "driverId": D3_ID})
check("B6 the owner replaces the driver while the trip is under way", st == 200 and d(r, "shift", "driverId") == D3_ID, (st, r))
check("B6 the trip is now the new driver's", occurrence(X, "driver_id") == D3_ID, occurrence(X, "driver_id"))
check("B6 with their name on it", occurrence(X, "driver_name") == "Trip Driver Three", occurrence(X, "driver_name"))
check("B6 still under way, route untouched", occurrence(X, "status") == "in_transit" and occurrence(X, "route") == route_before)
st, r = call("POST", "/shift/trip/reached", D2, {"shiftId": X, "sequence": 2})
check("B7 the old driver can no longer mark its stops", st == 400, (st, r))
st, r = call("POST", "/shift/trip/reached", D3, {"shiftId": X, "sequence": 4})
check("B7 the new driver is the one answered about the stops, not refused as a stranger",
      st == 400 and "Stop X2" in str(r.get("message")), (st, r))
st, r = call("GET", f"/shift/trip?shift_id={X}&date={TODAY}", D3)
check("B7 and sees the trip", st == 200, (st, r))
_t.sleep(1.5)
check("B8 the new driver was told to take over",
      sql(f"SELECT count(*) FROM notification_requests WHERE user_id='{D3_ID}' AND title='Take Over A Trip'") == "1")
check("B8 the old driver was told it is no longer theirs",
      sql(f"SELECT count(*) FROM notification_requests WHERE user_id='{D2_ID}' AND message LIKE 'You are no longer driving the trip%'") == "1")
check("B8 the passenger on the trip was told who drives now",
      sql(f"SELECT count(*) FROM notification_requests WHERE user_id='{PA_ID}' AND title='Your Trip Has A New Driver'") == "1")

# somebody already driving another trip, or a van already out, cannot take this one over
sql(f"UPDATE shift_occurrences SET status='in_transit', started_at=now() WHERE shift_id='{P}' AND occurrence_date='{TODAY}'")
check("B9 (setup) the owner's trip in the van is under way", occurrence(P, "status") == "in_transit", occurrence(P, "status"))
st, r = call("PATCH", "/shift", OWNER, {"shiftId": X, "driverId": OWNER_ID})
check("B9 the owner, busy on another trip under way, cannot take this one over", st == 400 and "another trip" in str(r.get("message")), (st, r))
st, r = call("PATCH", "/shift", OWNER, {"shiftId": X, "vehicleId": VO})
check("B9 nor can the van that is out on that trip", st == 400 and "another trip" in str(r.get("message")), (st, r))
check("B9 so the trip stays as it was", occurrence(X, "driver_id") == D3_ID and occurrence(X, "vehicle_id") != VO)
sql(f"UPDATE shift_occurrences SET status='scheduled', started_at=NULL WHERE shift_id='{P}' AND occurrence_date='{TODAY}'")

st, r = call("PATCH", "/shift", OWNER, {"shiftId": X, "vehicleId": VO})
check("B11 the owner swaps the van too while it is under way", st == 200 and d(r, "shift", "vehicleId") == VO, (st, r))
check("B11 the trip rides in the new van", occurrence(X, "vehicle_id") == VO)
check("B11 and shows its number", occurrence(X, "vehicle_number") == sql(f"SELECT vehicle_number FROM vehicles WHERE id='{VO}'"))

st, r = call("DELETE", f"/shift?shift_id={X}", OWNER)
check("B4 the owner cannot delete the shift while its trip is under way", st == 400 and "under way" in str(r.get("message")), (st, r))
check("B4 the trip carries on for its driver to finish", occurrence(X, "status") == "in_transit")
st, r = call("POST", "/shift/trip/reached", D3, {"shiftId": X, "sequence": 4})
check("B5 a stop somebody was still waiting at cannot be gone past", st == 400 and "Stop X2" in str(r.get("message")), (st, r))
call("POST", "/shift/trip/reached", D3, {"shiftId": X, "sequence": 2})
st, r = call("POST", "/shift/trip/reached", D3, {"shiftId": X, "sequence": 4})
check("B5 the driver finishes the trip", st == 200 and d(r, "trip", "status") == "completed", (st, r))
check("B5 every stop is accounted for",
      sql(f"SELECT string_agg(s.sequence || ':' || s.status, ',' ORDER BY s.sequence) FROM shift_occurrence_stops s "
          f"JOIN shift_occurrences o ON o.id = s.occurrence_id WHERE o.shift_id='{X}' AND o.occurrence_date='{TODAY}'")
      == "1:reached,2:reached,3:skipped,4:reached")
st, r = call("DELETE", f"/shift?shift_id={X}", OWNER)
check("B5 once the trip is over the owner deletes the shift", st == 200, (st, r))
st, r = call("GET", "/passenger/shift/trips?status=completed&page=1", PA)
check("B6 the passenger still finds the finished trip", X in [x["shiftId"] for x in (d(r, "trips") or [])], (st, r))

# =============================================================================
section("C · one van, two drivers: the second waits for the first")
# =============================================================================
st, r = call("POST", "/shift/trip/start", OWNER, {"shiftId": P})
check("C1 the owner starts their trip in the van", st == 200, (st, r))
st, r = call("POST", "/shift/trip/start", D3, {"shiftId": Q})
check("C2 another driver cannot take the van while it is on a trip",
      st == 400 and "still on the trip" in str(r.get("message")), (st, r))
call("POST", "/shift/trip/reached", OWNER, {"shiftId": P, "sequence": 1})
call("POST", "/shift/trip/reached", OWNER, {"shiftId": P, "sequence": 2})
st, r = call("POST", "/shift/trip/start", D3, {"shiftId": Q})
check("C3 once the van is free the next trip starts", st == 200, (st, r))
st, r = call("POST", "/shift/trip/reached", D3, {"shiftId": Q, "sequence": 2})
check("C4 a trip nobody travels on goes straight to its last stop", st == 200 and d(r, "trip", "status") == "completed", (st, r))
st, r = call("GET", "/shift/trips?page=1", D3)
check("C5 a driver's list holds only the trips they drive, a handed over one included",
      sorted(x["shiftId"] for x in (d(r, "trips") or [])) == sorted([Q, X]), (st, r))
st, r = call("GET", f"/shift/trip?shift_id={P}&date={TODAY}", D3)
check("C6 and they cannot read a trip they did not drive", st == 400, (st, r))

# =============================================================================
section("D · the scheduler closes what nobody finished")
# =============================================================================
four_ago, three_ago = NOW - timedelta(hours=4), NOW - timedelta(hours=3)
two_ago, one_ago = NOW - timedelta(hours=2), NOW - timedelta(hours=1)
synthetic = {}


def plant(label, status, driver_id, start, end, started=None):
    occurrence_id, shift_id = str(uuid.uuid4()), str(uuid.uuid4())
    synthetic[label] = (occurrence_id, shift_id)
    started_at = f"now() - interval '{started}'" if started else "NULL"
    return sql(f"""INSERT INTO shift_occurrences (id, shift_id, service_id, occurrence_date, start_time, end_time,
        starts_at, ends_at, driver_id, vehicle_id, shift_name, service_name, driver_name, driver_mobile, vehicle_number,
        route, status, started_at, auto_completed, reached_sequence, created_at, updated_at)
      VALUES ('{occurrence_id}', '{shift_id}', '{S}', '{start:%Y-%m-%d}', '{start:%H:%M}', '{end:%H:%M}',
        '{start:%Y-%m-%d %H:%M}', '{end:%Y-%m-%d %H:%M}', '{driver_id}', '{uuid.uuid4()}', 'QT-{label}', 'Trip QA',
        'Planted Driver', '', 'QT-{label}', '[]', '{status}', {started_at}, false, 0, now(), now())""")


plant("never-started", "scheduled", D3_ID, four_ago, three_ago)
plant("abandoned", "in_transit", str(uuid.uuid4()), four_ago, three_ago, started="4 hours")
plant("late-start", "in_transit", str(uuid.uuid4()), four_ago, three_ago, started="30 minutes")
plant("within-grace", "scheduled", D3_ID, two_ago, one_ago)
plant("owner-drove", "scheduled", OWNER_ID, four_ago, three_ago)


def status_of(label):
    return sql(f"SELECT status FROM shift_occurrences WHERE id='{synthetic[label][0]}'")


deadline = time.time() + 45
while time.time() < deadline and status_of("never-started") == "scheduled":
    time.sleep(2)

check("D1 a trip nobody started two hours after its end is missed", status_of("never-started") == "missed",
      status_of("never-started"))
check("D2 a trip started and never finished is completed for its driver",
      sql(f"SELECT status || ':' || auto_completed || ':' || (completed_at IS NOT NULL) FROM shift_occurrences "
          f"WHERE id='{synthetic['abandoned'][0]}'") == "completed:true:true")
check("D3 a driver who set off late is not cut short", status_of("late-start") == "in_transit", status_of("late-start"))
check("D4 a trip still inside its grace stays open", status_of("within-grace") == "scheduled", status_of("within-grace"))
check("D5 the owner's own missed trip is closed too", status_of("owner-drove") == "missed", status_of("owner-drove"))
check("D6 the owner hears of the missed trip", notified(OWNER, "Trip Missed", synthetic["never-started"][1]))
check("D7 and of the trip closed for its driver", notified(OWNER, "Trip Completed", synthetic["abandoned"][1]))
check("D8 but not of a trip they drove themselves", not notified(OWNER, "Trip Missed", synthetic["owner-drove"][1], timeout=3))

sql("DELETE FROM shift_occurrences WHERE id IN (" + ",".join(f"'{o}'" for o, _ in synthetic.values()) + ")")

# =============================================================================
section("E · nothing is left behind")
# =============================================================================
call("DELETE", f"/shift?shift_id={P}", OWNER)
call("DELETE", f"/shift?shift_id={Q}", OWNER)
check("E1 no trip is left under way", sql(f"SELECT count(*) FROM shift_occurrences WHERE service_id='{S}' AND status='in_transit'") == "0")
check("E2 every stop row belongs to a trip",
      sql("SELECT count(*) FROM shift_occurrence_stops s WHERE NOT EXISTS "
          "(SELECT 1 FROM shift_occurrences o WHERE o.id = s.occurrence_id)") == "0")
check("E3 no trip skipped a stop somebody travelled from",
      sql("SELECT count(*) FROM shift_occurrence_stops s JOIN shift_attendances a ON a.occurrence_id = s.occurrence_id "
          "AND a.location_sequence = s.sequence AND a.status = 'present' WHERE s.status = 'skipped'") == "0")

print(f"\n{len(PASS)} passed, {len(FAIL)} failed")
for name in FAIL:
    print("  FAIL", name)
sys.exit(1 if FAIL else 0)
