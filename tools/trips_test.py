#!/usr/bin/env python3
"""Trip tracking under pressure: the races, the owner changing a shift while its trip is
under way, the rule that a vehicle is on one trip at a time, and the scheduler closing
the trips nobody finished. flow_test walks the happy path and its refusals, this tries
to break it, and reads the database to see what really happened."""
import base64
import json
import os
import socket
import struct
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from datetime import datetime, timedelta, timezone

BASE = os.environ.get("SATH_BASE", "http://localhost:5107")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
DB = os.environ.get("QA_DB", "rideshare_qa")
PW = "Golang@12122"
WS_HOST = os.environ.get("QA_WS_HOST", "localhost")
WS_PORT = int(os.environ.get("QA_WS_PORT", "5001"))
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


class Socket:
    """The little of a websocket client these tests need, on the standard library."""

    def __init__(self, path="/ws/chat"):
        self.sock = socket.create_connection((WS_HOST, WS_PORT), timeout=10)
        key = base64.b64encode(os.urandom(16)).decode()
        self.sock.sendall((f"GET {path} HTTP/1.1\r\nHost: {WS_HOST}\r\nUpgrade: websocket\r\n"
                           f"Connection: Upgrade\r\nSec-WebSocket-Key: {key}\r\n"
                           "Sec-WebSocket-Version: 13\r\n\r\n").encode())
        self.buffer = b""
        while b"\r\n\r\n" not in self.buffer:
            self.buffer += self.sock.recv(4096)
        head, self.buffer = self.buffer.split(b"\r\n\r\n", 1)
        assert b" 101 " in head.split(b"\r\n")[0], head

    def send(self, obj):
        payload = json.dumps(obj).encode()
        mask = os.urandom(4)
        size = len(payload)
        head = bytes([0x81, 0x80 | size]) if size < 126 else bytes([0x81, 0x80 | 126]) + struct.pack(">H", size)
        self.sock.sendall(head + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(payload)))

    def _read(self, n):
        while len(self.buffer) < n:
            chunk = self.sock.recv(4096)
            if not chunk:
                raise EOFError
            self.buffer += chunk
        out, self.buffer = self.buffer[:n], self.buffer[n:]
        return out

    def frame(self, timeout=5):
        self.sock.settimeout(timeout)
        while True:
            first, second = self._read(2)
            size = second & 0x7F
            if size == 126:
                size = struct.unpack(">H", self._read(2))[0]
            elif size == 127:
                size = struct.unpack(">Q", self._read(8))[0]
            payload = self._read(size)
            if first & 0x0F == 8:
                raise EOFError
            if first & 0x0F == 1:
                return json.loads(payload)

    def drain(self, wait=1.0):
        frames = []
        try:
            while True:
                frames.append(self.frame(wait))
        except (socket.timeout, TimeoutError, EOFError):
            return frames

    def close(self):
        self.sock.close()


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


if (NOW + timedelta(minutes=50)).date() != NOW.date():
    print("too close to midnight PKT for today's trips, rerun after 00:00")
    sys.exit(1)

# =============================================================================
section("setup · a service with three drivers, two vans and three passengers")
# =============================================================================
OWNER, OWNER_ID, VO = driver_with_vehicle(1, "Trip Owner", f"QT-{SUF}-O", 6)
D2, D2_ID, V2 = driver_with_vehicle(2, "Trip Driver Two", f"QT-{SUF}-2", 6)
D3, D3_ID, _ = driver_with_vehicle(3, "Trip Driver Three", f"QT-{SUF}-3", 4)
st, r = call("POST", "/pickdrop", OWNER, {"name": f"Trip QA {SUF}", "description": "", "vehicleIds": [VO], "advertisement": {
    "title": "Trip QA school run", "description": "", "fare": 6000, "daysOfWeek": [1, 2, 3, 4, 5],
    "startTime": "06:30", "endTime": "08:30", "locations": [{"location": "Stop A", "lat": 33.6, "lng": 73.0},
                                                             {"location": "Stop B", "lat": 33.7, "lng": 73.1}]}})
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

# the driver's phone, in the form the Traccar client SDK posts, and what the others get
def post_form(token, **fields):
    req = urllib.request.Request(API + "/shift/trip/location", data=urllib.parse.urlencode(fields).encode(), method="POST")
    req.add_header("Authorization", "Bearer " + token)
    try:
        with urllib.request.urlopen(req, timeout=25) as r:
            return r.status, json.loads(r.read())
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read() or b"{}")


def listen(token):
    sock = Socket()
    sock.send({"type": "auth", "token": token})
    sock.frame()
    return sock


def next_event(sock, kind, timeout=5):
    try:
        while True:
            frame = sock.frame(timeout)
            if frame is None:
                return None
            if frame.get("type") == kind:
                return frame.get("data")
    except OSError:
        return None


def where(token, shift_id=None, prefix=""):
    return call("GET", f"{prefix}/shift/trip/location?shift_id={shift_id or X}&date={TODAY}", token)


owner_ws, rider_ws, outsider_ws = listen(OWNER), listen(PA), listen(PC)
now = int(time.time())
st, r = post_form(D2, id="phone-1", lat="33.70001", lon="73.05001", speed="10", bearing="180", accuracy="5",
                  timestamp=str(now), batt="80", charge="false")
check("L1 a form post the way the SDK sends it is taken", st == 200 and d(r, "location", "speedKmh") == 18.5, (st, r))
for name, sock in (("owner", owner_ws), ("passenger", rider_ws)):
    event = next_event(sock, "trip.location")
    check(f"L2 the {name} is sent the point", bool(event) and event["shiftId"] == X and event["location"]["latitude"] == 33.70001, event)
check("L3 somebody not on the trip is sent nothing", next_event(outsider_ws, "trip.location", 2) is None)
st, r = post_form(D2, lat="1.5", lon="2.5", timestamp=str(now - 60))
check("L4 a point older than the last one is dropped",
      st == 200 and where(OWNER)[1]["data"]["location"]["latitude"] == 33.70001, (st, r))
check("L4 and nobody is sent it", next_event(rider_ws, "trip.location", 2) is None)
st, r = post_form(D2, lat="33.7", lon="73.0", timestamp=str(now + 86400))
check("L5 a phone clock running ahead is pulled back to now", st == 200 and d(r, "location", "recordedAt")[:4] == TODAY[:4]
      and d(r, "location", "recordedAt")[:10] == TODAY, (st, r))
for bad in ({"lat": "91", "lon": "73"}, {"lat": "NaN", "lon": "73"}, {"lat": "33", "lon": "73", "speed": "Inf"}, {"lat": "33"}):
    st, r = post_form(D2, **bad)
    check(f"L6 {bad} is refused", st == 400, (st, r))
st, r = post_form(D3, lat="33", lon="73")
check("L7 a driver with no trip under way cannot post", st == 409, (st, r))
st, r = where(D3)
check("L8 a driver not on it cannot read it", st == 400, (st, r))
st, r = where(PB, prefix="/passenger")
check("L8 a passenger on it can", st == 200 and d(r, "sharing") is True, (st, r))

ends_at = occurrence(X, "ends_at")
sql(f"UPDATE shift_occurrences SET starts_at='{TODAY} 00:00', ends_at='{TODAY} 00:01', started_at=now() - interval '3 hours' "
    f"WHERE shift_id='{X}' AND occurrence_date='{TODAY}'")
st, r = post_form(D2, lat="33", lon="73")
check("L9 long after its end time nothing more is taken", st == 409, (st, r))
st, r = where(OWNER)
check("L9 or shown", st == 200 and d(r, "sharing") is False and d(r, "location") is None, (st, r))
sql(f"UPDATE shift_occurrences SET starts_at='{TODAY} {clock(10)}', ends_at='{ends_at}', started_at=now() "
    f"WHERE shift_id='{X}' AND occurrence_date='{TODAY}'")

# changed underneath, so that the handover pushes counted in B8 are still sent once
handover = f"UPDATE shift_occurrences SET driver_id='{{}}' WHERE shift_id='{X}' AND occurrence_date='{TODAY}'"
sql(handover.format(D3_ID))
st, r = where(OWNER)
check("L10 a new driver does not show where the last one was", st == 200 and d(r, "location") is None, (st, r))
st, r = post_form(D2, lat="33", lon="73")
check("L10 the old driver can no longer post", st == 409, (st, r))
sql(handover.format(D2_ID))
if os.environ.get("SERVER_LOG"):
    logged = open(os.environ["SERVER_LOG"], errors="replace").read()
    check("L11 no coordinates in the server's log", "33.70001" not in logged)
check("L12 nothing is sent about ending while the trip runs", next_event(owner_ws, "trip.ended", 1) is None)
ended_ws = listen(PB)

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
event = next_event(ended_ws, "trip.ended", 8)
check("L13 followers are told when the last stop ends the trip", bool(event) and event["shiftId"] == X and event["sharing"] is False, event)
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
section("F · the driver marks who is absent, and the owner sees it")
# =============================================================================
TOMORROW = (NOW + timedelta(days=1)).strftime("%Y-%m-%d")
st, r = call("POST", "/shift", OWNER, {
    "driverId": D2_ID, "vehicleId": V2, "daysOfWeek": [1, 2, 3, 4, 5, 6, 7], "startDate": TODAY,
    "endDate": (NOW + timedelta(days=2)).strftime("%Y-%m-%d"),
    "locations": [place("Stop Y1", 40), place("Stop Y2", 42), place("Stop Y3", 44), place("Stop Y4", 46)],
    "passengers": [{"passengerId": PA_ID, "locationSequence": 1}, {"passengerId": PB_ID, "locationSequence": 2},
                   {"passengerId": PC_ID, "locationSequence": 3}]})
Y = d(r, "shiftId")
check("F0 (setup) run Y with three passengers", st == 200, (st, r))


def mark(token, ids, status="absent", date=TODAY):
    return call("PATCH", "/shift/trip/attendance", token, {"shiftId": Y, "date": date, "passengerIds": ids, "status": status})


def attendance_of(passenger_id, date=TODAY):
    return sql(f"SELECT a.status || ':' || a.marked_by FROM shift_attendances a JOIN shift_occurrences o ON o.id = a.occurrence_id "
               f"WHERE o.shift_id='{Y}' AND o.occurrence_date='{date}' AND a.passenger_id='{passenger_id}'")


def pushes(user_id, like):
    return int(sql(f"SELECT count(*) FROM notification_requests WHERE user_id='{user_id}' AND message LIKE '{like}'") or 0)


st, r = mark(D3, [PA_ID])
check("F1 a driver who does not drive the trip cannot mark it", st == 400 and "not the driver" in str(r.get("message")), (st, r))
st, r = mark(OWNER, [PA_ID])
check("F1 nor can the owner, it is the driver's call", st == 400, (st, r))
for label, body in (("no passengers", {"passengerIds": []}), ("a bad status", {"status": "late"}),
                    ("a passenger twice", {"passengerIds": [PA_ID, PA_ID]})):
    payload = {"shiftId": Y, "date": TODAY, "passengerIds": [PA_ID], "status": "absent", **body}
    st, r = call("PATCH", "/shift/trip/attendance", D2, payload)
    check(f"F2 {label} is refused", st == 400, (st, r))
st, r = mark(D2, [PA_ID], date=(NOW + timedelta(days=91)).strftime("%Y-%m-%d"))
check("F2 a day past the horizon is refused", st == 400, (st, r))

st, r = mark(D2, [PA_ID, D3_ID])
check("F3 somebody not on the trip refuses the whole call", st == 400 and D3_ID in str(r.get("message")), (st, r))
check("F3 and nobody was marked", attendance_of(PA_ID) == "present:", attendance_of(PA_ID))

st, r = mark(D2, [PA_ID])
absent = d(r, "absent") or []
check("F4 the driver marks a passenger absent ahead of the trip", st == 200 and [x["passengerId"] for x in absent] == [PA_ID], (st, r))
check("F4 the answer says the driver marked them", absent and absent[0]["markedBy"] == "driver" and absent[0]["status"] == "absent", absent)
check("F4 and the stop shows them absent",
      [p["status"] for s_ in (d(r, "stops") or []) for p in s_["passengers"] if p["passengerId"] == PA_ID] == ["absent"])
check("F4 the database agrees", attendance_of(PA_ID) == "absent:driver", attendance_of(PA_ID))

st, r = call("GET", f"/shift/trip?shift_id={Y}&date={TODAY}", OWNER)
check("F5 the owner sees who is absent and who marked them",
      st == 200 and [(x["passengerId"], x["markedBy"]) for x in (d(r, "absent") or [])] == [(PA_ID, "driver")], (st, r))
check("F5 with the passenger's number", (d(r, "absent") or [{}])[0].get("passengerMobile") == M(4), d(r, "absent"))
check("F5 and the trip counts one absent, two travelling",
      d(r, "trip", "absentCount") == 1 and d(r, "trip", "presentCount") == 2, d(r, "trip"))
st, r = call("GET", f"/shift/service/trips?date={TODAY}&page=1", OWNER)
check("F5 the owner's list of trips counts it too",
      [x["absentCount"] for x in (d(r, "trips") or []) if x["shiftId"] == Y] == [1], (st, r))
st, r = call("GET", f"/shift/trips?date={TODAY}&page=1", D2)
check("F5 and so does the driver's", [x["absentCount"] for x in (d(r, "trips") or []) if x["shiftId"] == Y] == [1], (st, r))
st, r = call("GET", f"/passenger/shift/trip?shift_id={Y}&date={TODAY}", PB)
check("F5 a fellow passenger sees the absence without the number",
      st == 200 and [x.get("passengerMobile", "") for x in (d(r, "absent") or [])] == [""], (st, r))

time.sleep(1.5)
check("F6 the passenger is told the driver marked them absent",
      pushes(PA_ID, "Your driver Trip Driver Two marked you absent%") == 1)
check("F6 the owner is told who, once",
      pushes(OWNER_ID, "Driver Trip Driver Two marked 1 passenger(s) absent%Rider A%") == 1)

statuses = race(lambda: mark(D2, [PA_ID]))
time.sleep(1.5)
check("F7 marking somebody already absent again is fine", statuses == [200] * 6, statuses)
check("F7 and tells nobody twice", pushes(PA_ID, "Your driver%absent%") == 1)

st, r = call("PATCH", "/passenger/shift/attendance", PA, {"shiftId": Y, "date": TODAY, "status": "present"})
check("F8 the passenger can still say they travel after all", st == 200, (st, r))
check("F8 and the record says they changed it", attendance_of(PA_ID) == "present:passenger", attendance_of(PA_ID))
st, r = mark(D2, [PA_ID, PB_ID], status="present")
check("F8 marking people present who already are changes nothing",
      st == 200 and d(r, "absent") == [] and attendance_of(PB_ID) == "present:", (st, r))

st, r = mark(D2, [PB_ID, PC_ID], date=TOMORROW)
check("F9 the driver marks two absent for tomorrow, before that trip is written",
      st == 200 and sorted(x["passengerId"] for x in (d(r, "absent") or [])) == sorted([PB_ID, PC_ID]), (st, r))
check("F9 tomorrow's absences do not touch today's trip", attendance_of(PB_ID) == "present:" and attendance_of(PC_ID) == "present:")

# the trip under way: rider A does not turn up at stop 1, rider B is not at stop 2
mark(D2, [PA_ID])
st, r = call("POST", "/shift/trip/start", D2, {"shiftId": Y})
check("F10 the driver starts the trip", st == 200, (st, r))
st, r = call("POST", "/shift/trip/reached", D2, {"shiftId": Y, "sequence": 3})
check("F10 the stop of a no show is not a reason to wait, but the next one is",
      st == 400 and "Stop Y2" in str(r.get("message")), (st, r))
st, r = mark(D2, [PB_ID])
check("F11 the driver marks a no show while the trip is under way", st == 200 and len(d(r, "absent") or []) == 2, (st, r))
st, r = call("POST", "/shift/trip/reached", D2, {"shiftId": Y, "sequence": 4})
check("F11 a stop still somebody's is not gone past", st == 400 and "Stop Y3" in str(r.get("message")), (st, r))
st, r = call("POST", "/shift/trip/reached", D2, {"shiftId": Y, "sequence": 3})
check("F11 the stops of the absent are skipped on the way",
      st == 200 and [s_["status"] for s_ in (d(r, "stops") or [])] == ["skipped", "skipped", "reached", "pending"], (st, r))
st, r = mark(D2, [PB_ID], status="present")
check("F12 nobody is put back on at a stop already gone past", st == 400 and "Stop 2" in str(r.get("message")), (st, r))
check("F12 so they stay absent", attendance_of(PB_ID) == "absent:driver", attendance_of(PB_ID))
st, r = mark(D2, [PC_ID])
check("F12 at a stop just reached a no show is marked", st == 200 and attendance_of(PC_ID) == "absent:driver", (st, r))
st, r = mark(D2, [PC_ID], status="present")
check("F12 and put right when they turn up after all", st == 200 and attendance_of(PC_ID) == "present:driver", (st, r))
st, r = call("POST", "/shift/trip/reached", D2, {"shiftId": Y, "sequence": 4})
check("F13 the trip is completed", st == 200 and d(r, "trip", "status") == "completed", (st, r))
st, r = mark(D2, [PC_ID])
check("F13 once it is over its attendance stays as it is", st == 400 and "completed" in str(r.get("message")), (st, r))
st, r = call("GET", f"/shift/trip?shift_id={Y}&date={TODAY}", OWNER)
check("F14 afterwards the owner still sees who did not travel",
      sorted(x["passengerId"] for x in (d(r, "absent") or [])) == sorted([PA_ID, PB_ID]), (st, r))
call("DELETE", f"/shift?shift_id={Y}", OWNER)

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
