#!/usr/bin/env python3
"""The risk unifying identity CREATES: one person can now be a shift's driver and
another shift's passenger at the same moment, which no clash check used to have to
consider because a driver id and a passenger id could never be the same person."""
import datetime
import json
import os
import sys
import urllib.error
import urllib.request

BASE = os.environ.get("SATH_BASE", "http://localhost:5107")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", "5001")

PASS, FAIL = [], []
BAHRIA = ("Bahria Town Phase 4", 33.5121, 73.0951)
DHA = ("DHA Phase 2", 33.5350, 73.1350)
ROOTS = ("Roots School F-8", 33.7101, 73.0441)
ALL_DAYS = [1, 2, 3, 4, 5, 6, 7]
D1 = (datetime.date.today() + datetime.timedelta(days=2)).isoformat()
D_END = (datetime.date.today() + datetime.timedelta(days=60)).isoformat()


def at(place, t):
    return {"location": place[0], "lat": place[1], "lng": place[2], "time": t}


def call(method, path, token, body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(API + path, data=data, method=method)
    req.add_header("Authorization", "Bearer " + token)
    if data:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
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


def M(n):
    return f"+9235{SUF}{n:04d}"


def onboard(mobile, role, name):
    st, r = call("POST", f"/user/register/{role}", OPEN_TOKEN,
                 {"deviceId": "qa", "mobile": mobile, "name": name, "gender": "male", "password": PW})
    call("POST", "/otp/verify", OPEN_TOKEN,
         {"mobile": mobile, "otp": d(r, "tempOTP"), "operation": "ACTIVATE_ROLE_" + role.upper()})
    st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": mobile, "password": PW})
    return d(r, "sessionId"), d(r, "user", "id")


print("=" * 78)
print("V · a person cannot drive one shift and ride another at the same time")
print("=" * 78)

# the owner, with two vehicles so two shifts can run side by side
own_m = M(1)
OWNER, OWNER_ID = onboard(own_m, "driver", "Clash Owner")
call("POST", "/driver/pin", OWNER, {"pin": "242424"})
st, r = call("POST", "/vehicle/register", OWNER,
             {"vehicleNumber": f"CL-{SUF}-A", "vehicleInfo": "Hiace", "numberOfSeats": 7,
              "hasAC": True, "hasHeating": False, "pin": "242424"})
V1 = d(r, "vehicleId")
st, r = call("POST", "/vehicle/register", OWNER,
             {"vehicleNumber": f"CL-{SUF}-B", "vehicleInfo": "Corolla", "numberOfSeats": 4,
              "hasAC": True, "hasHeating": False, "pin": "242424"})
V2 = d(r, "vehicleId")
st, r = call("POST", "/pickdrop", OWNER, {"name": f"Clash Service {SUF}", "description": "qa", "vehicleIds": [V1, V2], "advertisement": {"title": "QA school run", "description": "", "fare": 6000, "daysOfWeek": [1, 2, 3, 4, 5],
    "startTime": "06:30", "endTime": "08:30", "locations": [{"location": "Stop A", "lat": 33.6, "lng": 73.0},
                                                             {"location": "Stop B", "lat": 33.7, "lng": 73.1}]}})
S = d(r, "serviceId")
check("V0 the service is up with two vehicles", st == 200 and bool(S), (st, r))

# one person who both drives and rides
both_m = M(2)
BOTH, BOTH_ID = onboard(both_m, "driver", "Drives And Rides")
call("POST", f"/user/register/passenger", OPEN_TOKEN,
     {"deviceId": "qa", "mobile": both_m, "name": "Drives And Rides", "gender": "male", "password": PW})
st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": both_m, "password": PW})
BOTH = d(r, "sessionId")
roles = sorted([x["role"] for x in (d(r, "user", "roles") or [])])
check("V0 they hold both roles on one account", roles == ["driver", "passenger"], roles)

# they join the service on both sides
st, r = call("POST", "/pickdrop/request", BOTH, {"serviceId": S, "vehicleIds": []})
check("V0 they ask to join as a driver", st == 200, (st, r))
st, r = call("POST", "/passenger/pickdrop/request", BOTH, {"serviceId": S})
check("V0 and as a passenger", st == 200, (st, r))

st, r = call("GET", "/pickdrop/requests?type=driver&page=1", OWNER)
drv_req = {x["driverId"]: x["requestId"] for x in (d(r, "requests") or [])}
st, r = call("GET", "/pickdrop/requests?type=passenger&page=1", OWNER)
psg_req = {x["passengerId"]: x["requestId"] for x in (d(r, "requests") or [])}
st, r = call("PATCH", "/pickdrop/requests", OWNER, {"decisions": [
    {"type": "driver", "requestId": drv_req.get(BOTH_ID), "action": "approve"},
    {"type": "passenger", "requestId": psg_req.get(BOTH_ID), "action": "approve"},
]})
check("V0 the owner approves both sides of them", st == 200, (st, r))

# shift one: they are the DRIVER, 07:00 to 08:00 every day
shift_one = {
    "driverId": BOTH_ID, "vehicleId": V1,
    "daysOfWeek": ALL_DAYS, "startDate": D1, "endDate": D_END,
    "locations": [at(BAHRIA, "07:00"), at(DHA, "07:25"), at(ROOTS, "08:00")],
    "passengers": [],
}
st, r = call("POST", "/shift", OWNER, shift_one)
check("V1 they are put behind the wheel of the 07:00 shift", st == 200, (st, r))

# shift two: the same person as a PASSENGER, overlapping exactly
shift_two = {
    "driverId": OWNER_ID, "vehicleId": V2,
    "daysOfWeek": ALL_DAYS, "startDate": D1, "endDate": D_END,
    "locations": [at(BAHRIA, "07:00"), at(DHA, "07:30"), at(ROOTS, "08:00")],
    "passengers": [{"passengerId": BOTH_ID, "locationSequence": 1}],
}
st, r = call("POST", "/shift", OWNER, shift_two)
check("V2 they cannot ALSO be a passenger on an overlapping shift", st == 400,
      f"got {st}: {r}")
if st == 400:
    check("V2 and the refusal names the clash",
          "already" in str(r.get("message", "")).lower(), r)

print("\n" + "=" * 78)
print("W · a person cannot ride a shift while driving a ride at the same time")
print("=" * 78)

# put them on a shift as a passenger only
other_m = M(3)
OTHER, OTHER_ID = onboard(other_m, "driver", "Other Driver")
call("POST", f"/user/register/passenger", OPEN_TOKEN,
     {"deviceId": "qa", "mobile": other_m, "name": "Other Driver", "gender": "male", "password": PW})
st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": other_m, "password": PW})
OTHER = d(r, "sessionId")
call("POST", "/driver/pin", OTHER, {"pin": "252525"})
st, r = call("POST", "/vehicle/register", OTHER,
             {"vehicleNumber": f"CL-{SUF}-C", "vehicleInfo": "Own car", "numberOfSeats": 4,
              "hasAC": True, "hasHeating": False, "pin": "252525"})
OV = d(r, "vehicleId")
st, r = call("POST", "/passenger/pickdrop/request", OTHER, {"serviceId": S})
st, r = call("GET", "/pickdrop/requests?type=passenger&page=1", OWNER)
psg_req2 = {x["passengerId"]: x["requestId"] for x in (d(r, "requests") or [])}
st, r = call("PATCH", "/pickdrop/requests", OWNER, {"decisions": [
    {"type": "passenger", "requestId": psg_req2.get(OTHER_ID), "action": "approve"}]})
check("W0 they are an approved passenger of the service", st == 200, (st, r))

shift_three = {
    "driverId": OWNER_ID, "vehicleId": V2,
    "daysOfWeek": ALL_DAYS, "startDate": D1, "endDate": D_END,
    "locations": [at(BAHRIA, "09:00"), at(ROOTS, "10:00")],
    "passengers": [{"passengerId": OTHER_ID, "locationSequence": 1}],
}
st, r = call("POST", "/shift", OWNER, shift_three)
check("W1 they are seated on the 09:00 shift", st == 200, (st, r))

# now they try to drive their own carpool ride straight through that hour
st, r = call("POST", "/ride/create", OTHER, {
    "vehicleId": OV,
    "startDatetime": f"{D1} 09:15:00",
    "estimatedEndDatetime": f"{D1} 09:45:00",
    "numberOfSeats": 3,
    "startLocation": "Bahria Town Phase 4",
    "endLocation": "Roots School F-8",
    "routePoints": ["DHA Phase 2"],
    "routeDetails": "Bahria to Roots direct",
    "fare": 500,
    "makeTemplate": False,
    "isRecurring": False,
    "frequency": 1,
    "period": 1,
    "daysOfWeek": [1],
})
check("W2 they cannot drive a ride while seated on that shift", st == 400,
      f"got {st}: {r}")
print("      W2 said: " + str(r.get("message")))

print("\n" + "=" * 78)
print("X · a person cannot drive a shift and ride that same shift")
print("=" * 78)

# the owner of the service joins it as a passenger as well, then tries to sit in a
# seat on the shift they are driving
st, r = call("POST", "/user/register/passenger", OPEN_TOKEN,
             {"deviceId": "qa", "mobile": own_m, "name": "Clash Owner", "gender": "male", "password": PW})
st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": own_m, "password": PW})
OWNER = d(r, "sessionId")
st, r = call("POST", "/passenger/pickdrop/request", OWNER, {"serviceId": S})
st, r = call("GET", "/pickdrop/requests?type=passenger&page=1", OWNER)
own_req = {x["passengerId"]: x["requestId"] for x in (d(r, "requests") or [])}
if own_req.get(OWNER_ID):
    call("PATCH", "/pickdrop/requests", OWNER,
         {"decisions": [{"type": "passenger", "requestId": own_req[OWNER_ID], "action": "approve"}]})

st, r = call("POST", "/shift", OWNER, {
    "driverId": OWNER_ID, "vehicleId": V1,
    "daysOfWeek": ALL_DAYS, "startDate": D1, "endDate": D_END,
    "locations": [at(BAHRIA, "14:00"), at(ROOTS, "15:00")],
    "passengers": [{"passengerId": OWNER_ID, "locationSequence": 1}],
})
check("X1 driving a shift and riding it is refused", st == 400, f"got {st}: {r}")
check("X1 and says why", "driving this shift" in str(r.get("message", "")).lower(), r)

print("\n" + "=" * 78)
print(f"RESULT: {len(PASS)} passed, {len(FAIL)} failed")
if FAIL:
    print("\nFAILED:")
    for f in FAIL:
        print("  - " + f)
print("=" * 78)
sys.exit(1 if FAIL else 0)
