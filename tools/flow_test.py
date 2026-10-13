#!/usr/bin/env python3
"""Drives the whole product end to end against the running server and records the
real request/response of every call, so the Postman collection can carry genuine
examples instead of invented ones.

Every business rule of Pick & Drop and shifts is proved twice: once by the call that
is allowed, and once by the call that is refused."""
import json
import urllib.request
import urllib.error
import sys
import os
import time
from urllib.parse import quote
from datetime import datetime, timedelta, timezone

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WORK = os.path.join(ROOT, ".sath")
OPEN_TOKEN = open(os.path.join(WORK, "open_token.txt")).read().strip()
BASE = os.environ.get("SATH_BASE", "http://localhost:5000")
RESULTS = []                  # every call, for the collection
ENV = {}

FAILS = []
CHECKS = []


def call(label, method, path, token=None, body=None, expect=200, note="", headers=None):
    url = BASE + path
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, data=data, method=method)
    req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    for key, value in (headers or {}).items():
        req.add_header(key, value)
    try:
        with urllib.request.urlopen(req, timeout=25) as r:
            status, raw = r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        status, raw = e.code, e.read().decode()
    except Exception as e:
        status, raw = 0, json.dumps({"error": str(e)})

    try:
        parsed = json.loads(raw)
    except Exception:
        parsed = {"raw": raw[:400]}

    ok = (status == expect)
    RESULTS.append({
        "label": label, "method": method, "path": path,
        "request": body, "status": status, "response": parsed,
        "expected": expect, "ok": ok, "note": note, "headers": headers or {},
    })
    mark = "OK " if ok else "!! "
    print(f"{mark}{status:3} {method:6} {path[:58]:58} {label}")
    if not ok:
        FAILS.append((label, method, path, status, expect, json.dumps(parsed)[:300]))
        print(f"      expected {expect} — {json.dumps(parsed)[:260]}")
    return parsed


def check(label, condition, detail=""):
    """Asserts something about a response that the status code alone cannot prove."""
    CHECKS.append((label, bool(condition)))
    if condition:
        print(f"OK  ✓  {'check':6} {detail[:58]:58} {label}")
    else:
        FAILS.append((label, "CHECK", detail, "-", "-", ""))
        print(f"!!  ✗  {'check':6} {detail[:58]:58} {label}")


def data(r, *keys):
    d = (r or {}).get("data") or {}
    for k in keys:
        if isinstance(d, dict):
            d = d.get(k)
        else:
            return None
    return d


# the server keeps Pick & Drop time in PKT, so the test does too
def pkt_now():
    return datetime.now(timezone.utc) + timedelta(hours=5)


def wait_for_clock(clock):
    """Sleeps until the PKT wall clock reaches HH:MM, so a trip that was due has started."""
    if pkt_now().strftime("%H:%M") < clock:
        print(f"      waiting for {clock} PKT so today's trip has started")
    while pkt_now().strftime("%H:%M") < clock:
        time.sleep(5)


NOW = pkt_now()
TODAY = NOW.date()


def day(offset):
    return (TODAY + timedelta(days=offset)).strftime("%Y-%m-%d")


D0 = day(1)          # the day before the recurring shifts begin
D1 = day(2)          # the first day they run
D_END = day(16)
D_RIDE = day(10)     # a carpool day far enough out for the 2 hour guard
DOW_TODAY = TODAY.isoweekday()
DOW_RIDE = (TODAY + timedelta(days=10)).isoweekday()
ALL_DAYS = [1, 2, 3, 4, 5, 6, 7]
SUF = datetime.now().strftime("%H%M%S")

BAHRIA = ("Bahria Town Phase 4", 33.5121, 73.0951)
DHA = ("DHA Phase 2", 33.5350, 73.1350)
ROOTS = ("Roots School F-8", 33.7101, 73.0441)
MARKAZ = ("F-8 Markaz", 33.7090, 73.0400)
GULBERG = ("Gulberg Greens", 33.6180, 73.1560)
G11 = ("G-11 Markaz", 33.6680, 72.9980)
BLUE = ("Blue Area", 33.7100, 73.0600)


def at(place, time):
    return {"location": place[0], "lat": place[1], "lng": place[2], "time": time}


def section(title):
    print("=" * 100)
    print(title)
    print("=" * 100)


def ids_of(rows, key):
    return [row.get(key) for row in (rows or [])]


section("ADMIN")
# a scratch database carries its own admin (docs/create_test_admin.sql), named here
r = call("Admin login", "POST", "/api/v1/admin/login", OPEN_TOKEN,
         {"username": os.environ.get("SATH_ADMIN_USER", "twssawari"),
          "password": os.environ.get("SATH_ADMIN_PASSWORD", "vR7!xK2@pQ9#Lm4$Zw8^Ty1&Nc5*Hs3%Df6!Ba")})
ENV["admin"] = data(r, "sessionId")
adm = ENV.get("admin")
call("Admin overview", "GET", "/api/v1/admin/overview", adm)

section("ACCOUNTS")
OWNER_M = "+92340" + SUF + "1"
DRV2_M = "+92340" + SUF + "2"
PSG1_M = "+92340" + SUF + "3"
PSG2_M = "+92340" + SUF + "4"
PSG3_M = "+92340" + SUF + "5"

r = call("Register owner driver", "POST", "/api/v1/user/register/driver", OPEN_TOKEN,
         {"deviceId": "flow", "mobile": OWNER_M, "name": "Owner Driver",
          "password": "Golang@12122", "gender": "male"})
call("Verify driver otp", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": OWNER_M, "otp": data(r, "tempOTP"), "operation": "ACTIVATE_ROLE_DRIVER"})
r = call("Login owner driver", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "flow", "mobile": OWNER_M, "password": "Golang@12122"})
ENV["owner"] = data(r, "sessionId")
ENV["owner_id"] = data(r, "user", "id")
call("Driver profile", "GET", "/api/v1/driver/info", ENV["owner"])
call("Set pin", "POST", "/api/v1/driver/pin?pin=121212", ENV["owner"])

r = call("Register vehicle (7 seats)", "POST", "/api/v1/vehicle/register", ENV["owner"],
         {"vehicleNumber": f"PD-{SUF}A", "vehicleInfo": "Hiace van",
          "numberOfSeats": 7, "hasAC": True, "hasHeating": False, "pin": "121212"})
ENV["vehicle"] = data(r, "vehicleId")
r = call("Register small vehicle (1 seat)", "POST", "/api/v1/vehicle/register", ENV["owner"],
         {"vehicleNumber": f"PD-{SUF}C", "vehicleInfo": "Mehran",
          "numberOfSeats": 1, "hasAC": False, "hasHeating": False, "pin": "121212"})
ENV["vehicle3"] = data(r, "vehicleId")
call("Get vehicles", "GET", "/api/v1/vehicle/", ENV["owner"])
call("Register a plate that differs only in case and spacing (refused)", "POST", "/api/v1/vehicle/register", ENV["owner"],
     {"vehicleNumber": f" pd-{SUF}a ", "vehicleInfo": "Copy", "numberOfSeats": 4, "hasAC": True, "hasHeating": False,
      "pin": "121212"}, expect=400, note="plates are kept trimmed and upper case and compared that way")
call("Register the same plate without its hyphen (refused)", "POST", "/api/v1/vehicle/register", ENV["owner"],
     {"vehicleNumber": f"PD{SUF}A", "vehicleInfo": "Copy", "numberOfSeats": 4, "hasAC": True, "hasHeating": False,
      "pin": "121212"}, expect=400, note="plates are compared ignoring spaces, hyphens and other punctuation")

r = call("Register second driver", "POST", "/api/v1/user/register/driver", OPEN_TOKEN,
         {"deviceId": "flow2", "mobile": DRV2_M, "name": "Second Driver",
          "password": "Golang@12122", "gender": "male"})
call("Verify driver 2 otp", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": DRV2_M, "otp": data(r, "tempOTP"), "operation": "ACTIVATE_ROLE_DRIVER"})
r = call("Login second driver", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "flow2", "mobile": DRV2_M, "password": "Golang@12122"})
ENV["drv2"] = data(r, "sessionId")
ENV["drv2_id"] = data(r, "user", "id")
call("Second driver pin", "POST", "/api/v1/driver/pin?pin=131313", ENV["drv2"])
r = call("Register second vehicle", "POST", "/api/v1/vehicle/register", ENV["drv2"],
         {"vehicleNumber": f"PD-{SUF}B", "vehicleInfo": "Corolla",
          "numberOfSeats": 4, "hasAC": True, "hasHeating": True, "pin": "131313"})
ENV["vehicle2"] = data(r, "vehicleId")
r = call("Register fourth vehicle", "POST", "/api/v1/vehicle/register", ENV["drv2"],
         {"vehicleNumber": f"PD-{SUF}D", "vehicleInfo": "Cultus",
          "numberOfSeats": 4, "hasAC": True, "hasHeating": False, "pin": "131313"})
ENV["vehicle4"] = data(r, "vehicleId")

for key, mob, name, gender, dev in (("psg1", PSG1_M, "Ayesha", "female", "p1"),
                                    ("psg2", PSG2_M, "Bilal", "male", "p2"),
                                    ("psg3", PSG3_M, "Sana", "female", "p3")):
    r = call(f"Register passenger {name}", "POST", "/api/v1/user/register/passenger", OPEN_TOKEN,
             {"deviceId": dev, "mobile": mob, "name": name, "gender": gender, "password": "Golang@12122"})
    call(f"Verify passenger {name} otp", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
         {"mobile": mob, "otp": data(r, "tempOTP"), "operation": "ACTIVATE_ROLE_PASSENGER"})
    r = call(f"Login passenger {name}", "POST", "/api/v1/user/login", OPEN_TOKEN,
             {"deviceId": dev, "mobile": mob, "password": "Golang@12122"})
    ENV[key] = data(r, "sessionId")
    ENV[key + "_id"] = data(r, "user", "id")

call("Register with markup in the name (refused)", "POST", "/api/v1/user/register/passenger", OPEN_TOKEN,
     {"deviceId": "markup", "mobile": "+92340" + SUF + "0", "name": "<b>Ayesha</b>", "gender": "female", "password": "Golang@12122"},
     expect=400, note="names are shown to other people, < and > are refused")
r = call("Register a number from outside Pakistan (refused)", "POST", "/api/v1/user/register/passenger", OPEN_TOKEN,
         {"deviceId": "abroad", "mobile": "+14155550123", "name": "Abroad Person", "gender": "male", "password": "Golang@12122"},
         expect=400, note="codes go out through Pakistani SMS providers, only +92 numbers can open an account")
check("The refusal names +92", "+92" in str(r.get("message")), str(r.get("message")))
call("Register with a name made of spaces (refused)", "POST", "/api/v1/user/register/passenger", OPEN_TOKEN,
     {"deviceId": "blank", "mobile": "+92340" + SUF + "0", "name": "     ", "gender": "male", "password": "Golang@12122"},
     expect=400, note="names are trimmed and spaces collapsed before the length rule")
call("Passenger profile", "GET", "/api/v1/user/info", ENV["psg1"])

section("ONE ACCOUNT, TWO ROLES")
# the point of the whole design: a number that already drives does not become a
# second person when it starts riding too
call("Roles the owner holds", "GET", "/api/v1/user/roles", ENV["owner"])
call("Owner picks up the passenger role", "POST", "/api/v1/user/role", ENV["owner"],
     {"role": "passenger"},
     note="no second account and no second number, one more row in user_roles")
call("Picking up a role twice (refused)", "POST", "/api/v1/user/role", ENV["owner"],
     {"role": "passenger"}, expect=400)
call("Registering as an admin (refused)", "POST", "/api/v1/user/register/admin", OPEN_TOKEN,
     {"deviceId": "x", "mobile": "+923409999999", "name": "Nope", "gender": "male",
      "password": "Golang@12122"}, expect=400,
     note="admins are made by other admins, never by asking")
r = call("Owner logs in again and holds both roles", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "flow", "mobile": OWNER_M, "password": "Golang@12122"})
ENV["owner"] = data(r, "sessionId")
call("The one account reaches the passenger side", "GET", "/api/v1/passenger/availability", ENV["owner"])
call("The same account still reaches the driver side", "GET", "/api/v1/driver/info", ENV["owner"])
r = call("Login narrowed to the driver role", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "flow", "mobile": OWNER_M, "password": "Golang@12122", "role": "driver"},
         note="naming a role scopes the token to it, so a driver app's token cannot ride")
call("A driver scoped token on a passenger api (refused)", "GET", "/api/v1/passenger/availability",
     data(r, "sessionId"), expect=403)
r = call("Owner logs back in unscoped", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "flow", "mobile": OWNER_M, "password": "Golang@12122"})
ENV["owner"] = data(r, "sessionId")
call("Passenger forgot password", "GET", f"/api/v1/user/password/forgot?mobile_number={quote(PSG1_M)}", OPEN_TOKEN)

OWNER, DRV2, P1, P2, P3 = ENV["owner"], ENV["drv2"], ENV["psg1"], ENV["psg2"], ENV["psg3"]
OWNER_ID, DRV2_ID = ENV["owner_id"], ENV["drv2_id"]
P1_ID, P2_ID, P3_ID = ENV["psg1_id"], ENV["psg2_id"], ENV["psg3_id"]
V1, V2, V3, V4 = ENV["vehicle"], ENV["vehicle2"], ENV["vehicle3"], ENV["vehicle4"]

section("PICK & DROP SERVICE")
r = call("Enable Pick & Drop", "POST", "/api/v1/pickdrop", OWNER,
         {"name": f"Islamabad School Run {SUF}", "description": "Morning and afternoon school runs",
          "vehicleIds": [V1]})
ENV["service"] = data(r, "serviceId")
S = ENV["service"]
call("Enable a second service (refused)", "POST", "/api/v1/pickdrop", OWNER,
     {"name": "Another service", "description": "", "vehicleIds": []},
     expect=400, note="a driver owns at most one Pick & Drop service")
r = call("My service (owner)", "GET", "/api/v1/pickdrop", OWNER)
check("Advertisement limit is approved vehicles x 2", data(r, "counts", "advertisementLimit") == 2,
      f"limit {data(r, 'counts', 'advertisementLimit')}")
call("Search services (driver)", "GET", "/api/v1/pickdrop/search?page=1&search=School", DRV2)
call("Search services (passenger)", "GET", "/api/v1/passenger/pickdrop/search?page=1&search=School", P1)
call("Passenger token on a driver route (refused)", "GET", "/api/v1/pickdrop", P1,
     expect=403, note="the token is valid and says who they are, they simply do not hold the driver role")

section("ADVERTISEMENTS")
# run while the owner's one vehicle is the only approved one, so the limit is two
ad_body = {"title": "Bahria to F-8 school run", "description": "Morning pick up in an AC van", "fare": 6000,
           "daysOfWeek": [1, 2, 3, 4, 5], "startTime": "06:30", "endTime": "08:30",
           "locations": [at(BAHRIA, "06:45"), at(DHA, "07:10"), at(ROOTS, "08:00")]}
call("Advertisement with eleven places (refused)", "POST", "/api/v1/pickdrop/advertisement", OWNER,
     dict(ad_body, locations=[at(BAHRIA, f"06:{31 + i}") for i in range(11)]),
     expect=400, note="an advertisement carries up to ten places")
r = call("Create advertisement", "POST", "/api/v1/pickdrop/advertisement", OWNER, ad_body)
ENV["ad1"] = data(r, "advertisementId")
r = call("Create second advertisement", "POST", "/api/v1/pickdrop/advertisement", OWNER,
         dict(ad_body, title="DHA to F-8 school run", locations=[at(DHA, "07:00"), at(ROOTS, "08:00")]))
ENV["ad2"] = data(r, "advertisementId")
call("Advertisement over the limit (refused)", "POST", "/api/v1/pickdrop/advertisement", OWNER,
     dict(ad_body, title="One too many"), expect=400,
     note="one approved vehicle allows two advertisements")
call("My advertisements", "GET", "/api/v1/pickdrop/advertisements?page=1", OWNER)
r = call("Search advertisements (public)", "GET", "/api/v1/pickdrop/advertisements/search?page=1&search=Bahria", OPEN_TOKEN)
check("Public search finds the advertisement", ENV["ad1"] in ids_of(data(r, "advertisements"), "id"))
call("Delete advertisement", "DELETE", f"/api/v1/pickdrop/advertisement?advertisement_id={ENV['ad2']}", OWNER)
r = call("Register a vehicle with no seat count", "POST", "/api/v1/vehicle/register", OWNER,
         {"vehicleNumber": f"PD-{SUF}Z", "vehicleInfo": "Old app, seats unknown", "numberOfSeats": 0,
          "hasAC": False, "hasHeating": False, "pin": "121212"})
call("Add the seatless vehicle to the service", "POST", "/api/v1/pickdrop/vehicles", OWNER, {"vehicleIds": [data(r, "vehicleId")]})
r = call("My service with a seatless vehicle", "GET", "/api/v1/pickdrop", OWNER,
         note="a vehicle without its seats set cannot carry a shift, so it earns no advertisements")
check("A seatless vehicle does not raise the advertisement limit", data(r, "counts", "advertisementLimit") == 2,
      f"limit {data(r, 'counts', 'advertisementLimit')}")
call("Add another own vehicle", "POST", "/api/v1/pickdrop/vehicles", OWNER, {"vehicleIds": [V3]})
r = call("My service after adding a vehicle", "GET", "/api/v1/pickdrop", OWNER)
check("Advertisement limit follows the vehicles", data(r, "counts", "advertisementLimit") == 4,
      f"limit {data(r, 'counts', 'advertisementLimit')}")

section("JOIN REQUESTS")
r = call("Driver join request (with a vehicle)", "POST", "/api/v1/pickdrop/request", DRV2,
         {"serviceId": S, "vehicleIds": [V2]})
call("Duplicate join request (refused)", "POST", "/api/v1/pickdrop/request", DRV2,
     {"serviceId": S, "vehicleIds": []}, expect=400, note="a request is already waiting")
call("Enable a service while a request is open (refused)", "POST", "/api/v1/pickdrop", DRV2,
     {"name": "Second Driver Service", "description": "", "vehicleIds": []},
     expect=400, note="a driver belongs to one service, as owner or as member")
call("Owner asks to join a service (refused)", "POST", "/api/v1/pickdrop/request", OWNER,
     {"serviceId": S, "vehicleIds": []}, expect=400, note="an owner cannot also be a member")
call("Availability before approval (refused)", "PUT", "/api/v1/passenger/availability", P1,
     {"days": [{"dayOfWeek": 1, "isRequired": True, "locations": [at(BAHRIA, "07:00")]}]},
     expect=400, note="weekly availability opens once the owner approves the passenger")
for name, token in (("Ayesha", P1), ("Bilal", P2), ("Sana", P3)):
    call(f"Passenger {name} join request", "POST", "/api/v1/passenger/pickdrop/request", token, {"serviceId": S})
call("Passenger duplicate join request (refused)", "POST", "/api/v1/passenger/pickdrop/request", P1,
     {"serviceId": S}, expect=400, note="one open request per service, not one service overall — joining a different service at once is allowed, see PASSENGER · MULTIPLE SERVICES below")
call("Passenger membership (pending)", "GET", "/api/v1/passenger/pickdrop", P1)

r = call("Pending driver requests", "GET", "/api/v1/pickdrop/requests?type=driver&page=1", OWNER)
driver_reqs = {x["driverId"]: x["requestId"] for x in (data(r, "requests") or [])}
r = call("Pending vehicle requests", "GET", "/api/v1/pickdrop/requests?type=vehicle&page=1", OWNER)
vehicle_reqs = {x["vehicleId"]: x["requestId"] for x in (data(r, "requests") or [])}
r = call("Pending passenger requests", "GET", "/api/v1/pickdrop/requests?type=passenger&page=1", OWNER)
passenger_reqs = {x["passengerId"]: x["requestId"] for x in (data(r, "requests") or [])}
ENV["driver2_request"] = driver_reqs.get(DRV2_ID)
ENV["vehicle2_request"] = vehicle_reqs.get(V2)
call("Join request detail", "GET", f"/api/v1/pickdrop/request?type=driver&request_id={ENV['driver2_request']}", OWNER)

r = call("Approve a vehicle before its driver (skipped)", "PATCH", "/api/v1/pickdrop/requests", OWNER,
         {"decisions": [{"type": "vehicle", "requestId": ENV["vehicle2_request"], "action": "approve"}]},
         note="a vehicle is only approved once the driver who offered it is")
check("Vehicle before driver comes back skipped", len(data(r, "skipped") or []) == 1)

decisions = [
    {"type": "passenger", "requestId": passenger_reqs.get(P1_ID), "action": "approve"},
    {"type": "passenger", "requestId": passenger_reqs.get(P2_ID), "action": "approve"},
    {"type": "passenger", "requestId": passenger_reqs.get(P3_ID), "action": "reject"},
    {"type": "vehicle", "requestId": ENV["vehicle2_request"], "action": "approve"},
    {"type": "driver", "requestId": ENV["driver2_request"], "action": "approve"},
]
r = call("Decide requests in bulk", "PATCH", "/api/v1/pickdrop/requests", OWNER, {"decisions": decisions},
         note="drivers are settled first, then vehicles, then passengers, whatever order they are sent in")
check("Every bulk decision applied", len(data(r, "applied") or []) == 5, f"applied {len(data(r, 'applied') or [])}")
r = call("Remove a rejected passenger (skipped)", "PATCH", "/api/v1/pickdrop/requests", OWNER,
         {"decisions": [{"type": "passenger", "requestId": passenger_reqs.get(P3_ID), "action": "remove"}]},
         note="only an approved member can be removed")
check("Removing a rejected request is skipped", len(data(r, "skipped") or []) == 1)
r = call("Rejected passenger asks again straight away (refused)", "POST", "/api/v1/passenger/pickdrop/request", P3,
         {"serviceId": S}, expect=400, note="seven days after a rejection or removal before asking the same service again")
check("The refusal says when they can ask again", "you can ask again from" in str(r.get("message")), str(r.get("message")))
r = call("Rejected passenger's memberships", "GET", "/api/v1/passenger/pickdrop", P3,
         note="a turn down stays listed through the cooldown, with the date the service can be asked again")
row = next((m for m in (data(r, "memberships") or []) if m["service"]["id"] == S), {})
check("The rejection is listed with the date to ask again",
      row.get("membership", {}).get("status") == "rejected" and bool(row.get("membership", {}).get("canRequestAgainFrom")),
      json.dumps(data(r, "memberships"))[:200])
r = call("Re-decide the same requests (all skipped)", "PATCH", "/api/v1/pickdrop/requests", OWNER,
         {"decisions": decisions}, note="already decided, every line comes back skipped with the reason")
check("Re-deciding skips every line", len(data(r, "skipped") or []) == 5)

call("My service (member driver)", "GET", "/api/v1/pickdrop", DRV2)
call("Passenger membership (approved)", "GET", "/api/v1/passenger/pickdrop", P1)
call("Offer another vehicle", "POST", "/api/v1/pickdrop/vehicles/offer", DRV2, {"vehicleIds": [V4]})
call("Withdraw the offered vehicle", "DELETE", f"/api/v1/pickdrop/vehicle/offer?vehicle_id={V4}", DRV2)
call("Withdraw a vehicle that is not offered (refused)", "DELETE", f"/api/v1/pickdrop/vehicle/offer?vehicle_id={V4}", DRV2,
     expect=400, note="nothing open for that vehicle any more")
call("Member driver adds vehicles as owner (refused)", "POST", "/api/v1/pickdrop/vehicles", DRV2,
     {"vehicleIds": [V4]}, expect=400, note="only the owner adds vehicles straight into the service")

section("PASSENGER AVAILABILITY")
call("Set weekly availability", "PUT", "/api/v1/passenger/availability", P1, {"days": [
    {"dayOfWeek": 1, "isRequired": True, "locations": [at(BAHRIA, "06:55"), at(ROOTS, "13:30")]},
    {"dayOfWeek": 2, "isRequired": True, "locations": [at(BAHRIA, "06:55")]},
    {"dayOfWeek": 3, "isRequired": False, "locations": []},
]}, note="Wednesday is not needed, the other days not sent stay as they were")
call("Get weekly availability", "GET", "/api/v1/passenger/availability", P1)
call("Passenger 2 weekly availability", "PUT", "/api/v1/passenger/availability", P2, {"days": [
    {"dayOfWeek": d, "isRequired": True, "locations": [at(DHA, "07:20")]} for d in (1, 2, 3, 4, 5)
]})
call("Seven places in a day (refused)", "PUT", "/api/v1/passenger/availability", P1, {"days": [
    {"dayOfWeek": 4, "isRequired": True,
     "locations": [at(BAHRIA, f"06:0{i}") for i in range(7)]},
]}, expect=400, note="a day holds up to six places")
call("Places on a day that is not required (refused)", "PUT", "/api/v1/passenger/availability", P1, {"days": [
    {"dayOfWeek": 5, "isRequired": False, "locations": [at(BAHRIA, "07:00")]},
]}, expect=400, note="a day off carries no places")

call("Available drivers", "GET", "/api/v1/pickdrop/drivers/available?page=1", OWNER)
call("Available drivers for a schedule", "GET",
     f"/api/v1/pickdrop/drivers/available?page=1&days_of_week=1,2,3,4,5,6,7&start_date={D1}&start_time=07:00&end_time=08:00",
     OWNER, note="with a schedule each driver says whether they are free for it")
call("Available vehicles", "GET", "/api/v1/pickdrop/vehicles/available?page=1", OWNER)
r = call("Available passengers with weekly demand", "GET", "/api/v1/pickdrop/passengers/available?page=1", OWNER)
demand = {x["passengerId"]: x.get("weeklyDemand") for x in (data(r, "passengers") or [])}
check("Owner sees the passenger's weekly demand", bool(demand.get(P1_ID)))

section("SHIFTS")
shift_a = {
    "driverId": OWNER_ID, "vehicleId": V1,
    "daysOfWeek": ALL_DAYS, "startDate": D1, "endDate": D_END,
    "locations": [at(BAHRIA, "07:00"), at(DHA, "07:25"), at(ROOTS, "08:00")],
    "passengers": [{"passengerId": P1_ID, "locationSequence": 1},
                   {"passengerId": P2_ID, "locationSequence": 2}],
}
r = call("Create shift", "POST", "/api/v1/shift", OWNER, shift_a)
ENV["shift"] = data(r, "shiftId")
A = ENV["shift"]
check("Seats are counted on the shift", data(r, "seats") == {"totalSeats": 7, "occupiedSeats": 2, "remainingSeats": 5},
      json.dumps(data(r, "seats")))


def variant(**changes):
    body = json.loads(json.dumps(shift_a))
    body.update(changes)
    return body


call("Shift in the past (refused)", "POST", "/api/v1/shift", OWNER,
     variant(startDate="2020-01-01", endDate=""), expect=400, note="a shift cannot start before today")
r = call("Shift starting more than 90 days out (refused)", "POST", "/api/v1/shift", OWNER,
         variant(startDate=day(91), endDate=""), expect=400, note="a shift is set up at most 90 days before its first day")
check("The refusal names the 90 days", "90 days" in str(r.get("message")), str(r.get("message")))
call("Driver on an overlapping shift (refused)", "POST", "/api/v1/shift", OWNER,
     variant(vehicleId=V3, locations=[at(DHA, "07:30"), at(ROOTS, "08:30")], passengers=[]),
     expect=400, note="the same driver, another vehicle, but the trips overlap on the same days")
call("Vehicle on an overlapping shift (refused)", "POST", "/api/v1/shift", OWNER,
     variant(driverId=DRV2_ID, locations=[at(DHA, "07:30"), at(ROOTS, "08:30")], passengers=[]),
     expect=400, note="one vehicle cannot be on two overlapping trips")
call("Passenger on an overlapping shift (refused)", "POST", "/api/v1/shift", OWNER,
     variant(driverId=DRV2_ID, vehicleId=V2, locations=[at(DHA, "07:30"), at(ROOTS, "08:30")],
             passengers=[{"passengerId": P1_ID, "locationSequence": 1}]),
     expect=400, note="another driver and vehicle, but the passenger cannot be on two trips at once")
call("More passengers than seats (refused)", "POST", "/api/v1/shift", OWNER,
     variant(vehicleId=V3, locations=[at(BAHRIA, "10:00"), at(ROOTS, "10:30")]),
     expect=400, note="a one seat vehicle takes one passenger")
call("Passenger outside the service (refused)", "POST", "/api/v1/shift", OWNER,
     variant(vehicleId=V3, locations=[at(BAHRIA, "10:00"), at(ROOTS, "10:30")],
             passengers=[{"passengerId": P3_ID, "locationSequence": 1}]),
     expect=400, note="only approved passengers of the service can be put on its shifts")
_mon = next(day(i) for i in range(1, 8) if (TODAY + timedelta(days=i)).isoweekday() == 1)
_tue = (datetime.strptime(_mon, "%Y-%m-%d") + timedelta(days=1)).strftime("%Y-%m-%d")
r = call("Shift that never runs (refused)", "POST", "/api/v1/shift", OWNER,
         variant(vehicleId=V3, daysOfWeek=[6], startDate=_mon, endDate=_tue,
                 locations=[at(BAHRIA, "10:00"), at(ROOTS, "10:30")], passengers=[]),
         expect=400, note="Saturdays only, from a Monday to the Tuesday after: no day ever falls in range")
check("The refusal says it would never run", "never run" in str(r.get("message")), str(r.get("message")))
call("Shift from a place straight to the same place (refused)", "POST", "/api/v1/shift", OWNER,
     variant(vehicleId=V3, locations=[at(BAHRIA, "10:00"), at(BAHRIA, "10:30")], passengers=[]),
     expect=400, note="two stops in a row at one place is not a route, a loop back through other stops is")
call("Member driver builds a shift (refused)", "POST", "/api/v1/shift", DRV2,
     variant(driverId=DRV2_ID, vehicleId=V2, locations=[at(BAHRIA, "10:00"), at(ROOTS, "10:30")],
             passengers=[]),
     expect=400, note="only the owner creates shifts")

r = call("Create touching shift (member driver)", "POST", "/api/v1/shift", OWNER,
         variant(driverId=DRV2_ID, vehicleId=V2,
                 locations=[at(ROOTS, "08:00"), at(MARKAZ, "08:30")],
                 passengers=[{"passengerId": P1_ID, "locationSequence": 1}]),
         note="it starts the minute the morning run ends, touching trips do not overlap")
ENV["shift_c"] = data(r, "shiftId")
C = ENV["shift_c"]
# a trip is never invented from before its shift existed, so today's trip is set a
# couple of minutes ahead and the travel history waits for it to start
T_START_AT = pkt_now() + timedelta(minutes=2)
T_START = T_START_AT.strftime("%H:%M")
T_END = (T_START_AT + timedelta(minutes=1)).strftime("%H:%M")
if T_START_AT.date() != TODAY or T_END <= T_START:
    print("!! too close to midnight PKT for today's trip, rerun after 00:00")
r = call("Create today's shift", "POST", "/api/v1/shift", OWNER,
         variant(driverId=DRV2_ID, vehicleId=V2, daysOfWeek=[DOW_TODAY],
                 startDate=day(0), endDate=day(0),
                 locations=[at(GULBERG, T_START), at(ROOTS, T_END)],
                 passengers=[{"passengerId": P1_ID, "locationSequence": 1}]),
         note="runs once, today, so the driver update and travel history have a trip to work on")
ENV["shift_today"] = data(r, "shiftId")
T = ENV["shift_today"]

r = call("Shift detail (owner)", "GET", f"/api/v1/shift/detail?shift_id={A}", OWNER)
check("A shift is named after its vehicle number", data(r, "shift", "name") == f"PD-{SUF}A", str(data(r, "shift", "name")))
call("Service shifts", "GET", "/api/v1/shift?page=1", OWNER)
r = call("Service shifts for a day", "GET", "/api/v1/shift?page=1&day_of_week=1&search=Bahria", OWNER,
         note="search matches the vehicle number or any place on the route")
check("Searching a place finds the shifts passing it", A in ids_of(data(r, "shifts"), "id"))
r = call("Service shifts in a time window", "GET", "/api/v1/shift?page=1&start_time=06:30&end_time=08:05", OWNER,
         note="like the ride search: trips starting at or after start_time and over by end_time")
found = ids_of(data(r, "shifts"), "id")
check("The time window keeps the morning run and leaves out the later trip", A in found and C not in found)
r = call("Service shifts by vehicle number", "GET", f"/api/v1/shift?page=1&search=PD-{SUF}A", OWNER)
found = ids_of(data(r, "shifts"), "id")
check("Searching a vehicle number finds its shifts only", A in found and C not in found)
r = call("Search with a bare % (matches nothing)", "GET", "/api/v1/shift?page=1&search=%25", OWNER,
         note="%, _ and \\ in a search are matched literally, never as wildcards")
check("A % in the search is not a match-all", not data(r, "shifts"), json.dumps(data(r))[:120])
call("My shifts (owner driving)", "GET", "/api/v1/shift/mine?page=1", OWNER)
call("My shifts (member driver)", "GET", "/api/v1/shift/mine?page=1", DRV2)
call("Driver reads the shift they drive", "GET", f"/api/v1/shift/detail?shift_id={C}", DRV2)
call("Driver reads a shift they do not drive (refused)", "GET", f"/api/v1/shift/detail?shift_id={A}", DRV2,
     expect=400, note="a member driver sees only their own shifts")
call("My shifts (passenger)", "GET", "/api/v1/passenger/shifts?page=1", P1)
r = call("Passenger reads shift detail", "GET", f"/api/v1/passenger/shift/detail?shift_id={A}", P1)
check("Passenger sees their stop and no mobile numbers",
      data(r, "myStop") is not None and all(not p.get("passengerMobile") for p in (data(r, "passengers") or [])))
call("Passenger reads a shift they are not on (refused)", "GET", f"/api/v1/passenger/shift/detail?shift_id={A}", P3,
     expect=400, note="only the passengers of a shift can read it")

section("PASSENGER · MULTIPLE SERVICES")
# a passenger may now belong to several Pick & Drop services at once. P1 is already
# an approved passenger of S, riding shift A every day from 07:00 to 08:00. A second,
# unrelated service is enabled to prove joining it too is allowed, and that the one
# thing still refused is being put on a shift that clashes with a shift they already
# ride, in any service.
OWNER2_M = "+92341" + SUF + "1"
r = call("Register a second owner driver", "POST", "/api/v1/user/register/driver", OPEN_TOKEN,
         {"deviceId": "flow4", "mobile": OWNER2_M, "name": "Second Owner",
          "password": "Golang@12122", "gender": "male"})
call("Verify second owner otp", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": OWNER2_M, "otp": data(r, "tempOTP"), "operation": "ACTIVATE_ROLE_DRIVER"})
r = call("Login second owner", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "flow4", "mobile": OWNER2_M, "password": "Golang@12122"})
OWNER2, OWNER2_ID = data(r, "sessionId"), data(r, "user", "id")
call("Second owner pin", "POST", "/api/v1/driver/pin?pin=151515", OWNER2)
r = call("Register second service's vehicle", "POST", "/api/v1/vehicle/register", OWNER2,
         {"vehicleNumber": f"PD2-{SUF}A", "vehicleInfo": "Civic", "numberOfSeats": 4,
          "hasAC": True, "hasHeating": False, "pin": "151515"})
V_S2 = data(r, "vehicleId")
call("Enable a service with another live service's name (refused)", "POST", "/api/v1/pickdrop", OWNER2,
     {"name": f"  islamabad   SCHOOL run {SUF} ", "description": "", "vehicleIds": [V_S2]},
     expect=400, note="names are compared ignoring case and spacing, passengers choose a service by its name")
r = call("Enable a second, unrelated Pick & Drop service", "POST", "/api/v1/pickdrop", OWNER2,
         {"name": f"Bahria Evening Run {SUF}", "description": "", "vehicleIds": [V_S2]})
S2 = data(r, "serviceId")

r = call("Passenger already in S joins S2 too", "POST", "/api/v1/passenger/pickdrop/request", P1, {"serviceId": S2},
         note="the one service per passenger rule is gone, only one open request per service remains")
call("Passenger joins the same service twice (refused)", "POST", "/api/v1/passenger/pickdrop/request", P1,
     {"serviceId": S2}, expect=400, note="a request is already waiting for this exact service")
r = call("Passenger membership now lists both services", "GET", "/api/v1/passenger/pickdrop", P1)
check("Two memberships come back, not one", len(data(r, "memberships") or []) == 2,
      json.dumps(data(r, "memberships")))

r = call("Second owner's pending passenger requests", "GET", "/api/v1/pickdrop/requests?type=passenger&page=1", OWNER2)
s2_passenger_request = {x["passengerId"]: x["requestId"] for x in (data(r, "requests") or [])}.get(P1_ID)
call("Second owner approves the passenger", "PATCH", "/api/v1/pickdrop/requests", OWNER2,
     {"decisions": [{"type": "passenger", "requestId": s2_passenger_request, "action": "approve"}]})

r = call("Shift on S2 clashing with the passenger's shift on S (refused)", "POST", "/api/v1/shift", OWNER2,
         {"driverId": OWNER2_ID, "vehicleId": V_S2, "daysOfWeek": ALL_DAYS, "startDate": D1, "endDate": D_END,
          "locations": [at(BAHRIA, "07:30"), at(DHA, "08:15")],
          "passengers": [{"passengerId": P1_ID, "locationSequence": 1}]},
         expect=400, note="the passenger already rides shift A of S at an overlapping time")
check("The refusal names the shift and tells the owner to ask the passenger to clear their schedule",
      "already on the shift" in str(r.get("message")) and "clear their schedule" in str(r.get("message")),
      str(r.get("message")))

r = call("Shift on S2 outside the passenger's other schedule", "POST", "/api/v1/shift", OWNER2,
         {"driverId": OWNER2_ID, "vehicleId": V_S2, "daysOfWeek": ALL_DAYS, "startDate": D1, "endDate": D_END,
          "locations": [at(BAHRIA, "17:00"), at(DHA, "17:30")],
          "passengers": [{"passengerId": P1_ID, "locationSequence": 1}]},
         note="an evening trip does not overlap the morning one, the same passenger can ride both services")
S2_SHIFT = data(r, "shiftId")

section("RENAMING A SERVICE")
call("Rename with an empty name (refused)", "PATCH", "/api/v1/pickdrop", OWNER2, {"name": "  "},
     expect=400, note="the same length rule as enabling the service")
call("Rename with markup (refused)", "PATCH", "/api/v1/pickdrop", OWNER2, {"name": "Evening <i>Run</i>"},
     expect=400, note="names, titles, notes and places never carry < or >")
call("A member, not the owner, renames (refused)", "PATCH", "/api/v1/pickdrop", DRV2, {"name": "Hijacked"},
     expect=400, note="only the owner of a service can rename it")
call("Second owner renames their service", "PATCH", "/api/v1/pickdrop", OWNER2, {"name": f"Bahria Evening Run {SUF} v2"})
r = call("Renamed service shows the new name", "GET", "/api/v1/pickdrop", OWNER2)
check("The name took", data(r, "service", "name") == f"Bahria Evening Run {SUF} v2", str(data(r, "service", "name")))

call("Delete the second service's shift", "DELETE", f"/api/v1/shift?shift_id={S2_SHIFT}", OWNER2)
call("Passenger leaves S2 only, named by service_id", "DELETE", f"/api/v1/passenger/pickdrop/leave?service_id={S2}", P1,
     note="a passenger who belongs to several services leaves one at a time")
r = call("Passenger membership is back to just S", "GET", "/api/v1/passenger/pickdrop", P1)
check("One membership left, and it is S", [m["service"]["id"] for m in (data(r, "memberships") or [])] == [S],
      json.dumps(data(r, "memberships")))
call("Disable the now empty second service", "DELETE", "/api/v1/pickdrop", OWNER2)

section("PARENT ACCOUNT AND SUB ACCOUNTS")
# A parent is a passenger who can make managed sub accounts for the people they travel
# for. A sub account has no number or password and is never signed into: the parent
# names it in the X-Sub-Account header and the request is carried out as that sub
# account, so each one joins Pick & Drop services and shifts like a passenger of its own.
SUB = "X-Sub-Account"


def register_passenger(name, mobile, device):
    r = call(f"Register passenger {name}", "POST", "/api/v1/user/register/passenger", OPEN_TOKEN,
             {"deviceId": device, "mobile": mobile, "name": name, "gender": "female", "password": "Golang@12122"})
    call(f"Verify passenger {name} otp", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
         {"mobile": mobile, "otp": data(r, "tempOTP"), "operation": "ACTIVATE_ROLE_PASSENGER"})
    r = call(f"Login passenger {name}", "POST", "/api/v1/user/login", OPEN_TOKEN,
             {"deviceId": device, "mobile": mobile, "password": "Golang@12122"})
    return data(r, "sessionId"), data(r, "user", "id")


PARENT_M = "+92342" + SUF + "1"
PARENT2_M = "+92342" + SUF + "2"
PARENT, PARENT_ID = register_passenger("Pari Parent", PARENT_M, "flow-parent")
PARENT2, PARENT2_ID = register_passenger("Qadir Parent", PARENT2_M, "flow-parent2")

call("Make a sub account on a standard account (refused)", "POST", "/api/v1/passenger/sub-account", PARENT,
     {"name": "Waqar", "gender": "male"}, expect=400, note="turn the parent account type on first")
call("Unknown account type (refused)", "PUT", "/api/v1/passenger/account-type", PARENT,
     {"accountType": "guardian"}, expect=400, note="parent is the only type that can have sub accounts for now")
call("A sub account type cannot be chosen (refused)", "PUT", "/api/v1/passenger/account-type", PARENT,
     {"accountType": "child"}, expect=400, note="sub accounts are given their type, never chosen")
r = call("Sub accounts of a standard account", "GET", "/api/v1/passenger/sub-accounts", PARENT)
check("A standard account has no sub accounts and a limit of zero",
      data(r, "accountType") == "standard" and data(r, "maxSubAccounts") == 0 and data(r, "count") == 0, json.dumps(data(r)))
r = call("Turn the parent account type on", "PUT", "/api/v1/passenger/account-type", PARENT, {"accountType": "parent"})
check("Parent allows ten sub accounts", data(r, "accountType") == "parent" and data(r, "maxSubAccounts") == 10, json.dumps(data(r)))
call("Turn the parent account type on for the second parent", "PUT", "/api/v1/passenger/account-type", PARENT2,
     {"accountType": "parent"})
r = call("Profile shows the account type", "GET", "/api/v1/user/info", PARENT)
check("The profile says parent", data(r, "user", "accountType") == "parent", str(data(r, "user", "accountType")))

r = call("Create sub account Waqar", "POST", "/api/v1/passenger/sub-account", PARENT, {"name": "Waqar", "gender": "male"})
WAQAR = data(r, "id")
check("A sub account is a child with its own id", data(r, "accountType") == "child" and WAQAR not in (None, PARENT_ID),
      json.dumps(data(r)))
r = call("Create sub account Zainab", "POST", "/api/v1/passenger/sub-account", PARENT, {"name": "Zainab", "gender": "female"})
ZAINAB = data(r, "id")
call("Same name again (refused)", "POST", "/api/v1/passenger/sub-account", PARENT,
     {"name": "  waqar ", "gender": "male"}, expect=400, note="names are compared ignoring case and extra spaces")
call("Invalid gender (refused)", "POST", "/api/v1/passenger/sub-account", PARENT,
     {"name": "Hamza", "gender": "other"}, expect=400)
call("Name too short (refused)", "POST", "/api/v1/passenger/sub-account", PARENT,
     {"name": "Al", "gender": "male"}, expect=400)
r = call("Rename a sub account", "PATCH", "/api/v1/passenger/sub-account", PARENT,
         {"subAccountId": WAQAR, "name": "Waqar Ahmed", "gender": "male"})
check("The new name took", data(r, "name") == "Waqar Ahmed", str(data(r, "name")))
call("Rename to a sibling's name (refused)", "PATCH", "/api/v1/passenger/sub-account", PARENT,
     {"subAccountId": WAQAR, "name": "zainab", "gender": "male"}, expect=400)
r = call("Another parent's sub account is not found", "PATCH", "/api/v1/passenger/sub-account", PARENT2,
         {"subAccountId": WAQAR, "name": "Stolen Child", "gender": "male"}, expect=400,
         note="a parent only ever sees their own sub accounts")
r = call("List the sub accounts", "GET", "/api/v1/passenger/sub-accounts", PARENT)
check("Two sub accounts, oldest first", [x["name"] for x in (data(r, "subAccounts") or [])] == ["Waqar Ahmed", "Zainab"],
      json.dumps(data(r, "subAccounts")))
r = call("The second parent has none of them", "GET", "/api/v1/passenger/sub-accounts", PARENT2)
check("Sub accounts are private to their parent", data(r, "count") == 0)

r = call("Second parent makes a sub account", "POST", "/api/v1/passenger/sub-account", PARENT2,
         {"name": "Imran", "gender": "male"})
IMRAN = data(r, "id")

# joining a service as each one, and as the parent herself
call("Sub account Waqar asks to join the service", "POST", "/api/v1/passenger/pickdrop/request", PARENT,
     {"serviceId": S}, headers={SUB: WAQAR}, note="the same request a passenger sends, made as the sub account")
call("Sub account Zainab asks to join the same service", "POST", "/api/v1/passenger/pickdrop/request", PARENT,
     {"serviceId": S}, headers={SUB: ZAINAB}, note="one parent, several people in the same service")
call("The parent asks to join as herself", "POST", "/api/v1/passenger/pickdrop/request", PARENT, {"serviceId": S})
call("Waqar asks again (refused)", "POST", "/api/v1/passenger/pickdrop/request", PARENT,
     {"serviceId": S}, headers={SUB: WAQAR}, expect=400, note="a request is already waiting for that sub account")
call("Naming somebody else's sub account (refused)", "POST", "/api/v1/passenger/pickdrop/request", PARENT,
     {"serviceId": S}, headers={SUB: IMRAN}, expect=403, note="Imran belongs to the other parent")
call("Naming an id that does not exist (refused)", "POST", "/api/v1/passenger/pickdrop/request", PARENT,
     {"serviceId": S}, headers={SUB: "00000000-0000-0000-0000-000000000000"}, expect=403)
call("A standard passenger names a sub account (refused)", "POST", "/api/v1/passenger/pickdrop/request", P3,
     {"serviceId": S}, headers={SUB: WAQAR}, expect=403, note="only a parent account can act as sub accounts")

r = call("The owner sees each of them as a passenger of their own", "GET",
         "/api/v1/pickdrop/requests?type=passenger&page=1", OWNER)
rows = {x["passengerName"]: x for x in (data(r, "requests") or [])}
check("The owner sees all three requests, by their own names",
      {"Pari Parent", "Waqar Ahmed", "Zainab"} <= set(rows), json.dumps(sorted(rows)))
check("A sub account is reachable on its parent's number",
      rows.get("Waqar Ahmed", {}).get("passengerMobile") == PARENT_M, str(rows.get("Waqar Ahmed", {}).get("passengerMobile")))
decisions = [{"type": "passenger", "requestId": rows[n]["requestId"], "action": "approve"}
             for n in ("Pari Parent", "Waqar Ahmed", "Zainab") if n in rows]
call("The owner approves all three", "PATCH", "/api/v1/pickdrop/requests", OWNER, {"decisions": decisions})

r = call("Waqar's memberships", "GET", "/api/v1/passenger/pickdrop", PARENT, headers={SUB: WAQAR})
check("Waqar belongs to the service", [m["service"]["id"] for m in (data(r, "memberships") or [])] == [S],
      json.dumps(data(r, "memberships")))
r = call("Waqar's notifications", "GET", "/api/v1/user/notifications?page=1", PARENT, headers={SUB: WAQAR},
         note="what is sent to a sub account is stored under it, the push goes to the parent's phone")
call("Naming somebody else's sub account on notifications (refused)", "GET", "/api/v1/user/notifications?page=1",
     PARENT, headers={SUB: IMRAN}, expect=403)
r = call("The parent's own memberships", "GET", "/api/v1/passenger/pickdrop", PARENT)
check("Without the header the parent sees only her own membership", len(data(r, "memberships") or []) == 1)

r = call("Put Zainab on a shift", "PUT", "/api/v1/shift/passengers", OWNER,
         {"shiftId": A, "add": [{"passengerId": ZAINAB, "locationSequence": 1}]})
check("A sub account takes a seat like any passenger", data(r, "seats", "occupiedSeats") == 3,
      json.dumps(data(r, "seats")))
r = call("Zainab's shifts", "GET", "/api/v1/passenger/shifts?page=1", PARENT, headers={SUB: ZAINAB})
check("Zainab sees the shift", A in json.dumps(data(r)), json.dumps(data(r))[:120])
r = call("The parent's own shifts", "GET", "/api/v1/passenger/shifts?page=1", PARENT)
check("The parent is not on it, Zainab is", A not in json.dumps(data(r)), json.dumps(data(r))[:120])
r = call("Zainab marks herself absent", "PATCH", "/api/v1/passenger/shift/attendance", PARENT,
         {"shiftId": A, "date": D1, "status": "absent"}, headers={SUB: ZAINAB},
         note="attendance belongs to the sub account, not to its parent")
check("Her absence is recorded", data(r, "changed") is True)
r = call("The parent has nothing to mark on that shift", "PATCH", "/api/v1/passenger/shift/attendance", PARENT,
         {"shiftId": A, "date": D1, "status": "absent"}, expect=400)
r = call("Admin sees the sub account and its parent", "GET", "/api/v1/admin/passengers?page=1&search=Zainab", adm)
zrow = next((x for x in (data(r, "passengers") or []) if x.get("id") == ZAINAB), {})
check("The console lists it as a child of the parent",
      zrow.get("accountType") == "child" and zrow.get("parentId") == PARENT_ID, json.dumps(zrow))

# the limit
made = 2
for i in range(8):
    r = call(f"Create sub account number {made + 1}", "POST", "/api/v1/passenger/sub-account", PARENT,
             {"name": f"Cousin {i + 1}", "gender": "male"})
    made += 1
r = call("An eleventh sub account (refused)", "POST", "/api/v1/passenger/sub-account", PARENT,
         {"name": "One too many", "gender": "male"}, expect=400, note="a parent account allows ten")
check("The refusal names the limit", "at most 10" in str(r.get("message")), str(r.get("message")))
call("Turn the parent type off with sub accounts (refused)", "PUT", "/api/v1/passenger/account-type", PARENT,
     {"accountType": "standard"}, expect=400, note="remove the sub accounts first")

r = call("Delete Zainab", "DELETE", f"/api/v1/passenger/sub-account?sub_account_id={ZAINAB}", PARENT)
r = call("Zainab's seat is given back", "GET", f"/api/v1/shift/detail?shift_id={A}", OWNER)
check("The shift is back to two passengers", data(r, "shift", "seats", "occupiedSeats") == 2, json.dumps(data(r, "shift", "seats")))
call("A deleted sub account can no longer be named", "GET", "/api/v1/passenger/pickdrop", PARENT,
     headers={SUB: ZAINAB}, expect=403)
call("Delete somebody else's sub account (refused)", "DELETE", f"/api/v1/passenger/sub-account?sub_account_id={IMRAN}",
     PARENT, expect=400)
r = call("Admin no longer finds the deleted sub account", "GET", "/api/v1/admin/passengers?page=1&search=Zainab", adm)
check("Zainab is gone from the console", not any(x.get("id") == ZAINAB for x in (data(r, "passengers") or [])))

# deleting the parent takes the rest of her sub accounts with her
call("The parent gives up riding", "DELETE", "/api/v1/passenger/delete", PARENT)
r = call("Admin finds none of her sub accounts", "GET", "/api/v1/admin/passengers?page=1&search=Cousin", adm)
check("Her sub accounts went with her", not any(x.get("parentId") == PARENT_ID for x in (data(r, "passengers") or [])),
      json.dumps(data(r, "passengers"))[:200])
r = call("Admin finds Waqar gone too", "GET", "/api/v1/admin/passengers?page=1&search=Waqar", adm)
check("Waqar is gone", not any(x.get("id") == WAQAR for x in (data(r, "passengers") or [])))

section("EDITING SHIFTS")
call("Edit the route", "PATCH", "/api/v1/shift", OWNER,
     {"shiftId": A,
      "locations": [at(BAHRIA, "06:55"), at(DHA, "07:20"), at(ROOTS, "07:55")]},
     note="every edit runs the clash checks again")
r = call("Drop the stop a passenger boards at (refused)", "PATCH", "/api/v1/shift", OWNER,
         {"shiftId": A, "locations": [at(BAHRIA, "06:55"), at(ROOTS, "07:55")]}, expect=400,
         note="passengers keep their place, not their stop number, so a route that no longer visits it is refused")
check("The refusal names the place", "DHA Phase 2" in str(r.get("message")), str(r.get("message")))
call("Add a stop before the others", "PATCH", "/api/v1/shift", OWNER,
     {"shiftId": A, "locations": [at(G11, "06:40"), at(BAHRIA, "06:55"), at(DHA, "07:20"), at(ROOTS, "07:55")]},
     note="every passenger follows their own place to its new stop number")
r = call("Passenger's stop after the route grew", "GET", f"/api/v1/passenger/shift/detail?shift_id={A}", P2)
check("Bilal still boards at DHA", "DHA Phase 2" in json.dumps(data(r, "myStop")), json.dumps(data(r, "myStop")))
call("Put the route back", "PATCH", "/api/v1/shift", OWNER,
     {"shiftId": A, "locations": [at(BAHRIA, "06:55"), at(DHA, "07:20"), at(ROOTS, "07:55")]})
call("Move a shift onto another (refused)", "PATCH", "/api/v1/shift", OWNER,
     {"shiftId": C, "locations": [at(ROOTS, "07:30"), at(MARKAZ, "08:30")]},
     expect=400, note="its passenger would be on the morning run at the same time")
call("Member driver edits a shift (refused)", "PATCH", "/api/v1/shift", DRV2,
     {"shiftId": A, "endDate": D_END}, expect=400, note="only the owner edits shifts")
r = call("Remove a passenger", "PUT", "/api/v1/shift/passengers", OWNER, {"shiftId": A, "remove": [P2_ID]})
check("Removing frees the seat", data(r, "seats", "occupiedSeats") == 1)
r = call("Add and move passengers", "PUT", "/api/v1/shift/passengers", OWNER,
         {"shiftId": A, "add": [{"passengerId": P2_ID, "locationSequence": 2}],
          "move": [{"passengerId": P1_ID, "locationSequence": 3}]})
check("Adding takes the seat again", data(r, "seats", "occupiedSeats") == 2)
call("Add a passenger already on the shift (refused)", "PUT", "/api/v1/shift/passengers", OWNER,
     {"shiftId": A, "add": [{"passengerId": P1_ID, "locationSequence": 1}]},
     expect=400, note="a passenger sits on a shift once")
call("Add a passenger outside the service (refused)", "PUT", "/api/v1/shift/passengers", OWNER,
     {"shiftId": A, "add": [{"passengerId": P3_ID, "locationSequence": 1}]},
     expect=400, note="only approved passengers of the service")
call("Shrink the vehicle under a seated shift (refused)", "PATCH", "/api/v1/vehicle/update", OWNER,
     {"vehicleId": V1, "numberOfSeats": 1, "hasAC": True, "hasHeating": False, "pin": "121212"},
     expect=400, note="two passengers already ride in it on an active shift")
call("Grow the vehicle", "PATCH", "/api/v1/vehicle/update", OWNER,
     {"vehicleId": V1, "numberOfSeats": 8, "hasAC": True, "hasHeating": False, "pin": "121212"})
r = call("Shift detail after the vehicle grew", "GET", f"/api/v1/shift/detail?shift_id={A}", OWNER)
check("Active shifts take the new seat count", data(r, "shift", "seats", "totalSeats") == 8,
      json.dumps(data(r, "shift", "seats")))
call("Rename the vehicle", "PATCH", "/api/v1/vehicle/update", OWNER,
     {"vehicleId": V1, "vehicleNumber": f"PD-{SUF}R", "numberOfSeats": 8, "pin": "121212"},
     note="its active shifts and their upcoming trips take the new number as their name")
r = call("Shift detail after the vehicle was renamed", "GET", f"/api/v1/shift/detail?shift_id={A}", OWNER)
check("The shift follows its vehicle's new number", data(r, "shift", "name") == f"PD-{SUF}R", str(data(r, "shift", "name")))

section("ATTENDANCE")
r = call("Mark absent", "PATCH", "/api/v1/passenger/shift/attendance", P1,
         {"shiftId": A, "date": D1, "status": "absent"},
         note="the driver and the owner are told, the other passengers can see it")
check("Absence is recorded", data(r, "changed") is True)
r = call("Mark absent again", "PATCH", "/api/v1/passenger/shift/attendance", P1,
         {"shiftId": A, "date": D1, "status": "absent"}, note="nothing changes and nobody is told twice")
check("Marking the same status again changes nothing", data(r, "changed") is False)
call("Mark absent on a day the shift does not run (refused)", "PATCH", "/api/v1/passenger/shift/attendance", P1,
     {"shiftId": A, "date": D0, "status": "absent"}, expect=400, note="the shift starts the day after")
call("Mark absent on a shift you are not on (refused)", "PATCH", "/api/v1/passenger/shift/attendance", P3,
     {"shiftId": A, "date": D1, "status": "absent"}, expect=400)
call("Make the morning run open-ended for the horizon rule", "PATCH", "/api/v1/shift", OWNER, {"shiftId": A, "endDate": ""})
r = call("Mark absent 120 days ahead (refused)", "PATCH", "/api/v1/passenger/shift/attendance", P1,
         {"shiftId": A, "date": day(120), "status": "absent"}, expect=400,
         note="attendance can be marked at most 90 days ahead, marking a date writes that trip")
check("The refusal names the horizon", "90 days" in str(r.get("message")), str(r.get("message")))
call("Give the run its end date back", "PATCH", "/api/v1/shift", OWNER, {"shiftId": A, "endDate": D_END})
r = call("Attendance of a trip (owner)", "GET", f"/api/v1/shift/attendance?shift_id={A}&date={D1}", OWNER)
marks = {x["passengerId"]: x["status"] for x in (data(r, "attendance") or [])}
check("Owner sees the absence", marks.get(P1_ID) == "absent" and marks.get(P2_ID) == "present", json.dumps(marks))
r = call("Attendance of a trip (other passenger)", "GET", f"/api/v1/passenger/shift/attendance?shift_id={A}&date={D1}", P2)
check("Other passengers see who is absent", any(x["passengerId"] == P1_ID and x["status"] == "absent"
                                                for x in (data(r, "attendance") or [])))
call("Attendance of a trip you do not run (refused)", "GET", f"/api/v1/shift/attendance?shift_id={A}&date={D1}", DRV2,
     expect=400, note="only the owner and the driver of the shift")
r = call("Trips of a shift", "GET", f"/api/v1/shift/occurrences?shift_id={A}&page=1", OWNER)
check("The trip counts the absence", any(x["date"] == D1 and x["absentCount"] == 1 for x in (data(r, "occurrences") or [])))

section("VEHICLES ONLY MEMBERS")
DRV3_M = "+92340" + SUF + "6"
r = call("Register vehicle owner", "POST", "/api/v1/user/register/driver", OPEN_TOKEN,
         {"deviceId": "flow3", "mobile": DRV3_M, "name": "Vehicle Owner", "password": "Golang@12122", "gender": "male"})
call("Verify vehicle owner otp", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": DRV3_M, "otp": data(r, "tempOTP"), "operation": "ACTIVATE_ROLE_DRIVER"})
r = call("Login vehicle owner", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "flow3", "mobile": DRV3_M, "password": "Golang@12122"})
ENV["drv3"] = data(r, "sessionId")
ENV["drv3_id"] = data(r, "user", "id")
DRV3, DRV3_ID = ENV["drv3"], ENV["drv3_id"]
call("Vehicle owner pin", "POST", "/api/v1/driver/pin?pin=141414", DRV3)
r = call("Vehicle owner registers a van", "POST", "/api/v1/vehicle/register", DRV3,
         {"vehicleNumber": f"PD-{SUF}E", "vehicleInfo": "Hiace van", "numberOfSeats": 10,
          "hasAC": True, "hasHeating": False, "pin": "141414"})
V5 = ENV["vehicle5"] = data(r, "vehicleId")
r = call("Vehicle owner registers a car", "POST", "/api/v1/vehicle/register", DRV3,
         {"vehicleNumber": f"PD-{SUF}F", "vehicleInfo": "Corolla", "numberOfSeats": 4,
          "hasAC": True, "hasHeating": True, "pin": "141414"})
V6 = ENV["vehicle6"] = data(r, "vehicleId")

call("Join with vehicles only and no vehicle (refused)", "POST", "/api/v1/pickdrop/request", DRV3,
     {"serviceId": S, "joinType": "vehicles", "vehicleIds": []},
     expect=400, note="somebody who joins only through their vehicles has to bring at least one")
r = call("Join with vehicles only", "POST", "/api/v1/pickdrop/request", DRV3,
         {"serviceId": S, "joinType": "vehicles", "vehicleIds": [V5, V6]},
         note="they belong to the service through their vehicles and never drive its shifts")
ENV["driver3_request"] = data(r, "requestId")
r = call("Pending vehicle requests (vehicles only member)", "GET", "/api/v1/pickdrop/requests?type=vehicle&page=1", OWNER)
offers = {x["vehicleId"]: x for x in (data(r, "requests") or [])}
check("Offered vehicles say their owner joined with vehicles only",
      offers.get(V5, {}).get("ownerJoinType") == "vehicles" and offers.get(V6, {}).get("ownerJoinType") == "vehicles")
r = call("Approve a vehicles only member and their vehicles", "PATCH", "/api/v1/pickdrop/requests", OWNER, {"decisions": [
    {"type": "driver", "requestId": ENV["driver3_request"], "action": "approve"},
    {"type": "vehicle", "requestId": offers.get(V5, {}).get("requestId"), "action": "approve"},
    {"type": "vehicle", "requestId": offers.get(V6, {}).get("requestId"), "action": "approve"},
]})
check("The member and both vehicles are approved", len(data(r, "applied") or []) == 3)
r = call("My service (vehicles only member)", "GET", "/api/v1/pickdrop", DRV3)
check("The membership says vehicles only", data(r, "membership", "joinType") == "vehicles")
r = call("Available drivers leave out vehicles only members", "GET", "/api/v1/pickdrop/drivers/available?page=1", OWNER)
check("A vehicles only member is never offered as a driver", DRV3_ID not in ids_of(data(r, "drivers"), "driverId"))
call("Vehicles only member put behind the wheel (refused)", "POST", "/api/v1/shift", OWNER,
     variant(driverId=DRV3_ID, vehicleId=V5, locations=[at(BAHRIA, "10:00"), at(ROOTS, "10:30")], passengers=[]),
     expect=400, note="they joined with vehicles only, somebody else drives their vehicles")
r = call("Shift on the member's van, owner driving", "POST", "/api/v1/shift", OWNER,
         variant(vehicleId=V5, locations=[at(BAHRIA, "10:00"), at(ROOTS, "10:30")], passengers=[]),
         note="the vehicle's owner is told their vehicle is on a shift")
ENV["shift_v5"] = data(r, "shiftId")
r = call("Shift on the member's car at the same time, second driver", "POST", "/api/v1/shift", OWNER,
         variant(driverId=DRV2_ID, vehicleId=V6, locations=[at(DHA, "10:00"), at(ROOTS, "10:30")], passengers=[]),
         note="two vehicles of one owner on two shifts at once, each with its own driver")
ENV["shift_v6"] = data(r, "shiftId")
r = call("My shifts (vehicles only member)", "GET", "/api/v1/shift/mine?page=1", DRV3,
         note="the shifts their vehicles are on")
mine = ids_of(data(r, "shifts"), "id")
check("A vehicle owner sees every shift their vehicles are on", ENV["shift_v5"] in mine and ENV["shift_v6"] in mine)
r = call("Vehicle owner reads a shift their vehicle is on", "GET", f"/api/v1/shift/detail?shift_id={ENV['shift_v5']}", DRV3)
check("The shift names its vehicle's owner", data(r, "shift", "vehicleOwnerId") == DRV3_ID)
call("Withdraw a vehicle that is on a shift (refused)", "DELETE", f"/api/v1/pickdrop/vehicle/offer?vehicle_id={V6}", DRV3,
     expect=400, note="an active shift runs on it")
call("Vehicles only member enables a service (refused)", "POST", "/api/v1/pickdrop", DRV3,
     {"name": "Own service", "description": "", "vehicleIds": []}, expect=400, note="they already belong to a service")
call("Vehicle owner's ride on top of their vehicle's shift (refused)", "POST", "/api/v1/ride/create", DRV3,
     {"startDatetime": f"{D1} 10:05:00", "estimatedEndDatetime": f"{D1} 10:20:00", "numberOfSeats": 2,
      "startLocation": "Location A", "endLocation": "Location B", "routePoints": ["LocationA1"], "fare": 20.5,
      "routeDetails": "Clashes with the shift", "vehicleId": V5, "makeTemplate": False, "isRecurring": False,
      "frequency": 1, "period": 1, "daysOfWeek": [1]},
     expect=400, note="the vehicle is on a shift trip at that hour")

section("DRIVER UPDATES AND TRAVEL HISTORY")
r = call("Driver sends a location update", "POST", "/api/v1/shift/location", DRV2,
         {"shiftId": T, "message": "Running five minutes late", "location": "Gulberg Greens main gate",
          "lat": 33.6180, "lng": 73.1560}, note="only the passengers travelling on today's trip receive it")
check("Only the shift's passengers are told", data(r, "recipients") == 1, f"recipients {data(r, 'recipients')}")
call("Update from a driver who is not driving (refused)", "POST", "/api/v1/shift/location", OWNER,
     {"shiftId": T, "message": "Hello"}, expect=400, note="only the driver of the shift")
call("Update on a shift with no trip today (refused)", "POST", "/api/v1/shift/location", DRV2,
     {"shiftId": C, "message": "Hello"}, expect=400, note="that shift does not run today")
wait_for_clock(T_START)
call("Mark absent after the trip started (refused)", "PATCH", "/api/v1/passenger/shift/attendance", P1,
     {"shiftId": T, "date": day(0), "status": "absent"}, expect=400, note="a trip that has started cannot change")
r = call("Travel history", "GET", "/api/v1/passenger/shift/history?page=1", P1)
check("Today's trip is in the travel history", T in ids_of(data(r, "trips"), "shiftId"))

section("SHIFT REQUESTS")
r = call("Create shift request", "POST", "/api/v1/passenger/shift/request", P3,
         {"daysOfWeek": [1, 2, 3, 4, 5], "contactNumber": "+923001234567",
          "note": "A seat for my daughter", "locations": [at(G11, "07:30"), at(BLUE, "08:15")]})
ENV["shift_request"] = data(r, "requestId")
r = call("Create shift request for one service", "POST", "/api/v1/passenger/shift/request", P1,
         {"serviceId": S, "daysOfWeek": [6], "contactNumber": "+923001234568",
          "note": "Saturday classes", "locations": [at(BAHRIA, "09:00"), at(ROOTS, "10:00")]})
ENV["shift_request_addressed"] = data(r, "requestId")
call("Shift request with one place (refused)", "POST", "/api/v1/passenger/shift/request", P3,
     {"daysOfWeek": [1], "contactNumber": "+923001234567", "note": "", "locations": [at(G11, "07:30")]},
     expect=400, note="a requirement needs where from and where to")
call("My shift requests", "GET", "/api/v1/passenger/shift/requests?page=1", P3)
r = call("Search shift requests (owner)", "GET", "/api/v1/shift/requests?page=1", OWNER)
found = ids_of(data(r, "requests"), "id")
check("Owner finds open and addressed requests",
      ENV["shift_request"] in found and ENV["shift_request_addressed"] in found)
call("Search shift requests by place", "GET", "/api/v1/shift/requests?page=1&search=Blue", OWNER)
r = call("Search shift requests in a time window", "GET", "/api/v1/shift/requests?page=1&start_time=07:00&end_time=09:00", OWNER,
         note="like the ride search: requests starting at or after start_time and over by end_time")
found = ids_of(data(r, "requests"), "id")
check("The time window keeps the morning request and leaves out the later one",
      ENV["shift_request"] in found and ENV["shift_request_addressed"] not in found)
r = call("My shift requests in a time window", "GET", "/api/v1/passenger/shift/requests?page=1&start_time=07:00&end_time=09:00", P3)
check("A passenger's own list filters by time too", ENV["shift_request"] in ids_of(data(r, "requests"), "id"))
call("Delete shift request", "DELETE", f"/api/v1/passenger/shift/request?request_id={ENV['shift_request']}", P3)
for i in range(5):
    call(f"Shift request number {i + 1}", "POST", "/api/v1/passenger/shift/request", P3,
         {"daysOfWeek": [1, 2, 3], "contactNumber": "+923001234567", "note": f"option {i + 1}",
          "locations": [at(G11, f"1{i}:00"), at(BLUE, f"1{i}:45")]})
r = call("A sixth open shift request (refused)", "POST", "/api/v1/passenger/shift/request", P3,
         {"daysOfWeek": [1], "contactNumber": "+923001234567", "note": "one too many",
          "locations": [at(G11, "16:00"), at(BLUE, "16:45")]}, expect=400, note="a passenger keeps at most five requests open")
check("The refusal names the cap", "at most 5" in str(r.get("message")), str(r.get("message")))
call("Shift request from a place to itself (refused)", "POST", "/api/v1/passenger/shift/request", P1,
     {"daysOfWeek": [1], "contactNumber": "+923001234567", "note": "",
      "locations": [at(G11, "16:00"), at(G11, "16:45")]}, expect=400)

section("PLACE NOTIFICATIONS")
# a driver follows places to hear about ride requests and a passenger device follows places to
# hear about rides; the push carries the link to open and is never stored. The ride and the
# ride request below start at Location A, which both of them follow.
PA_M = "+92340" + SUF + "7"
r = call("Register place alerts driver", "POST", "/api/v1/user/register/driver", OPEN_TOKEN,
         {"deviceId": "flow-pa", "mobile": PA_M, "name": "Place Alerts Driver", "password": "Golang@12122", "gender": "male"})
call("Verify place alerts driver otp", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": PA_M, "otp": data(r, "tempOTP"), "operation": "ACTIVATE_ROLE_DRIVER"})
r = call("Login place alerts driver with an fcm", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "flow-pa", "mobile": PA_M, "password": "Golang@12122", "fcm": "flow-fcm-driver-" + SUF})
PA = data(r, "sessionId")
call("Place alerts driver pin", "POST", "/api/v1/driver/pin?pin=141414", PA)

r = call("Driver notification settings before saving", "GET", "/api/v1/driver/notification/settings", PA)
check("A driver who never saved follows nothing", data(r, "enabled") is False and data(r, "places") == [],
      json.dumps(data(r)))
r = call("Save driver notification settings", "PUT", "/api/v1/driver/notification/settings", PA,
         {"enabled": True, "places": ["  location a ", "LOCATION   B", "Location A", ""]},
         note="places come back trimmed, lower cased, spaces collapsed, blanks and repeats dropped")
check("A driver's places are kept case blind and without repeats",
      data(r, "places") == ["location a", "location b"], json.dumps(data(r)))
r = call("Get driver notification settings", "GET", "/api/v1/driver/notification/settings", PA)
check("The driver's places read back", data(r, "enabled") is True and data(r, "places") == ["location a", "location b"],
      json.dumps(data(r)))
call("Driver notification settings with more than 10 places (refused)", "PUT", "/api/v1/driver/notification/settings", PA,
     {"enabled": True, "places": [f"place {i}" for i in range(11)]}, expect=400)
call("Driver notification settings with a place too long (refused)", "PUT", "/api/v1/driver/notification/settings", PA,
     {"enabled": True, "places": ["x" * 51]}, expect=400, note="a place is at most 50 characters, like a ride location")

DEVICE = "flow-device-" + SUF
r = call("Passenger device notification settings", "PUT", "/api/v1/passenger/notification/settings", OPEN_TOKEN,
         {"deviceId": DEVICE, "fcm": "flow-fcm-device-" + SUF, "enabled": True, "places": ["LocationA1", "Location B"]},
         note="a passenger needs no account for this, the setting belongs to the device")
check("A device's places are kept case blind",
      data(r, "places") == ["locationa1", "location b"] and data(r, "deviceId") == DEVICE, json.dumps(data(r)))
r = call("Get passenger device notification settings", "GET",
         f"/api/v1/passenger/notification/settings?device_id={DEVICE}", OPEN_TOKEN)
check("The device's places read back", data(r, "places") == ["locationa1", "location b"], json.dumps(data(r)))
r = call("Passenger device settings never saved", "GET",
         f"/api/v1/passenger/notification/settings?device_id=never-saved-{SUF}", OPEN_TOKEN)
check("A device that never saved follows nothing", data(r, "enabled") is False and data(r, "places") == [],
      json.dumps(data(r)))
call("Passenger device settings without an fcm (refused)", "PUT", "/api/v1/passenger/notification/settings", OPEN_TOKEN,
     {"deviceId": DEVICE, "enabled": True, "places": ["Location B"]}, expect=400, note="the fcm is where the alerts go")
call("Passenger device settings without a device id (refused)", "PUT", "/api/v1/passenger/notification/settings",
     OPEN_TOKEN, {"fcm": "flow-fcm-device-" + SUF, "enabled": True, "places": ["Location B"]}, expect=400)

section("RIDE SHARE")
ride_body = {
    "startDatetime": f"{D_RIDE} 12:00:00", "estimatedEndDatetime": f"{D_RIDE} 13:00:00",
    "numberOfSeats": 3, "startLocation": "Location A", "endLocation": "Location B",
    "routePoints": ["LocationA1", "LocationA2"], "fare": 20.5,
    "routeDetails": "Via Highway 1", "vehicleId": V1,
    "makeTemplate": True, "isRecurring": False, "frequency": 1, "period": 1, "daysOfWeek": [1]}
r = call("Create carpool ride", "POST", "/api/v1/ride/create", OWNER, ride_body)
ENV["ride"] = data(r, "id")
r = call("Ride from a place to itself (refused)", "POST", "/api/v1/ride/create", OWNER,
         dict(ride_body, endLocation="  LOCATION a ", makeTemplate=False), expect=400,
         note="start and end are compared case blind")
check("The refusal says the start and end are the same place", "cannot be the same" in str(r.get("message")),
      str(r.get("message")))
call("Ride with more seats than the vehicle (refused)", "POST", "/api/v1/ride/create", OWNER,
     dict(ride_body, numberOfSeats=12, makeTemplate=False), expect=400, note="the vehicle has 8 seats")
call("Ride on another driver's vehicle (refused)", "POST", "/api/v1/ride/create", OWNER,
     dict(ride_body, vehicleId=V2, makeTemplate=False), expect=400, note="a ride goes on your own vehicle")
call("Ride on top of a shift trip (refused)", "POST", "/api/v1/ride/create", OWNER,
     dict(ride_body, startDatetime=f"{D1} 07:10:00", estimatedEndDatetime=f"{D1} 07:40:00", makeTemplate=False),
     expect=400, note="the driver and the vehicle are on the morning run")
call("Shift on top of a ride (refused)", "POST", "/api/v1/shift", OWNER,
     variant(vehicleId=V3, daysOfWeek=[DOW_RIDE], startDate=D_RIDE, endDate=D_RIDE,
             locations=[at(BAHRIA, "12:10"), at(ROOTS, "12:40")], passengers=[]),
     expect=400, note="the owner drives a carpool ride at that hour")
one_seat = dict(ride_body, vehicleId=V3, numberOfSeats=1, makeTemplate=False)
call("Overlapping ride on the same vehicle (refused)", "POST", "/api/v1/ride/create", OWNER,
     dict(ride_body, startDatetime=f"{D_RIDE} 12:30:00", estimatedEndDatetime=f"{D_RIDE} 13:30:00", makeTemplate=False),
     expect=400, note="the vehicle already carries the 12:00 ride")
r = call("Same driver on another vehicle at the same time (refused)", "POST", "/api/v1/ride/create", OWNER,
         dict(one_seat, startDatetime=f"{D_RIDE} 12:30:00", estimatedEndDatetime=f"{D_RIDE} 13:30:00"),
         expect=400, note="a driver cannot drive two vehicles at once")
check("The refusal names the driver's other ride", "The driver already has a ride" in str(r.get("message")),
      str(r.get("message")))
r = call("Ride right after another ride", "POST", "/api/v1/ride/create", OWNER,
         dict(one_seat, startDatetime=f"{D_RIDE} 13:00:00", estimatedEndDatetime=f"{D_RIDE} 14:00:00"),
         note="it starts the minute the other ends, touching rides do not overlap")
ENV["ride_after"] = data(r, "id")
r = call("Recurring series landing on a ride (refused)", "POST", "/api/v1/ride/create", OWNER,
         dict(one_seat, startDatetime=f"{day(8)} 12:30:00", estimatedEndDatetime=f"{day(8)} 13:30:00",
              isRecurring=True, frequency=3, period=1),
         expect=400, note="its third ride lands on the 12:00 ride, so none of the series is created")
check("The series refusal names the clashing date", D_RIDE in str(r.get("message")), str(r.get("message")))
r = call("The refused series left nothing behind", "POST", "/api/v1/ride/create", OWNER,
         dict(one_seat, startDatetime=f"{day(8)} 12:30:00", estimatedEndDatetime=f"{day(8)} 13:30:00"),
         note="the first date of the refused series is still free")
ENV["ride_free"] = data(r, "id")
r = call("Recurring series landing on a shift trip (refused)", "POST", "/api/v1/ride/create", OWNER,
         dict(one_seat, startDatetime=f"{D0} 07:10:00", estimatedEndDatetime=f"{D0} 07:40:00",
              isRecurring=True, frequency=2, period=1),
         expect=400, note="the first day is free, the next is the morning run, and the whole series is refused")
check("The series refusal names the shift and its date",
      "shift" in str(r.get("message")) and D1 in str(r.get("message")), str(r.get("message")))
call("Recurring series that runs into itself (refused)", "POST", "/api/v1/ride/create", OWNER,
     dict(one_seat, startDatetime=f"{day(11)} 20:00:00", estimatedEndDatetime=f"{day(12)} 21:00:00",
          isRecurring=True, frequency=2, period=1),
     expect=400, note="a 25 hour ride cannot repeat every day")
r = call("Create a recurring ride series", "POST", "/api/v1/ride/create", OWNER,
         dict(one_seat, startDatetime=f"{day(11)} 18:00:00", estimatedEndDatetime=f"{day(11)} 19:00:00",
              isRecurring=True, frequency=2, period=1),
         note="every date is checked before anything is written")
ENV["series"] = data(r, "id")
r = call("Get a ride series", "GET", f"/api/v1/ride?ride_id={ENV['series']}", OPEN_TOKEN)
check("A daily series with two repeats writes both repeats", len(data(r, "childRides") or []) == 2,
      f"children {len(data(r, 'childRides') or [])}")
r = call("Cancel the ride series", "DELETE", f"/api/v1/ride/series?ride_id={ENV['series']}", OWNER)
check("Cancelling a series removes all three rides", len(data(r, "deletedRides") or []) == 3,
      f"deleted {len(data(r, 'deletedRides') or [])}")
call("Empty status leaves the ride alone", "PATCH", f"/api/v1/driver/ride/update?ride_id={ENV['ride_after']}", OWNER,
     {"status": ""}, note="only status inactive switches a ride off, through the cancellation guards and the archive")
call("The ride is still active", "GET", f"/api/v1/ride?ride_id={ENV['ride_after']}", OPEN_TOKEN)
call("Cancel a ride", "PATCH", f"/api/v1/driver/ride/update?ride_id={ENV['ride_free']}", OWNER,
     {"status": "inactive"}, note="archived, then deleted")
call("Update ride seats", "PATCH", f"/api/v1/driver/ride/update?ride_id={ENV['ride']}", OWNER, {"numberOfSeats": 2})
call("Update ride above the vehicle (refused)", "PATCH", f"/api/v1/driver/ride/update?ride_id={ENV['ride']}", OWNER,
     {"numberOfSeats": 20}, expect=400, note="the same capacity rule as creating a ride")
call("Update somebody else's ride (refused)", "PATCH", f"/api/v1/driver/ride/update?ride_id={ENV['ride']}", DRV2,
     {"numberOfSeats": 2}, expect=400, note="only the driver of a ride can change it")
call("Driver rides", "GET", "/api/v1/driver/rides?page=1&status=all", OWNER)
call("Get one ride", "GET", f"/api/v1/ride?ride_id={ENV['ride']}", OPEN_TOKEN)
r = call("Filtered rides", "GET",
         f"/api/v1/ride/filtered?page=1&search=LocationA1&start_time={quote(D_RIDE + ' 00:00:00')}"
         f"&estimated_end_time={quote(D_RIDE + ' 23:59:59')}", OPEN_TOKEN,
         note="without dates the search only looks at the next seven days, the ride is further out")
check("The search finds the carpool ride", ENV["ride"] in ids_of(data(r, "rides"), "id"))
r = call("Ride templates", "GET", "/api/v1/ride/templates", OWNER)
templates = data(r) or []
ENV["ride_template"] = next((t["id"] for t in templates if t.get("rideId") == ENV["ride"]), None)
call("Delete ride template", "DELETE", f"/api/v1/ride/template?ride_template_id={ENV['ride_template']}", OWNER)
r = call("Passenger ride request", "POST", "/api/v1/passenger/ride/request", OPEN_TOKEN, {
    "startDatetime": f"{D_RIDE} 15:30:00", "estimatedEndDatetime": f"{D_RIDE} 17:00:00",
    "numberOfSeats": 2, "startLocation": "Location A", "endLocation": "Location B",
    "routeDetails": "via gt road", "contactNumber": "+923301221121"})
ENV["ride_request"] = data(r, "requestId")
call("Get a posted ride request", "GET", f"/api/v1/ride/request?request_id={ENV['ride_request']}", OPEN_TOKEN)
call("Get ride requests", "GET", "/api/v1/driver/ride/requests?page=1", OWNER)
call("Get announcements", "GET", "/api/v1/announcements", OPEN_TOKEN)
call("Driver notifications", "GET", "/api/v1/user/notifications", OWNER)
call("Passenger notifications", "GET", "/api/v1/user/notifications", P1,
     note="notifications belong to the account, so a person reads them in one place whatever roles they hold")
r = call("Place alerts driver notifications", "GET", "/api/v1/user/notifications", PA,
         note="the ride request above starts at a place this driver follows, and place alerts are never stored")
notes = data(r, "notifications") or []
check("A driver's own notifications are stored, their place alerts never are",
      len(notes) > 0 and not any("For Your Places" in (n.get("title") or "") for n in notes),
      f"{len(notes)} stored: {[n.get('title') for n in notes]}")

section("LEGACY SEAT BOOKING")
r = call("Get one ride", "GET", f"/api/v1/ride?ride_id={ENV['ride']}", OPEN_TOKEN)
ENV["ride_code"] = data(r, "ride", "code")
call("Book a seat with a negative seat count (refused)", "POST", "/api/v1/driver/seat/book", OWNER, {
    "rideId": ENV["ride"], "name": "Phone Caller", "mobileNumber": "+923001112233",
    "code": ENV["ride_code"], "seats": -1, "isBook": True}, expect=400)
r = call("Driver books a seat for a phone caller", "POST", "/api/v1/driver/seat/book", OWNER, {
    "rideId": ENV["ride"], "name": "Phone Caller", "mobileNumber": "+923001112233",
    "code": ENV["ride_code"], "seats": 1, "isBook": True},
    note="the older way to fill a ride board post: the driver takes the call and enters the booking themselves")
ENV["driver_booking"] = data(r, "bookingId")
call("Driver's bookings on the ride", "GET", f"/api/v1/driver/bookings?ride_id={ENV['ride']}", OWNER)
r = call("Another driver reads the ride's bookings (refused)", "GET", f"/api/v1/driver/bookings?ride_id={ENV['ride']}", DRV2,
         expect=400, note="the names and numbers on a booking are only for the driver of the ride")
check("Nothing about the bookers leaks", "+923001112233" not in json.dumps(r), json.dumps(r)[:120])
call("Reserve (confirm) a booking", "GET", f"/api/v1/driver/booking/reserve?booking_id={ENV['driver_booking']}", OWNER)
call("Driver unbooks the seat", "POST", "/api/v1/driver/seat/book", OWNER, {
    "rideId": ENV["ride"], "mobileNumber": "+923001112233", "code": ENV["ride_code"], "isBook": False},
    note="frees it back up for someone else")
call("Passenger books a seat with a negative seat count (refused)", "POST", "/api/v1/passenger/seat/book", OPEN_TOKEN, {
    "rideId": ENV["ride"], "name": "Direct Rider", "mobileNumber": "+923001112244",
    "seats": -1, "code": ENV["ride_code"]}, expect=400)
call("Passenger books a seat directly", "POST", "/api/v1/passenger/seat/book", OPEN_TOKEN, {
    "rideId": ENV["ride"], "name": "Direct Rider", "mobileNumber": "+923001112244",
    "seats": 1, "code": ENV["ride_code"]},
    note="the open-board equivalent: a rider with the ride's code books straight from the app, no driver call needed")
r = call("The same number books the ride again (refused)", "POST", "/api/v1/passenger/seat/book", OPEN_TOKEN, {
    "rideId": ENV["ride"], "name": "Direct Rider", "mobileNumber": "+923001112244",
    "seats": 1, "code": ENV["ride_code"]}, expect=400, note="one booking per number per ride, unbook it to change the seats")
check("The refusal says the number already holds a booking", "already holds a booking" in str(r.get("message")), str(r.get("message")))
call("Rate the driver", "POST", "/api/v1/driver/rate", OPEN_TOKEN,
     {"driverId": OWNER_ID, "rideId": ENV["ride"], "mobileNumber": "+923001112244", "rating": 5},
     note="left after a ride, public because the rider may not hold a driver session")

section("ADMIN OVERSIGHT")
r = call("Admin overview (populated)", "GET", "/api/v1/admin/overview", adm,
         note="now counts Pick & Drop services, shifts, advertisements and open demand too")
check("The overview counts the live shift", data(r, "shifts", "live") >= 1, str(data(r, "shifts")))
r = call("Admin lists every Pick & Drop service", "GET", "/api/v1/admin/pickdrop/services?page=1", adm)
check("The service shows up with its roster", S in ids_of(data(r, "services"), "id"))
r = call("Admin searches services by name", "GET", "/api/v1/admin/pickdrop/services?page=1&search=School", adm)
check("The search finds it by name", S in ids_of(data(r, "services"), "id"))
r = call("Admin reads one service", "GET", f"/api/v1/admin/pickdrop/service?service_id={S}", adm,
         note="the same roster counts the owner sees, plus every active shift it runs")
check("Its shifts are listed", A in ids_of(data(r, "shifts"), "id"))
check("Its roster counts are populated", data(r, "counts", "approvedDrivers") >= 1, json.dumps(data(r, "counts")))
call("Read a service that does not exist (refused)", "GET", "/api/v1/admin/pickdrop/service?service_id=00000000-0000-0000-0000-000000000000", adm,
     expect=400)
r = call("Admin lists every shift on the platform", "GET", "/api/v1/admin/shifts?page=1", adm)
check("The morning run is in it", A in ids_of(data(r, "shifts"), "id"))
r = call("Admin searches shifts by service name", "GET", "/api/v1/admin/shifts?page=1&search=School", adm)
check("The search finds the service's shifts", A in ids_of(data(r, "shifts"), "id"))
r = call("Admin lists open shift requests", "GET", "/api/v1/admin/shift/requests?page=1", adm)
check("A request addressed to the service is visible platform wide",
      ENV["shift_request_addressed"] in ids_of(data(r, "requests"), "id"))
r = call("Admin lists advertisements", "GET", "/api/v1/admin/pickdrop/advertisements?page=1", adm)
check("The remaining advertisement is visible", ENV["ad1"] in ids_of(data(r, "advertisements"), "id"))
call("Admin list passengers", "GET", "/api/v1/admin/passengers?page=1", adm)
call("Admin passenger profile", "GET", f"/api/v1/admin/passenger?passenger_id={P1_ID}", adm)
call("Admin list vehicles", "GET", "/api/v1/admin/vehicles?page=1", adm)
call("Admin list drivers", "GET", "/api/v1/admin/drivers?page=1", adm)
call("Admin list rides", "GET", "/api/v1/admin/rides?page=1", adm)
call("Admin suspend passenger", "PATCH", f"/api/v1/admin/passenger/status?passenger_id={P3_ID}", adm,
     {"status": "inactive"})
call("A suspended passenger is refused the passenger apis", "GET", "/api/v1/passenger/availability", P3,
     expect=401, note="suspending the passenger role ends what that role could reach, at once, on a token they already hold")
call("The suspended passenger is still a person", "GET", "/api/v1/user/info", P3,
     note="the account itself was not suspended, only the one role, which is what lets an admin stop somebody riding without stopping them driving")
call("Suspended passenger cannot log in", "POST", "/api/v1/user/login", OPEN_TOKEN,
     {"deviceId": "p3", "mobile": PSG3_M, "password": "Golang@12122"},
     expect=401, note="riding was the only role this account held, so there is nothing left to hand a token for")
call("Admin restore passenger", "PATCH", f"/api/v1/admin/passenger/status?passenger_id={P3_ID}", adm,
     {"status": "active"})
call("Admin suspend driver", "PATCH", f"/api/v1/admin/driver/status?driver_id={DRV2_ID}", adm,
     {"status": "inactive"})
r = call("A shift whose driver is suspended", "GET", f"/api/v1/shift/detail?shift_id={C}", OWNER,
         note="the owner is notified and the shift reads driverSuspended until another driver is assigned")
check("The shift says its driver is suspended", data(r, "shift", "driverSuspended") is True, json.dumps(data(r, "shift"))[:200])
call("Admin restore driver", "PATCH", f"/api/v1/admin/driver/status?driver_id={DRV2_ID}", adm,
     {"status": "active"})
call("Admin suspends a passenger who rides a shift", "PATCH", f"/api/v1/admin/passenger/status?passenger_id={P2_ID}", adm,
     {"status": "inactive"}, note="a suspended passenger is taken off every active shift and the owner is told; the membership stays")
r = call("The shift after its passenger was suspended", "GET", f"/api/v1/shift/detail?shift_id={A}", OWNER)
check("The suspended passenger's seat was given back", P2_ID not in ids_of(data(r, "passengers"), "passengerId"),
      json.dumps(data(r, "shift", "seats")))
call("Admin restores the passenger", "PATCH", f"/api/v1/admin/passenger/status?passenger_id={P2_ID}", adm, {"status": "active"})
call("The owner seats them again", "PUT", "/api/v1/shift/passengers", OWNER, {"shiftId": A, "add": [{"passengerId": P2_ID, "locationSequence": 2}]})
call("Delete a driver who owns a service (refused)", "DELETE", f"/api/v1/admin/driver?user_id={OWNER_ID}", adm,
     expect=400, note="the service and its shifts would be left without an owner")
call("Admin broadcasts a notification", "POST", "/api/v1/admin/broadcast", adm,
     {"userType": "driver", "title": "Fare update", "message": "Fares are unchanged this month", "notificationType": "information"},
     note="userType is the role name now, not 1 or 2, so a role added later needs no new number")
r = call("Admin posts an announcement", "POST", "/api/v1/admin/announcement", adm,
         {"title": "Eid holiday hours", "message": "Reduced service Eid week", "type": "general", "link": ""})
call("Get announcements", "GET", "/api/v1/announcements", OPEN_TOKEN,
     note="what the announcement above looks like once it's live")
call("Get-in-touch requests", "GET", "/api/v1/admin/approch?type=contact&page=1", adm,
     note="submissions from the public get-in-touch form below")

section("CONTACT")
call("Get in touch", "POST", "/api/v1/approach", OPEN_TOKEN,
     {"name": "Interested Fleet Owner", "number": "+923001234599", "email": "owner@example.com",
      "message": "We run 12 vans in Lahore, interested in Pick & Drop", "type": "contact"},
     note="public contact form — type is contact or complain")

section("ACCOUNT LIFECYCLE")
LC_M, LC_P_M = "+92340" + SUF + "8", "+92340" + SUF + "9"
call("Lifecycle driver · Register", "POST", "/api/v1/user/register/driver", OPEN_TOKEN,
     {"deviceId": "lc", "mobile": LC_M, "name": "Lifecycle Driver", "password": "Golang@12122", "gender": "male"})
call("Unverified account, wrong password (refused)", "POST", "/api/v1/user/login", OPEN_TOKEN,
     {"deviceId": "lc", "mobile": LC_M, "password": "Not@thePassword1"}, expect=401,
     note="the password is checked before a fresh code is texted to an account still waiting on its code")
r = call("Resend OTP", "POST", f"/api/v1/otp/resend?mobile_number={quote(LC_M)}&otp_operation=ACTIVATE_ROLE_DRIVER", OPEN_TOKEN,
         note="issues a fresh code for the same operation; the one from registration no longer verifies")
r = call("Lifecycle driver · Verify OTP", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
         {"mobile": LC_M, "otp": data(r, "tempOTP"), "operation": "ACTIVATE_ROLE_DRIVER"},
         note="verified with the resent code, not the original one")
r = call("Lifecycle driver · Login", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "lc", "mobile": LC_M, "password": "Golang@12122"})
LC = data(r, "sessionId")
call("Resend once nothing is waiting (refused)", "POST", f"/api/v1/otp/resend?mobile_number={quote(LC_M)}&otp_operation=ACTIVATE_ROLE_DRIVER",
     OPEN_TOKEN, expect=400, note="a resend issues a fresh code whenever something still waits on one, even after the last expired")
r = call("Forgot password for a number nobody has", "GET", "/api/v1/user/password/forgot?mobile_number=%2B923499999999", OPEN_TOKEN,
         note="the same answer as for a registered number, and nothing is sent")
check("No code for an unknown number", not data(r, "tempOTP"))
call("Lifecycle driver · Set pin", "POST", "/api/v1/driver/pin?pin=151515", LC)

# password and pin, forgotten or just changed, are both two-step: the first call only
# sends a confirmation OTP, nothing changes until it is verified back
call("Driver · Change password, wrong current one (refused)", "POST", "/api/v1/user/password/reset", LC,
     {"oldPassword": "not the real password", "newPassword": "Golang@12124"}, expect=400)
r = call("Driver · Change password", "POST", "/api/v1/user/password/reset", LC,
         {"oldPassword": "Golang@12122", "newPassword": "Golang@12124"},
         note="only sends a confirmation OTP; the password is still the one above until it's verified")
call("Driver · Confirm the password change", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": LC_M, "otp": data(r, "tempOTP"), "operation": "UPDATE_PASSWORD"},
     note="this time no password in the body, the new one was already cached by the step above")
r = call("Driver · Sign in after the password change", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "lc", "mobile": LC_M, "password": "Golang@12124"},
         note="the change signed the old session out")
LC = data(r, "sessionId")

r = call("Driver · Forgot pin", "GET", f"/api/v1/driver/pin/forgot?mobile_number={quote(LC_M)}", OPEN_TOKEN)
call("Driver · Confirm the new pin", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": LC_M, "otp": data(r, "tempOTP"), "operation": "FORGOT_PIN", "pin": "161616"})
r = call("Driver · Change pin", "POST", "/api/v1/driver/pin/reset", LC, {"oldPin": "161616", "newPin": "171717"})
call("Driver · Confirm the pin change", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": LC_M, "otp": data(r, "tempOTP"), "operation": "UPDATE_PIN"})

# switching a role off is only allowed while something else on the account still
# works, so this driver picks up riding first and signs in again for a token that
# carries both
call("Driver · Switch off the only role there is (refused)", "PATCH", "/api/v1/user/role/status", LC,
     {"role": "driver", "status": "inactive"}, expect=400,
     note="it would leave the account able to do nothing, and nothing can be switched back on without signing in")
r = call("Lifecycle driver · Asks to join the service", "POST", "/api/v1/pickdrop/request", LC, {"serviceId": S, "vehicleIds": []})
call("Owner turns the lifecycle driver down", "PATCH", "/api/v1/pickdrop/requests", OWNER,
     {"decisions": [{"type": "driver", "requestId": data(r, "requestId"), "action": "reject"}]})
r = call("Rejected driver asks again straight away (refused)", "POST", "/api/v1/pickdrop/request", LC,
         {"serviceId": S, "vehicleIds": []}, expect=400, note="drivers wait seven days after a rejection or removal, like passengers")
check("The driver's refusal says when they can ask again", "you can ask again from" in str(r.get("message")), str(r.get("message")))
r = call("Turned-down driver's own Pick & Drop view", "GET", "/api/v1/pickdrop", LC,
         note="a driver who belongs nowhere sees the services that turned them down and from when they may ask again")
check("rejoinCooldowns names the service and the date",
      any(x["serviceId"] == S and x["canRequestAgainFrom"] for x in (data(r, "rejoinCooldowns") or [])),
      json.dumps(data(r, "rejoinCooldowns")))
call("Lifecycle driver · Also take up riding", "POST", "/api/v1/user/role", LC, {"role": "passenger"})
r = call("Lifecycle driver · Sign in again for a token carrying both", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "lc", "mobile": LC_M, "password": "Golang@12124"})
LC = data(r, "sessionId")
call("Driver · Switch own driving off", "PATCH", "/api/v1/user/role/status", LC,
     {"role": "driver", "status": "inactive"},
     note="one role at a time: the account and any other role it holds are untouched")
call("Driver · Switch own driving back on", "PATCH", "/api/v1/user/role/status", LC,
     {"role": "driver", "status": "active"})

r = call("Lifecycle passenger · Register", "POST", "/api/v1/user/register/passenger", OPEN_TOKEN,
         {"deviceId": "lcp", "mobile": LC_P_M, "name": "Lifecycle Passenger", "gender": "female", "password": "Golang@12122"})
call("Lifecycle passenger · Verify OTP", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": LC_P_M, "otp": data(r, "tempOTP"), "operation": "ACTIVATE_ROLE_PASSENGER"})
r = call("Lifecycle passenger · Login", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "lcp", "mobile": LC_P_M, "password": "Golang@12122"})
LCP = data(r, "sessionId")
r = call("Passenger · Change password", "POST", "/api/v1/user/password/reset", LCP,
         {"oldPassword": "Golang@12122", "newPassword": "Golang@12123"},
         note="two-step like the driver's: a confirmation OTP first, nothing changes until it's verified")
call("Passenger · Confirm the password change", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": LC_P_M, "otp": data(r, "tempOTP"), "operation": "UPDATE_PASSWORD"})
r = call("Passenger · Sign in after the password change", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "lcp", "mobile": LC_P_M, "password": "Golang@12123"})
LCP = data(r, "sessionId")

# forgotten rather than changed, on the passenger: a number can be sent five codes an
# hour, and the driver above already uses its five
r = call("Passenger · Forgot password", "GET", f"/api/v1/user/password/forgot?mobile_number={quote(LC_P_M)}", OPEN_TOKEN,
         note="always 200 whether or not the number is registered, so a caller can't probe for accounts by it")
call("Passenger · Confirm the new password", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": LC_P_M, "otp": data(r, "tempOTP"), "operation": "FORGOT_PASSWORD", "password": "Golang@12125"},
     note="the new password rides along with this call, nothing was cached by the step above")
call("Passenger · The session from before the reset (refused)", "GET", "/api/v1/user/info", LCP, expect=401,
     note="a new password signs the account out, whoever was holding the session")
r = call("Passenger · Sign in with the new password", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "lcp", "mobile": LC_P_M, "password": "Golang@12125"})
LCP = data(r, "sessionId")
call("Passenger · Give up riding", "DELETE", "/api/v1/passenger/delete", LCP,
     note="the only role this account held, so the account goes with it")
call("Driver · Give up driving", "DELETE", "/api/v1/driver/delete?pin=171717", LC)

section("LEAVING, DELETING AND HISTORY")
call("Owner switches driving off while running the service (refused)", "PATCH", "/api/v1/user/role/status", OWNER,
     {"role": "driver", "status": "inactive"}, expect=400,
     note="the owner holds the passenger role too, but a live service needs its owner able to drive it; disable the service first")
call("Owner leaves their own service (refused)", "DELETE", "/api/v1/pickdrop/leave", OWNER,
     expect=400, note="an owner disables the service instead")
call("Driver leaves while on a shift (refused)", "DELETE", "/api/v1/pickdrop/leave", DRV2,
     expect=400, note="they still drive active shifts")
call("Disable the service with active shifts (refused)", "DELETE", "/api/v1/pickdrop", OWNER,
     expect=400, note="delete the shifts first")
call("Passenger leaves the service", "DELETE", f"/api/v1/passenger/pickdrop/leave?service_id={S}", P2,
     note="they are taken off every shift of the service on the way out")
call("Leave without a service id (refused)", "DELETE", "/api/v1/passenger/pickdrop/leave", P1,
     expect=400, note="a passenger may hold more than one membership now, so which one is required")
r = call("Shift after a passenger left", "GET", f"/api/v1/shift/detail?shift_id={A}", OWNER)
check("The leaving passenger is off the shift", P2_ID not in ids_of(data(r, "passengers"), "passengerId"))
r = call("Passenger history (owner)", "GET", f"/api/v1/shift/passengers/history?page=1&passenger_id={P2_ID}", OWNER)
check("History keeps the stints of a passenger who left",
      any(x.get("removedAt") for x in (data(r, "history") or [])))
call("Delete today's shift", "DELETE", f"/api/v1/shift?shift_id={T}", OWNER,
     note="archived, deleted, and its driver and passengers are told")
r = call("Travel history after the shift was deleted", "GET", "/api/v1/passenger/shift/history?page=1", P1)
check("Travel history outlives the shift", T in ids_of(data(r, "trips"), "shiftId"))
call("Read a deleted shift (refused)", "GET", f"/api/v1/shift/detail?shift_id={T}", OWNER,
     expect=400, note="the shift is gone, its trips remain as history")
call("Delete the touching shift", "DELETE", f"/api/v1/shift?shift_id={C}", OWNER)
call("Delete the shift on the member's van", "DELETE", f"/api/v1/shift?shift_id={ENV['shift_v5']}", OWNER)
call("Delete the shift on the member's car", "DELETE", f"/api/v1/shift?shift_id={ENV['shift_v6']}", OWNER)
call("Vehicles only member takes a vehicle out", "DELETE", f"/api/v1/pickdrop/vehicle/offer?vehicle_id={V5}", DRV3)
call("Take the last vehicle of a vehicles only member out (refused)", "DELETE",
     f"/api/v1/pickdrop/vehicle/offer?vehicle_id={V6}", DRV3,
     expect=400, note="they belong through their vehicles, they leave the service instead")
call("Vehicles only member leaves the service", "DELETE", "/api/v1/pickdrop/leave", DRV3)
call("Driver leaves the service", "DELETE", "/api/v1/pickdrop/leave", DRV2)
call("Delete shift", "DELETE", f"/api/v1/shift?shift_id={A}", OWNER)
r = call("Shift history", "GET", "/api/v1/shift/history?page=1", OWNER)
check("Deleted shifts stay in the history", any(x["id"] == A and x.get("deletedAt") for x in (data(r, "shifts") or [])))
call("Trips of the service", "GET", "/api/v1/shift/occurrences?page=1", OWNER)
call("Owner takes a vehicle out", "DELETE", f"/api/v1/pickdrop/vehicle?vehicle_id={V3}", OWNER)
call("Delete the last advertisement", "DELETE", f"/api/v1/pickdrop/advertisement?advertisement_id={ENV['ad1']}", OWNER)
call("Disable the service", "DELETE", "/api/v1/pickdrop", OWNER)
call("My service after disabling", "GET", "/api/v1/pickdrop", OWNER)
r = call("Shift history after disabling the service", "GET", "/api/v1/shift/history?page=1", OWNER,
         note="the owner keeps reading the history of the service they last ran; pass service_id for an older one")
check("A disabled service's history is still readable", any(x["id"] == A for x in (data(r, "shifts") or [])))
r = call("My service lists the disabled one", "GET", "/api/v1/pickdrop", OWNER)
check("pastServices names the disabled service", S in [x["id"] for x in (data(r, "pastServices") or [])],
      json.dumps(data(r, "pastServices")))
call("Another driver reads its history by id (refused)", "GET", f"/api/v1/shift/history?page=1&service_id={S}", DRV2, expect=400)
call("Admin deletes a passenger", "DELETE", f"/api/v1/admin/passenger?passenger_id={P3_ID}", adm)
call("Passenger logout", "GET", "/api/v1/user/logout", P1)
call("Driver logout", "GET", "/api/v1/user/logout", OWNER)

print()
print("=" * 100)
ok = sum(1 for r in RESULTS if r["ok"])
checks_ok = sum(1 for c in CHECKS if c[1])
print(f"RESULT: {ok}/{len(RESULTS)} calls behaved as expected, {checks_ok}/{len(CHECKS)} checks held")
if FAILS:
    print(f"\n{len(FAILS)} UNEXPECTED:")
    for f in FAILS:
        print(f"  - {f[0]}: {f[1]} {f[2]} → got {f[3]}, expected {f[4]}")
        if f[5]:
            print(f"      {f[5]}")

out = os.path.join(WORK, "responses.json")
with open(out, "w") as f:
    json.dump({"results": RESULTS, "env": ENV}, f, indent=2)
print(f"\nrecorded {len(RESULTS)} calls → {out}")
sys.exit(1 if FAILS else 0)
