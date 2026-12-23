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


def open_link(label, link, lands_on, note=""):
    """Opens a share link the way a browser does, one hop and no further: the link points at
    the public site, the call goes to this server, and the redirect is what is recorded."""
    import http.client
    from urllib.parse import urlparse
    conn = http.client.HTTPConnection(urlparse(BASE).netloc, timeout=25)
    path = urlparse(link).path
    conn.request("GET", path)
    resp = conn.getresponse()
    resp.read()
    where = resp.getheader("Location") or ""
    ok = resp.status == 302 and lands_on in where
    RESULTS.append({"label": label, "method": "GET", "path": path, "request": None, "status": resp.status,
                    "response": {"redirectsTo": where}, "expected": 302, "ok": ok, "note": note, "headers": {}})
    print(f"{'OK ' if ok else '!! '}{resp.status:3} GET    {path[:58]:58} {label}")
    if not ok:
        FAILS.append((label, "GET", path, resp.status, 302, where))
        print(f"      expected a redirect to {lands_on}, got {where}")
    return where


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


def await_notification(token, title, shift_id, kind=None, headers=None, timeout=20):
    """Waits for a push to land in the account's notifications. They are stored by the
    worker a moment after the call that sent them, so this polls rather than reads once,
    and it is not recorded: it is a check, not a request the collection shows. kind is
    the type the push carries in its data, which is what the app opens it by."""
    deadline = time.time() + timeout
    while time.time() < deadline:
        req = urllib.request.Request(BASE + "/api/v1/user/notifications?page=1")
        req.add_header("Authorization", "Bearer " + token)
        for key, value in (headers or {}).items():
            req.add_header(key, value)
        try:
            with urllib.request.urlopen(req, timeout=10) as r:
                notes = (json.loads(r.read().decode()).get("data") or {}).get("notifications") or []
        except Exception:
            notes = []
        if any(n.get("title") == title and (shift_id is None or (n.get("data") or {}).get("shiftId") == shift_id)
               and (kind is None or (n.get("data") or {}).get("type") == kind) for n in notes):
            return True
        time.sleep(1)
    return False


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
call("Set pin", "POST", "/api/v1/driver/pin", ENV["owner"], {"pin": "121212"})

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
call("Second driver pin", "POST", "/api/v1/driver/pin", ENV["drv2"], {"pin": "131313"})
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
OWNER_DRIVER_ONLY = ENV["owner"]
r = call("Owner picks up the passenger role", "POST", "/api/v1/user/role", ENV["owner"],
         {"role": "passenger"},
         note="no second account and no second number, one more row in user_roles. A new sessionId comes back "
              "listing the new role, so the app carries on without signing in again")
check("Picking up a role hands back a new session", bool(data(r, "sessionId")), json.dumps(data(r)))
call("The session from before the new role cannot reach passenger routes (refused)", "GET", "/api/v1/passenger/pickdrop",
     OWNER_DRIVER_ONLY, expect=403, note="a token lists the roles held when it was issued")
call("The new session reaches passenger routes straight away", "GET", "/api/v1/passenger/pickdrop", data(r, "sessionId"))
ENV["owner"] = data(r, "sessionId") or ENV["owner"]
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
# every service is created with its first advertisement
ad_body = {"title": "Bahria to F-8 school run", "description": "Morning pick up in an AC van", "fare": 6000,
           "daysOfWeek": [1, 2, 3, 4, 5], "startTime": "06:30", "endTime": "08:30",
           "locations": [at(BAHRIA, "06:45"), at(DHA, "07:10"), at(ROOTS, "08:00")]}
r = call("Enable Pick & Drop", "POST", "/api/v1/pickdrop", OWNER,
         {"name": f"Islamabad School Run {SUF}", "description": "Morning and afternoon school runs",
          "vehicleIds": [V1], "advertisement": ad_body})
ENV["service"] = data(r, "serviceId")
S = ENV["service"]
call("Enable a second service (refused)", "POST", "/api/v1/pickdrop", OWNER,
     {"name": "Another service", "description": "", "vehicleIds": [], "advertisement": ad_body},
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
call("Advertisement with eleven places (refused)", "POST", "/api/v1/pickdrop/advertisement", OWNER,
     dict(ad_body, locations=[at(BAHRIA, f"06:{31 + i}") for i in range(11)]),
     expect=400, note="an advertisement carries up to ten places")
r = call("Advertisement created with the service", "GET", "/api/v1/pickdrop/advertisements", OWNER)
check("The service starts with exactly one advertisement", len(data(r, "advertisements")) == 1)
ENV["ad1"] = data(r, "advertisements")[0]["id"]
call("Enable a service without an advertisement (refused)", "POST", "/api/v1/pickdrop", DRV2,
     {"name": "No Ad Service", "description": "", "vehicleIds": []}, expect=400, note="every service needs its first advertisement")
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
     {"name": "Second Driver Service", "description": "", "vehicleIds": [], "advertisement": ad_body},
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
     expect=400, note="a route that never leaves one place is not a trip; a wait or return (A, B, B, A) is fine")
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

section("ANNOUNCEMENTS")
# the owner and the driver of a shift tell everybody on it something. It is pushed and
# kept, and shown with the shift, so a passenger who missed the push can still read it.
r = call("Owner makes an announcement", "POST", "/api/v1/shift/announcement", OWNER,
         {"shiftId": A, "message": "No service on Friday, the school is closed"},
         note="every passenger on the shift is told; the owner drives this one, so nobody else is")
ENV["announcement"] = data(r, "announcementId")
check("Both passengers of the shift are told", data(r, "recipients") == 2, f"recipients {data(r, 'recipients')}")
r = call("Driver makes an announcement", "POST", "/api/v1/shift/announcement", DRV2,
         {"shiftId": C, "message": "I will be five minutes late tomorrow"},
         note="the passengers of the shift are told, and so is the owner")
check("The passenger and the owner are told", data(r, "recipients") == 2, f"recipients {data(r, 'recipients')}")
call("A driver announces on a shift they do not drive (refused)", "POST", "/api/v1/shift/announcement", DRV2,
     {"shiftId": A, "message": "Hello"}, expect=400, note="only the owner of the service and the driver of the shift")
call("Announcement with no message (refused)", "POST", "/api/v1/shift/announcement", OWNER,
     {"shiftId": A, "message": "   "}, expect=400)
call("Announcement with markup (refused)", "POST", "/api/v1/shift/announcement", OWNER,
     {"shiftId": A, "message": "<b>Hello</b>"}, expect=400, note="names, titles, notes, places and messages never carry < or >")
r = call("Shift detail carries its announcements", "GET", f"/api/v1/shift/detail?shift_id={A}", OWNER,
         note="the newest page of announcements, the rest are paged through the announcements list")
newest = (data(r, "announcements") or [{}])[0]
check("The shift's announcement is on its detail, with who made it",
      newest.get("authorRole") == "owner" and newest.get("message", "").startswith("No service") and newest.get("authorName"),
      json.dumps(newest)[:120])
r = call("Passenger shift detail carries its announcements", "GET", f"/api/v1/passenger/shift/detail?shift_id={A}", P1)
check("A passenger reads the announcement on the shift", ENV["announcement"] in ids_of(data(r, "announcements"), "id"))
r = call("Passenger reads the shift's announcements", "GET", f"/api/v1/passenger/shift/announcements?shift_id={C}&page=1", P1)
check("The driver's announcement is there, said by the driver",
      [x.get("authorRole") for x in (data(r, "announcements") or [])] == ["driver"], json.dumps(data(r))[:160])
call("Announcements of a shift you are not on (refused)", "GET", f"/api/v1/passenger/shift/announcements?shift_id={A}&page=1", P3,
     expect=400, note="only the passengers of a shift read its announcements")
call("Driver reads the announcements of the shift they drive", "GET", f"/api/v1/shift/announcements?shift_id={C}&page=1", DRV2)
call("Announcements of a shift you do not run (refused)", "GET", f"/api/v1/shift/announcements?shift_id={A}&page=1", DRV2,
     expect=400, note="the owner, the driver and the owner of the vehicle read them")
check("The passengers' phones got the owner's announcement", await_notification(P1, "Shift Announcement", A, "shift_announcement"))
check("The owner's phone got the driver's announcement", await_notification(OWNER, "Shift Announcement", C, "shift_announcement"))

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
call("Second owner pin", "POST", "/api/v1/driver/pin", OWNER2, {"pin": "151515"})
r = call("Register second service's vehicle", "POST", "/api/v1/vehicle/register", OWNER2,
         {"vehicleNumber": f"PD2-{SUF}A", "vehicleInfo": "Civic", "numberOfSeats": 4,
          "hasAC": True, "hasHeating": False, "pin": "151515"})
V_S2 = data(r, "vehicleId")
call("Enable a service with another live service's name (refused)", "POST", "/api/v1/pickdrop", OWNER2,
     {"name": f"  islamabad   SCHOOL run {SUF} ", "description": "", "vehicleIds": [V_S2], "advertisement": ad_body},
     expect=400, note="names are compared ignoring case and spacing, passengers choose a service by its name")
r = call("Enable a second, unrelated Pick & Drop service", "POST", "/api/v1/pickdrop", OWNER2,
         {"name": f"Bahria Evening Run {SUF}", "description": "", "vehicleIds": [V_S2], "advertisement": ad_body})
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

# a parent pays a sub account's fee: the payment is the sub account's, the parent is
# who wrote it down
r = call("Waqar's fee paid by his parent", "POST", "/api/v1/passenger/pickdrop/fee/payment", PARENT,
         {"serviceId": S, "month": NOW.strftime("%Y-%m"), "amount": 3500, "note": "Waqar, paid in cash to the driver"},
         headers={SUB: WAQAR}, note="sent with the X-Sub-Account header, the payment belongs to the sub account")
WAQAR_PAYMENT = data(r, "paymentId")
r = call("Waqar's fees", "GET", f"/api/v1/passenger/pickdrop/fees?service_id={S}&page=1", PARENT, headers={SUB: WAQAR})
first = ((data(r, "months") or [{}])[0].get("payments") or [{}])[0]
check("The payment is Waqar's and was written down by his parent",
      data(r, "passengerName") == "Waqar Ahmed" and first.get("recorderName") == "Pari Parent"
      and first.get("recordedBy") == "passenger", json.dumps(first))
r = call("The parent's own fees do not include Waqar's", "GET", f"/api/v1/passenger/pickdrop/fees?service_id={S}&page=1", PARENT)
check("The parent has paid nothing herself", data(r, "summary", "paidAmount") == 0, json.dumps(data(r, "summary")))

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

section("FEES AND DRIVER PAYMENTS")
# Money changes hands outside the app; the app only keeps track of it. The owner sets
# each passenger's monthly fee, a passenger says what they paid toward a month (in parts
# if they like, and never changed afterwards), the owner confirms or disputes it, writes
# down cash handed to them and reminds whoever still owes. The owner also writes down
# what they paid each driver, and the driver says whether it reached them.
def month_shift(months):
    y, m = NOW.year, NOW.month - 1 + months
    return f"{y + m // 12:04d}-{m % 12 + 1:02d}"


THIS_MONTH, PREV_MONTH, NEXT_MONTH, FAR_MONTH = month_shift(0), month_shift(-1), month_shift(1), month_shift(2)
AN_HOUR_AGO = (pkt_now() - timedelta(hours=1)).strftime("%Y-%m-%d %H:%M")
TOMORROW_AT = (pkt_now() + timedelta(days=1)).strftime("%Y-%m-%d %H:%M")


def roster_row(r, passenger_id):
    return next((x for x in (data(r, "passengers") or []) if x.get("passengerId") == passenger_id), {})


r = call("Owner's month before any fee is set", "GET", f"/api/v1/pickdrop/fees?month={THIS_MONTH}&page=1", OWNER,
         note="a month with no fee set and nothing paid is no_fee, never pending: nothing is owed")
check("A passenger with no fee set is no_fee and owes nothing",
      roster_row(r, P1_ID).get("status") == "no_fee" and roster_row(r, P1_ID).get("outstanding") == 0,
      json.dumps(roster_row(r, P1_ID)))
check("The summary counts the passengers with no fee", (data(r, "summary", "noFee") or 0) >= 2, json.dumps(data(r, "summary")))
r = call("Owner lists passengers with no fee set", "GET", f"/api/v1/pickdrop/fees?month={THIS_MONTH}&status=no_fee&page=1", OWNER)
check("Both unpriced passengers are listed", bool(roster_row(r, P1_ID)) and bool(roster_row(r, P2_ID)))
r = call("Owner lists who still owes before any fee", "GET", f"/api/v1/pickdrop/fees?month={THIS_MONTH}&status=pending&page=1", OWNER)
check("Nobody is pending while no fee is set", not roster_row(r, P1_ID) and not roster_row(r, P2_ID))
r = call("Passenger's fees before any fee is set", "GET", f"/api/v1/passenger/pickdrop/fees?service_id={S}&page=1", P1)
check("The passenger's month says no_fee and counts as nothing pending",
      ((data(r, "months") or [{}])[0].get("status") == "no_fee") and data(r, "summary", "pendingMonths") == 0,
      json.dumps(data(r)))

r = call("Set monthly fees", "PUT", "/api/v1/pickdrop/fees", OWNER,
         {"fromMonth": THIS_MONTH, "fees": [{"passengerId": P1_ID, "amount": 5000}, {"passengerId": P2_ID, "amount": 4000}]},
         note="in force from fromMonth until the fee is set again from a later month")
check("Both fees were set", data(r, "updated") == 2, json.dumps(data(r)))
r = call("Set a fee for somebody who never joined (refused)", "PUT", "/api/v1/pickdrop/fees", OWNER,
         {"fees": [{"passengerId": P3_ID, "amount": 5000}]}, expect=400,
         note="Sana was turned away, she has never been a passenger of this service")
check("The refusal names the passenger", "Sana" in str(r.get("message")), str(r.get("message")))
call("Set a fee twice in one call (refused)", "PUT", "/api/v1/pickdrop/fees", OWNER,
     {"fees": [{"passengerId": P1_ID, "amount": 5000}, {"passengerId": P1_ID, "amount": 6000}]}, expect=400)
call("A member driver sets fees (refused)", "PUT", "/api/v1/pickdrop/fees", DRV2,
     {"fees": [{"passengerId": P1_ID, "amount": 1}]}, expect=400, note="only the owner of the service")

r = call("Passenger pays part of the month", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
         {"serviceId": S, "month": THIS_MONTH, "amount": 3000, "paidAt": AN_HOUR_AGO,
          "note": "Bank transfer, reference 4471"},
         note="paid outside the app; it is claimed until the owner confirms it, and can never be changed")
FEE_PAY1 = data(r, "paymentId")
check("Owner hears the passenger paid", await_notification(OWNER, "Fee Paid", None, kind="pickdrop_fee"))
r = call("Passenger pays the rest", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
         {"serviceId": S, "month": THIS_MONTH, "amount": 2000},
         note="paying in parts is one payment per part, paidAt is now when left out")
FEE_PAY2 = data(r, "paymentId")
# a payment still waiting on the owner can be taken back; it then counts nowhere, which
# the month's list below proves by still showing just the two parts
r = call("Passenger reports a payment by mistake", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
         {"serviceId": S, "month": THIS_MONTH, "amount": 700, "note": "Wrong amount"})
FEE_PAY_MISTAKE = data(r, "paymentId")
call("Passenger withdraws the payment", "DELETE", f"/api/v1/passenger/pickdrop/fee/payment?payment_id={FEE_PAY_MISTAKE}", P1,
     note="until the owner confirms it; the owner is told and it no longer counts anywhere")
check("Owner hears the payment was withdrawn", await_notification(OWNER, "Fee Payment Withdrawn", None, kind="pickdrop_fee"))
call("Withdraw a payment twice (refused)", "DELETE", f"/api/v1/passenger/pickdrop/fee/payment?payment_id={FEE_PAY_MISTAKE}", P1,
     expect=400)
call("Withdraw somebody else's payment (refused)", "DELETE", f"/api/v1/passenger/pickdrop/fee/payment?payment_id={FEE_PAY1}", P2,
     expect=400, note="only the passenger the payment is for")
call("Withdraw a payment with no id (refused)", "DELETE", "/api/v1/passenger/pickdrop/fee/payment", P1, expect=400)
r = call("Pay for a month before joining (refused)", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
         {"serviceId": S, "month": PREV_MONTH, "amount": 5000}, expect=400,
         note="a fee is owed only for months the passenger belonged to the service")
check("The refusal names the month", "was not a passenger" in str(r.get("message")), str(r.get("message")))
call("Pay ahead for next month", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
     {"serviceId": S, "month": NEXT_MONTH, "amount": 5000, "note": "Paying November early"},
     note="a current member can pay one month ahead")
call("Pay two months ahead (refused)", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
     {"serviceId": S, "month": FAR_MONTH, "amount": 5000}, expect=400)
call("Pay with a date in the future (refused)", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
     {"serviceId": S, "month": THIS_MONTH, "amount": 100, "paidAt": TOMORROW_AT}, expect=400)
call("A note over 200 characters (refused)", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
     {"serviceId": S, "month": THIS_MONTH, "amount": 100, "note": "x" * 201}, expect=400)
call("Pay nothing (refused)", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
     {"serviceId": S, "month": THIS_MONTH, "amount": 0}, expect=400, note="whole rupees, at least 1")
call("Pay a month written the wrong way (refused)", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
     {"serviceId": S, "month": "10-2026", "amount": 100}, expect=400, note="months are YYYY-MM")
call("Pay a service never joined (refused)", "POST", "/api/v1/passenger/pickdrop/fee/payment", P3,
     {"serviceId": S, "month": THIS_MONTH, "amount": 100}, expect=400)
call("Pay a service that has closed since (refused)", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
     {"serviceId": S2, "month": THIS_MONTH, "amount": 2500}, expect=400,
     note="Ayesha belonged to S2 this month, but its owner has disabled it")

# a third service Ayesha also joins, to show fees are kept per service and that one
# owner never reaches another's payments
OWNER3_M = "+92343" + SUF + "1"
r = call("Register a third owner driver", "POST", "/api/v1/user/register/driver", OPEN_TOKEN,
         {"deviceId": "flow5", "mobile": OWNER3_M, "name": "Third Owner", "password": "Golang@12122", "gender": "male"})
call("Verify third owner otp", "POST", "/api/v1/otp/verify", OPEN_TOKEN,
     {"mobile": OWNER3_M, "otp": data(r, "tempOTP"), "operation": "ACTIVATE_ROLE_DRIVER"})
r = call("Login third owner", "POST", "/api/v1/user/login", OPEN_TOKEN,
         {"deviceId": "flow5", "mobile": OWNER3_M, "password": "Golang@12122"})
OWNER3 = data(r, "sessionId")
r = call("Enable a third Pick & Drop service", "POST", "/api/v1/pickdrop", OWNER3,
         {"name": f"G-11 Office Run {SUF}", "description": "", "vehicleIds": [], "advertisement": ad_body})
S3 = data(r, "serviceId")
call("Ayesha joins the third service", "POST", "/api/v1/passenger/pickdrop/request", P1, {"serviceId": S3})
r = call("Third owner's passenger requests", "GET", "/api/v1/pickdrop/requests?type=passenger&page=1", OWNER3)
call("Third owner approves Ayesha", "PATCH", "/api/v1/pickdrop/requests", OWNER3,
     {"decisions": [{"type": "passenger", "requestId": r2, "action": "approve"}
                    for r2 in ids_of(data(r, "requests"), "requestId")]})
call("Pay the other service the passenger belongs to", "POST", "/api/v1/passenger/pickdrop/fee/payment", P1,
     {"serviceId": S3, "month": THIS_MONTH, "amount": 2500}, note="fees are kept per service")
r = call("Third owner's list of the month", "GET", "/api/v1/pickdrop/fees?page=1", OWNER3,
         note="the month defaults to this one")
check("The third service sees only what was paid to it",
      roster_row(r, P1_ID).get("paid") == 2500 and data(r, "month") == THIS_MONTH, json.dumps(roster_row(r, P1_ID)))

r = call("Owner's list of the month", "GET", f"/api/v1/pickdrop/fees?month={THIS_MONTH}&page=1", OWNER,
         note="everybody who belonged to the service at any point of the month, with what they paid")
ayesha, bilal, waqar = roster_row(r, P1_ID), roster_row(r, P2_ID), roster_row(r, WAQAR)
check("Ayesha paid her 5000 in two parts, still unconfirmed",
      ayesha.get("status") == "paid" and ayesha.get("paid") == 5000 and ayesha.get("unconfirmed") == 5000
      and len(ayesha.get("payments") or []) == 2 and ayesha.get("awaitingConfirmation") == 2, json.dumps(ayesha))
check("The other service's payment is not counted here", ayesha.get("paid") == 5000)
check("Bilal still owes all of his 4000", bilal.get("status") == "pending" and bilal.get("outstanding") == 4000,
      json.dumps(bilal))
check("Waqar is listed under his own name though he has been deleted since",
      waqar.get("passengerName") == "Waqar Ahmed" and waqar.get("isDeleted") is True and waqar.get("paid") == 3500,
      json.dumps(waqar))
check("The summary counts the whole month", (data(r, "summary", "paid") or 0) >= 2 and data(r, "summary", "unconfirmed") >= 2,
      json.dumps(data(r, "summary")))
r = call("Owner lists who still owes", "GET", f"/api/v1/pickdrop/fees?month={THIS_MONTH}&status=pending&page=1", OWNER)
check("Bilal owes, Ayesha does not", roster_row(r, P2_ID) and not roster_row(r, P1_ID))
r = call("Owner lists claims waiting on them", "GET", f"/api/v1/pickdrop/fees?month={THIS_MONTH}&status=unconfirmed&page=1", OWNER)
check("Ayesha's claims wait on the owner", bool(roster_row(r, P1_ID)) and not roster_row(r, P2_ID))
r = call("Owner looks a passenger up by name", "GET", f"/api/v1/pickdrop/fees?month={THIS_MONTH}&search=ayes&page=1", OWNER)
check("Only Ayesha comes back", [x["passengerId"] for x in (data(r, "passengers") or [])] == [P1_ID],
      json.dumps(ids_of(data(r, "passengers"), "passengerName")))
call("Unknown standing (refused)", "GET", f"/api/v1/pickdrop/fees?month={THIS_MONTH}&status=late", OWNER, expect=400)
call("A member driver reads the owner's fees (refused)", "GET", "/api/v1/pickdrop/fees", DRV2, expect=400)

r = call("Owner confirms one payment and disputes the other", "PATCH", "/api/v1/pickdrop/fee/payments", OWNER,
         {"decisions": [{"paymentId": FEE_PAY1, "action": "confirm"},
                        {"paymentId": FEE_PAY2, "action": "dispute", "note": "Not in my account yet"}]})
check("Both decisions applied", len(data(r, "applied") or []) == 2, json.dumps(data(r)))
check("Passenger hears the dispute", await_notification(P1, "Fee Not Received", None, kind="pickdrop_fee"))
r = call("Dispute a confirmed payment (skipped)", "PATCH", "/api/v1/pickdrop/fee/payments", OWNER,
         {"decisions": [{"paymentId": FEE_PAY1, "action": "dispute"}]}, note="a confirmed payment is final")
check("It comes back skipped, saying it is confirmed",
      "confirmed" in str((data(r, "skipped") or [{}])[0].get("reason")), json.dumps(data(r, "skipped")))
call("Withdraw a confirmed payment (refused)", "DELETE", f"/api/v1/passenger/pickdrop/fee/payment?payment_id={FEE_PAY1}", P1,
     expect=400, note="a confirmed payment is final")
r = call("Confirm a withdrawn payment (skipped)", "PATCH", "/api/v1/pickdrop/fee/payments", OWNER,
         {"decisions": [{"paymentId": FEE_PAY_MISTAKE, "action": "confirm"}]}, note="the passenger took it back")
check("It comes back skipped, saying it was withdrawn",
      "withdrawn" in str((data(r, "skipped") or [{}])[0].get("reason")), json.dumps(data(r, "skipped")))
r = call("Owner's list after the dispute", "GET", f"/api/v1/pickdrop/fees?month={THIS_MONTH}&search=ayes&page=1", OWNER)
check("A disputed part no longer counts as paid",
      roster_row(r, P1_ID).get("status") == "partial" and roster_row(r, P1_ID).get("disputed") == 2000,
      json.dumps(roster_row(r, P1_ID)))
r = call("Confirm a disputed payment once the money turns up", "PATCH", "/api/v1/pickdrop/fee/payments", OWNER,
         {"decisions": [{"paymentId": FEE_PAY2, "action": "confirm", "note": "Arrived late, thanks"}]})
check("It applied", len(data(r, "applied") or []) == 1, json.dumps(data(r)))
# once the owner has answered a claim it can no longer be taken back, even a disputed
# one that could still be confirmed later
r = call("Bilal reports a payment", "POST", "/api/v1/passenger/pickdrop/fee/payment", P2,
         {"serviceId": S, "month": THIS_MONTH, "amount": 999, "paidAt": AN_HOUR_AGO})
BILAL_PAY = data(r, "paymentId")
r = call("Owner disputes Bilal's payment", "PATCH", "/api/v1/pickdrop/fee/payments", OWNER,
         {"decisions": [{"paymentId": BILAL_PAY, "action": "dispute", "note": "Nothing came"}]})
check("The dispute applied", len(data(r, "applied") or []) == 1, json.dumps(data(r)))
r = call("Withdraw a disputed payment (refused)", "DELETE", f"/api/v1/passenger/pickdrop/fee/payment?payment_id={BILAL_PAY}", P2,
         expect=400, note="the owner has answered it")
check("The refusal says it is disputed", "disputed" in str(r.get("message")), str(r.get("message")))
r = call("Decide another service's payment (skipped)", "PATCH", "/api/v1/pickdrop/fee/payments", OWNER3,
         {"decisions": [{"paymentId": FEE_PAY1, "action": "confirm"}]}, note="an owner only sees their own service's payments")
check("Another owner cannot touch it",
      "not found" in str((data(r, "skipped") or [{}])[0].get("reason")), json.dumps(data(r, "skipped")))
call("An owner whose service has closed decides payments (refused)", "PATCH", "/api/v1/pickdrop/fee/payments", OWNER2,
     {"decisions": [{"paymentId": FEE_PAY1, "action": "confirm"}]}, expect=400)

r = call("Passenger's fees", "GET", f"/api/v1/passenger/pickdrop/fees?service_id={S}&page=1", P1,
         note="every month they belonged to the service and every month paid toward, newest first")
months = {m["month"]: m for m in (data(r, "months") or [])}
check("This month is paid and confirmed",
      months.get(THIS_MONTH, {}).get("status") == "paid" and months.get(THIS_MONTH, {}).get("confirmed") == 5000,
      json.dumps(months.get(THIS_MONTH)))
check("Next month is paid ahead", months.get(NEXT_MONTH, {}).get("paid") == 5000, json.dumps(months.get(NEXT_MONTH)))
check("The dispute and the confirmation both left their note",
      [p.get("decisionNote") for p in months.get(THIS_MONTH, {}).get("payments", [])] == ["", "Arrived late, thanks"],
      json.dumps(months.get(THIS_MONTH, {}).get("payments")))
call("Fees of a service never joined (refused)", "GET", f"/api/v1/passenger/pickdrop/fees?service_id={S}", P3, expect=400)

r = call("Owner records cash handed to them", "POST", "/api/v1/pickdrop/fee/payment", OWNER,
         {"passengerId": P2_ID, "month": THIS_MONTH, "amount": 1500, "note": "Cash at pickup"},
         note="the owner saw the money, so it is confirmed from the start")
OWNER_FEE_PAY = data(r, "paymentId")
check("Bilal hears it was recorded", await_notification(P2, "Fee Recorded", None, kind="pickdrop_fee"))
call("Owner records for somebody who never joined (refused)", "POST", "/api/v1/pickdrop/fee/payment", OWNER,
     {"passengerId": P3_ID, "month": THIS_MONTH, "amount": 1500}, expect=400)
r = call("Owner reads one passenger's months", "GET", f"/api/v1/pickdrop/fees/passenger?passenger_id={P2_ID}&page=1", OWNER)
bilal_month = (data(r, "months") or [{}])[0]
check("Bilal paid part, written down by the owner, and his disputed claim stays listed",
      bilal_month.get("status") == "partial" and bilal_month.get("outstanding") == 2500
      and bilal_month.get("disputed") == 999
      and sorted(p.get("recordedBy") for p in bilal_month.get("payments") or []) == ["owner", "passenger"],
      json.dumps(bilal_month))

r = call("Remind who still owes", "POST", "/api/v1/pickdrop/fees/remind", OWNER, {"month": THIS_MONTH},
         note="pushes every passenger still owing all or part of the month, at most once a day")
check("Somebody was reminded", (data(r, "reminded") or 0) >= 1, json.dumps(data(r)))
check("Bilal hears what he still owes", await_notification(P2, "Fee Reminder", None, kind="pickdrop_fee"))
call("Remind again straight away (refused)", "POST", "/api/v1/pickdrop/fees/remind", OWNER, {"month": THIS_MONTH},
     expect=400, note="once a day per month")
call("Remind about next month (refused)", "POST", "/api/v1/pickdrop/fees/remind", OWNER, {"month": NEXT_MONTH},
     expect=400, note="a month still to come is not owed yet")

r = call("Change a fee from next month", "PUT", "/api/v1/pickdrop/fees", OWNER,
         {"fromMonth": NEXT_MONTH, "fees": [{"passengerId": P1_ID, "amount": 6000}]})
r = call("Passenger's fees after the change", "GET", f"/api/v1/passenger/pickdrop/fees?service_id={S}&page=1", P1)
months = {m["month"]: m for m in (data(r, "months") or [])}
check("The new fee applies from next month and this month keeps the old one",
      months.get(NEXT_MONTH, {}).get("fee") == 6000 and months.get(THIS_MONTH, {}).get("fee") == 5000
      and months.get(NEXT_MONTH, {}).get("status") == "partial", json.dumps({k: v.get("fee") for k, v in months.items()}))

# what the owner pays drivers, not tied to a month
r = call("Owner pays a driver", "POST", "/api/v1/pickdrop/driver/payment", OWNER,
         {"driverId": DRV2_ID, "amount": 25000, "paidAt": AN_HOUR_AGO, "note": "October salary"})
DRIVER_PAY1 = data(r, "paymentId")
check("The driver hears about it", await_notification(DRV2, "Payment Recorded", None, kind="pickdrop_driver_payment"))
r = call("Owner pays an advance", "POST", "/api/v1/pickdrop/driver/payment", OWNER,
         {"driverId": DRV2_ID, "amount": 5000, "note": "Advance for fuel"})
DRIVER_PAY2 = data(r, "paymentId")
call("Owner pays themselves (refused)", "POST", "/api/v1/pickdrop/driver/payment", OWNER,
     {"driverId": OWNER_ID, "amount": 5000}, expect=400)
call("Owner pays a driver who never drove for them (refused)", "POST", "/api/v1/pickdrop/driver/payment", OWNER,
     {"driverId": OWNER2_ID, "amount": 5000}, expect=400, note="the second owner runs a different service")
call("A member driver records a driver payment (refused)", "POST", "/api/v1/pickdrop/driver/payment", DRV2,
     {"driverId": DRV2_ID, "amount": 5000}, expect=400)
call("A passenger records a driver payment (refused)", "POST", "/api/v1/pickdrop/driver/payment", P1,
     {"driverId": DRV2_ID, "amount": 5000}, expect=403)
r = call("Owner's driver payments", "GET", "/api/v1/pickdrop/driver/payments?page=1", OWNER)
check("Both payments, 30000 in all, not yet acknowledged",
      data(r, "summary", "totalAmount") == 30000 and data(r, "summary", "pendingAmount") == 30000,
      json.dumps(data(r, "summary")))
# a payment the driver has not said reached them can be taken back; it then counts
# nowhere, which the driver's list below proves by still showing just the two
r = call("Owner records a payment by mistake", "POST", "/api/v1/pickdrop/driver/payment", OWNER,
         {"driverId": DRV2_ID, "amount": 1234, "note": "Wrong driver"})
DRIVER_PAY_MISTAKE = data(r, "paymentId")
call("Owner withdraws the payment", "DELETE", f"/api/v1/pickdrop/driver/payment?payment_id={DRIVER_PAY_MISTAKE}", OWNER,
     note="until the driver says it reached them; the driver is told and it no longer counts anywhere")
check("The driver hears it was withdrawn", await_notification(DRV2, "Payment Withdrawn", None, kind="pickdrop_driver_payment"))
call("Withdraw a driver payment twice (refused)", "DELETE",
     f"/api/v1/pickdrop/driver/payment?payment_id={DRIVER_PAY_MISTAKE}", OWNER, expect=400)
call("Acknowledge a withdrawn payment (refused)", "PATCH", "/api/v1/pickdrop/payment/acknowledge", DRV2,
     {"paymentId": DRIVER_PAY_MISTAKE, "acknowledgement": "received"}, expect=400, note="the owner took it back")
call("Another owner withdraws the payment (refused)", "DELETE",
     f"/api/v1/pickdrop/driver/payment?payment_id={DRIVER_PAY1}", OWNER3, expect=400,
     note="only the owner who recorded it")
call("The driver withdraws the payment (refused)", "DELETE",
     f"/api/v1/pickdrop/driver/payment?payment_id={DRIVER_PAY1}", DRV2, expect=400, note="only the owner who recorded it")

r = call("Driver's payments", "GET", "/api/v1/pickdrop/payments/mine?page=1", DRV2,
         note="every payment the driver was given, by every owner, newest first")
check("The driver sees both, with the service's name",
      len(data(r, "payments") or []) == 2 and all(p.get("serviceName") for p in data(r, "payments") or []),
      json.dumps(data(r, "summary")))
call("Driver says the payment arrived", "PATCH", "/api/v1/pickdrop/payment/acknowledge", DRV2,
     {"paymentId": DRIVER_PAY1, "acknowledgement": "received", "note": "Got it, thanks"})
check("The owner hears it arrived", await_notification(OWNER, "Payment Received", None, kind="pickdrop_driver_payment"))
call("Driver says the advance never came", "PATCH", "/api/v1/pickdrop/payment/acknowledge", DRV2,
     {"paymentId": DRIVER_PAY2, "acknowledgement": "not_received", "note": "Nothing in my account"})
check("The owner hears it did not", await_notification(OWNER, "Payment Not Received", None, kind="pickdrop_driver_payment"))
call("Say received twice (refused)", "PATCH", "/api/v1/pickdrop/payment/acknowledge", DRV2,
     {"paymentId": DRIVER_PAY1, "acknowledgement": "received"}, expect=400, note="received is final")
call("Say not received twice (refused)", "PATCH", "/api/v1/pickdrop/payment/acknowledge", DRV2,
     {"paymentId": DRIVER_PAY2, "acknowledgement": "not_received"}, expect=400)
r = call("Owner's driver payments not received", "GET", "/api/v1/pickdrop/driver/payments?status=not_received&page=1", OWNER)
check("The advance is listed as not received", ids_of(data(r, "payments"), "paymentId") == [DRIVER_PAY2],
      json.dumps(data(r, "summary")))
call("Withdraw a payment the driver received (refused)", "DELETE",
     f"/api/v1/pickdrop/driver/payment?payment_id={DRIVER_PAY1}", OWNER, expect=400, note="received is final")
call("The advance turns up after all", "PATCH", "/api/v1/pickdrop/payment/acknowledge", DRV2,
     {"paymentId": DRIVER_PAY2, "acknowledgement": "received"}, note="not received can still turn into received")
# once the driver has answered a payment it can no longer be taken back, even one
# marked not received that could still turn into received
r = call("Owner records a bonus", "POST", "/api/v1/pickdrop/driver/payment", OWNER,
         {"driverId": DRV2_ID, "amount": 2000, "paidAt": AN_HOUR_AGO, "note": "Eid bonus"})
DRIVER_PAY_BONUS = data(r, "paymentId")
call("Driver says the bonus never came", "PATCH", "/api/v1/pickdrop/payment/acknowledge", DRV2,
     {"paymentId": DRIVER_PAY_BONUS, "acknowledgement": "not_received"})
r = call("Withdraw a payment the driver marked not received (refused)", "DELETE",
         f"/api/v1/pickdrop/driver/payment?payment_id={DRIVER_PAY_BONUS}", OWNER, expect=400, note="the driver has answered it")
check("The refusal says it was marked not received", "not received" in str(r.get("message")), str(r.get("message")))
r = call("Driver's payments after the withdrawals", "GET", "/api/v1/pickdrop/payments/mine?page=1", DRV2)
check("The withdrawn payment is gone, the answered ones stay",
      len(data(r, "payments") or []) == 3 and data(r, "summary", "totalAmount") == 32000
      and data(r, "summary", "notReceivedAmount") == 2000
      and DRIVER_PAY_MISTAKE not in ids_of(data(r, "payments"), "paymentId"), json.dumps(data(r, "summary")))
call("Acknowledge somebody else's payment (refused)", "PATCH", "/api/v1/pickdrop/payment/acknowledge", OWNER,
     {"paymentId": DRIVER_PAY1, "acknowledgement": "received"}, expect=400, note="only the driver who was paid")
call("Unknown acknowledgement (refused)", "PATCH", "/api/v1/pickdrop/payment/acknowledge", DRV2,
     {"paymentId": DRIVER_PAY1, "acknowledgement": "maybe"}, expect=400)
r = call("Owner's payments to one driver over some days", "GET",
         f"/api/v1/pickdrop/driver/payments?driver_id={DRV2_ID}&status=received&start_date={TODAY}&end_date={TODAY}&page=1",
         OWNER)
check("Both received, 30000",
      data(r, "summary", "receivedAmount") == 30000 and data(r, "summary", "payments") == 2, json.dumps(data(r, "summary")))
call("Dates the wrong way round (refused)", "GET",
     f"/api/v1/pickdrop/driver/payments?start_date={D1}&end_date={TODAY}", OWNER, expect=400)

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
r = call("A coming trip with its attendance (owner)", "GET", f"/api/v1/shift/trip?shift_id={A}&date={D1}", OWNER,
         note="every stop with who travels from it, an absence included, before the trip runs")
marks = {x["passengerId"]: x["status"] for stop in (data(r, "stops") or []) for x in stop.get("passengers", [])}
check("Owner sees the absence", marks.get(P1_ID) == "absent" and marks.get(P2_ID) == "present", json.dumps(marks))
r = call("A coming trip with its attendance (other passenger)", "GET", f"/api/v1/passenger/shift/trip?shift_id={A}&date={D1}", P2,
         note="the other passengers by name and whether they travel, never their numbers")
check("Other passengers see who is absent", any(x["passengerId"] == P1_ID and x["status"] == "absent"
                                                for stop in (data(r, "stops") or []) for x in stop.get("passengers", [])))
r = call("Trips of a shift", "GET", f"/api/v1/shift/service/trips?shift_id={A}&page=1", OWNER)
check("The trip counts the absence", any(x["date"] == D1 and x["absentCount"] == 1 for x in (data(r, "trips") or [])))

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
call("Vehicle owner pin", "POST", "/api/v1/driver/pin", DRV3, {"pin": "141414"})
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
# a request still waiting can always be taken back: withdrawing the one vehicle a
# vehicles only request brought withdraws the request with it
r = call("Join with vehicles only, one vehicle", "POST", "/api/v1/pickdrop/request", DRV3,
         {"serviceId": S, "joinType": "vehicles", "vehicleIds": [V5]})
first_request = data(r, "requestId")
r = call("Withdraw the only vehicle of a waiting vehicles only request", "DELETE",
         f"/api/v1/pickdrop/vehicle/offer?vehicle_id={V5}", DRV3,
         note="the request means nothing without a vehicle, so it is withdrawn with it")
check("The response says the request went too", data(r, "requestWithdrawn") is True, json.dumps(r))
check("The owner hears the request was withdrawn",
      await_notification(OWNER, "Pick & Drop Update", None, kind="pickdrop_update"))
r = call("Vehicle owner's service after withdrawing", "GET", "/api/v1/pickdrop", DRV3)
check("They no longer belong to or wait on any service",
      data(r, "role") == "none" and not data(r, "membership"), json.dumps(data(r)))
r = call("Driver requests after the withdrawal", "GET", "/api/v1/pickdrop/requests?type=driver&page=1", OWNER)
check("The withdrawn request is no longer waiting on the owner",
      first_request not in ids_of(data(r, "requests"), "requestId"))
r = call("Approve a withdrawn request (skipped)", "PATCH", "/api/v1/pickdrop/requests", OWNER,
         {"decisions": [{"type": "driver", "requestId": first_request, "action": "approve"}]})
check("It comes back skipped, saying it was withdrawn",
      "withdrawn" in str((data(r, "skipped") or [{}])[0].get("reason")), json.dumps(data(r, "skipped")))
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
     {"name": "Own service", "description": "", "vehicleIds": [], "advertisement": ad_body}, expect=400, note="they already belong to a service")
call("Vehicle owner's ride on top of their vehicle's shift (refused)", "POST", "/api/v1/ride/create", DRV3,
     {"startDatetime": f"{D1} 10:05:00", "estimatedEndDatetime": f"{D1} 10:20:00", "numberOfSeats": 2,
      "startLocation": "Location A", "endLocation": "Location B", "routePoints": ["LocationA1"], "fare": 20.5,
      "routeDetails": "Clashes with the shift", "vehicleId": V5, "makeTemplate": False, "isRecurring": False,
      "frequency": 1, "period": 1, "daysOfWeek": [1]},
     expect=400, note="the vehicle is on a shift trip at that hour")

section("TRIP TRACKING AND TRAVEL HISTORY")
# A trip is one day of a shift. Its driver starts it, from an hour before its start time,
# marks each stop reached in the order of the route, and the last stop completes it. The
# passengers of a stop hear the driver is there, the next stop's that they are next, and
# the owner hears the trip start and finish. A second trip today, driven right after by
# the same driver, has a stop nobody travels from, which the driver may go past.
T2_AT = max(pkt_now() + timedelta(minutes=2), T_START_AT + timedelta(minutes=2))
T2_TIMES = [(T2_AT + timedelta(minutes=m)).strftime("%H:%M") for m in (0, 1, 2, 4)]
if (T2_AT + timedelta(minutes=4)).date() != TODAY:
    print("!! too close to midnight PKT for today's second trip, rerun after 00:00")
r = call("Create today's second shift", "POST", "/api/v1/shift", OWNER,
         variant(driverId=DRV2_ID, vehicleId=V2, daysOfWeek=[DOW_TODAY], startDate=day(0), endDate=day(0),
                 locations=[at(BLUE, T2_TIMES[0]), at(G11, T2_TIMES[1]), at(MARKAZ, T2_TIMES[2]), at(ROOTS, T2_TIMES[3])],
                 passengers=[{"passengerId": P2_ID, "locationSequence": 1}, {"passengerId": P1_ID, "locationSequence": 3}]),
         note="the same driver right after the first trip, nobody travels from its second stop")
ENV["shift_today2"] = data(r, "shiftId")
T2 = ENV["shift_today2"]
TODAY_S = day(0)

call("Start a trip you do not drive (refused)", "POST", "/api/v1/shift/trip/start", OWNER, {"shiftId": T},
     expect=400, note="only the driver of that trip starts it")
r = call("Start a trip that is not due yet (refused)", "POST", "/api/v1/shift/trip/start", DRV2, {"shiftId": C},
         expect=400, note="a trip can be started from an hour before its start time")
check("The refusal says when it can be started", "can be started from" in str(r.get("message")), str(r.get("message")))
call("Mark a stop before the trip started (refused)", "POST", "/api/v1/shift/trip/reached", DRV2,
     {"shiftId": T, "sequence": 1}, expect=400, note="the driver starts the trip first")
POINT = {"lat": 33.6844, "lon": 73.0479, "speed": 16.2, "bearing": 90, "accuracy": 8}
call("Share location before the trip started (refused)", "POST", "/api/v1/shift/trip/location", DRV2, POINT, expect=409,
     note="there is no trip under way to follow")
r = call("Start today's trip", "POST", "/api/v1/shift/trip/start", DRV2, {"shiftId": T},
         note="everybody travelling is told it started, the first stop's passengers that they are next, and the owner")
check("The trip is under way and heads for the first stop",
      data(r, "trip", "status") == "in_transit" and data(r, "trip", "nextStop", "sequence") == 1 and data(r, "trip", "startedAt"),
      json.dumps(data(r, "trip"))[:160])
r = call("Driver shares their location", "POST", "/api/v1/shift/trip/location", DRV2, POINT,
         note="kept as the trip's latest point and sent to everybody following over /ws/chat")
check("The location is shared until a set time", data(r, "sharing") is True and data(r, "sharingUntil")
      and data(r, "location", "speedKmh") == 30, json.dumps(data(r))[:160])
r = call("Where the trip is (owner)", "GET", f"/api/v1/shift/trip/location?shift_id={T}&date={TODAY_S}", OWNER)
check("The owner sees where the driver is", data(r, "location", "latitude") == 33.6844, json.dumps(data(r))[:160])
r = call("Where the trip is (passenger)", "GET", f"/api/v1/passenger/shift/trip/location?shift_id={T}&date={TODAY_S}", P1)
check("The passenger sees where the driver is", data(r, "location", "longitude") == 73.0479, json.dumps(data(r))[:160])
call("Where a trip you are not on is (refused)", "GET",
     f"/api/v1/passenger/shift/trip/location?shift_id={T}&date={TODAY_S}", P3, expect=400,
     note="only the passengers of that trip")
call("Share a location with no coordinates (refused)", "POST", "/api/v1/shift/trip/location", DRV2, {"speed": 3}, expect=400)
call("Delete a shift while its trip is under way (refused)", "DELETE", f"/api/v1/shift?shift_id={T}", OWNER,
     expect=400, note="its riders are on the road, the shift can be deleted once the trip ends")
call("Start the same trip again (refused)", "POST", "/api/v1/shift/trip/start", DRV2, {"shiftId": T},
     expect=400, note="a trip is started once")
r = call("Start a second trip while on one (refused)", "POST", "/api/v1/shift/trip/start", DRV2, {"shiftId": T2},
         expect=400, note="a driver, a vehicle and a shift are only ever on one trip at a time")
check("The refusal names the trip still under way", "finish it first" in str(r.get("message")), str(r.get("message")))
call("Mark absent after the trip started (refused)", "PATCH", "/api/v1/passenger/shift/attendance", P1,
     {"shiftId": T, "date": TODAY_S, "status": "absent"}, expect=400,
     note="a trip under way cannot change, even one its driver started before its time")
r = call("Driver's trips under way", "GET", "/api/v1/shift/trips?status=in_transit&page=1", DRV2)
check("The driver sees the trip they are on", ids_of(data(r, "trips"), "shiftId") == [T], json.dumps(data(r))[:160])
r = call("Passenger's trips under way", "GET", "/api/v1/passenger/shift/trips?status=in_transit&page=1", P1)
mine = (data(r, "trips") or [{}])[0]
check("The passenger sees the trip they are on, with their own stop",
      mine.get("shiftId") == T and (mine.get("myStop") or {}).get("locationSequence") == 1 and mine.get("myAttendance") == "present",
      json.dumps(mine)[:160])
r = call("Owner's trips of today", "GET", f"/api/v1/shift/service/trips?date={TODAY_S}&page=1", OWNER,
         note="one day of the service, every trip with how far it has got, in the order they run")
statuses = {x["shiftId"]: x["status"] for x in (data(r, "trips") or [])}
check("The owner sees one trip under way and one still to come", statuses == {T: "in_transit", T2: "scheduled"}, json.dumps(statuses))
r = call("Trip detail (driver)", "GET", f"/api/v1/shift/trip?shift_id={T}&date={TODAY_S}", DRV2,
         note="every stop with its passengers and their attendance, and the shift's announcements")
first = (data(r, "stops") or [{}])[0]
check("Each stop lists who travels from it, with their number for the driver",
      first.get("status") == "pending" and [p.get("passengerId") for p in first.get("passengers", [])] == [P1_ID]
      and first["passengers"][0].get("passengerMobile"), json.dumps(first)[:160])
r = call("Trip detail (passenger)", "GET", f"/api/v1/passenger/shift/trip?shift_id={T2}&date={TODAY_S}", P1)
riders = [p for stop in (data(r, "stops") or []) for p in stop.get("passengers", [])]
check("A passenger sees the others by name only, and which entry is theirs",
      len(riders) == 2 and not any(p.get("passengerMobile") for p in riders)
      and [p["passengerId"] for p in riders if p.get("isMe")] == [P1_ID], json.dumps(riders)[:160])
call("Trip detail of a trip you are not on (refused)", "GET", f"/api/v1/passenger/shift/trip?shift_id={T}&date={TODAY_S}", P3,
     expect=400, note="only the passengers of that trip")
call("Trip detail of a trip you do not run (refused)", "GET", f"/api/v1/shift/trip?shift_id={A}&date={D1}", DRV2,
     expect=400, note="the owner, the driver of that day and the owner of its vehicle")
r = call("Skip a stop somebody travels from (refused)", "POST", "/api/v1/shift/trip/reached", DRV2,
         {"shiftId": T, "sequence": 2}, expect=400, note="a stop a passenger waits at is reached before any stop after it")
check("The refusal names the stop", "Gulberg Greens" in str(r.get("message")), str(r.get("message")))
call("Mark a stop that is not on the route (refused)", "POST", "/api/v1/shift/trip/reached", DRV2,
     {"shiftId": T, "sequence": 9}, expect=400, note="this route has two stops")
r = call("Hand a trip under way to another driver", "PATCH", "/api/v1/shift", OWNER, {"shiftId": T, "driverId": OWNER_ID},
         note="the car broke down or the driver cannot go on: the owner replaces the driver (vehicleId works the same way) while the trip is under way. The trip keeps its route and the stops already reached, the new driver is pushed to take over, the old one that it is no longer theirs, the riders who is driving now")
check("The shift has the new driver", data(r, "shift", "driverId") == OWNER_ID, str(data(r, "shift", "driverId")))
call("The old driver marks a stop of the handed over trip (refused)", "POST", "/api/v1/shift/trip/reached", DRV2,
     {"shiftId": T, "sequence": 1}, expect=400, note="the trip is the new driver's now")
call("Hand it back to the first driver", "PATCH", "/api/v1/shift", OWNER, {"shiftId": T, "driverId": DRV2_ID})
r = call("Reach the first stop", "POST", "/api/v1/shift/trip/reached", DRV2, {"shiftId": T, "sequence": 1},
         note="its passengers are told the driver is there")
check("The stop is reached and the trip heads for the last one",
      (data(r, "stops") or [{}])[0].get("status") == "reached" and data(r, "trip", "reachedSequence") == 1
      and data(r, "trip", "nextStop", "sequence") == 2, json.dumps(data(r, "trip"))[:160])
call("Mark a stop already passed (refused)", "POST", "/api/v1/shift/trip/reached", DRV2,
     {"shiftId": T, "sequence": 1}, expect=400, note="a trip only moves forward")
r = call("Reach the last stop", "POST", "/api/v1/shift/trip/reached", DRV2, {"shiftId": T, "sequence": 2},
         note="the last stop completes the trip, and the owner is told")
check("The last stop completes the trip",
      data(r, "trip", "status") == "completed" and data(r, "trip", "completedAt") and data(r, "trip", "nextStop") is None,
      json.dumps(data(r, "trip"))[:160])
r = call("Where a completed trip is", "GET", f"/api/v1/shift/trip/location?shift_id={T}&date={TODAY_S}", OWNER,
         note="nothing is shared once the trip is over")
check("A completed trip is not followed", data(r, "sharing") is False and data(r, "location") is None, json.dumps(data(r))[:160])
call("Share location after the trip ended (refused)", "POST", "/api/v1/shift/trip/location", DRV2, POINT, expect=409,
     note="the app stops sending")
call("Mark a stop of a completed trip (refused)", "POST", "/api/v1/shift/trip/reached", DRV2,
     {"shiftId": T, "sequence": 2}, expect=400, note="the trip is over")
call("Start a completed trip again (refused)", "POST", "/api/v1/shift/trip/start", DRV2, {"shiftId": T},
     expect=400, note="a trip is driven once")
check("The passenger was told the driver was on the way", await_notification(P1, "Driver On The Way", T, "shift_stop_next"))
check("The passenger was told the driver reached their stop", await_notification(P1, "Driver Has Arrived", T, "shift_stop_reached"))
check("The owner was told the trip started and completed",
      await_notification(OWNER, "Trip Started", T, "shift_trip_started")
      and await_notification(OWNER, "Trip Completed", T, "shift_trip_completed"))

r = call("Start today's second trip", "POST", "/api/v1/shift/trip/start", DRV2, {"shiftId": T2},
         note="the first trip is over, so the driver is free")
check("The second trip heads for the stop of its first passenger", data(r, "trip", "nextStop", "sequence") == 1)
call("Reach the first stop of the second trip", "POST", "/api/v1/shift/trip/reached", DRV2, {"shiftId": T2, "sequence": 1})
r = call("Driver marks a no show absent", "PATCH", "/api/v1/shift/trip/attendance", DRV2,
         {"shiftId": T2, "date": TODAY_S, "passengerIds": [P2_ID], "status": "absent"},
         note="the passenger was not at the stop: they are told, the owner is told, and the trip lists them in absent")
check("The trip lists the no show as absent, marked by the driver",
      [(x["passengerId"], x["markedBy"]) for x in (data(r, "absent") or [])] == [(P2_ID, "driver")], json.dumps(data(r, "absent"))[:160])
call("Driver marks somebody not on the trip (refused)", "PATCH", "/api/v1/shift/trip/attendance", DRV2,
     {"shiftId": T2, "date": TODAY_S, "passengerIds": [P2_ID, P3_ID], "status": "absent"}, expect=400,
     note="all or nothing, the refusal names who is not on it")
call("Owner marks attendance on a trip they do not drive (refused)", "PATCH", "/api/v1/shift/trip/attendance", OWNER,
     {"shiftId": T2, "date": TODAY_S, "passengerIds": [P2_ID], "status": "absent"}, expect=400,
     note="only the driver of that trip marks it")
r = call("Owner sees who is absent on a trip", "GET", f"/api/v1/shift/trip?shift_id={T2}&date={TODAY_S}", OWNER,
         note="absent lists everybody not travelling, with markedBy passenger or driver")
check("The owner sees the driver marked the no show, with their number",
      [(x["passengerId"], x["markedBy"], bool(x.get("passengerMobile"))) for x in (data(r, "absent") or [])] == [(P2_ID, "driver", True)]
      and data(r, "trip", "absentCount") == 1, json.dumps(data(r, "absent"))[:160])
r = call("Go past a stop nobody travels from", "POST", "/api/v1/shift/trip/reached", DRV2, {"shiftId": T2, "sequence": 3},
         note="the stop gone past is kept as skipped")
stops = {x["sequence"]: x["status"] for x in (data(r, "stops") or [])}
check("The empty stop is skipped and the one after it reached",
      stops == {1: "reached", 2: "skipped", 3: "reached", 4: "pending"}, json.dumps(stops))
check("With nobody left to pick up the trip heads for its last stop", data(r, "trip", "nextStop", "sequence") == 4)
call("Reach the last stop of the second trip", "POST", "/api/v1/shift/trip/reached", DRV2, {"shiftId": T2, "sequence": 4})
call("Driver marks attendance on a completed trip (refused)", "PATCH", "/api/v1/shift/trip/attendance", DRV2,
     {"shiftId": T2, "date": TODAY_S, "passengerIds": [P1_ID], "status": "absent"}, expect=400,
     note="once a trip is over its attendance is history")
check("The no show was told the driver marked them absent",
      await_notification(P2, "Passenger Attendance", T2, "shift_absence"))
check("The passenger further along was told the driver was coming", await_notification(P1, "Driver On The Way", T2, "shift_stop_next"))

r = call("Passenger's completed trips", "GET", "/api/v1/passenger/shift/trips?status=completed&page=1", P1,
         note="the trips behind them, newest first, each with what they rated its driver")
check("Both of today's trips are completed for the passenger", {T, T2} <= set(ids_of(data(r, "trips"), "shiftId")))
check("A completed trip carries the passenger's rating, 0 while unrated",
      any(x["shiftId"] == T and x.get("myRating") == 0 and x.get("myAttendance") == "present" for x in (data(r, "trips") or [])))
r = call("Owner's completed trips of today", "GET", f"/api/v1/shift/service/trips?date={TODAY_S}&status=completed&page=1", OWNER)
check("The owner sees both trips completed", set(ids_of(data(r, "trips"), "shiftId")) == {T, T2})
r = call("Passenger's trips still to come", "GET", "/api/v1/passenger/shift/trips?status=scheduled&page=1", P1,
         note="a week ahead, in the order they run, with their attendance on each")
coming = data(r, "trips") or []
check("The coming trips read in the order they run, starting with the first day of the shifts",
      coming and coming[0]["date"] == D1 and [x["date"] for x in coming] == sorted(x["date"] for x in coming),
      json.dumps([(x["date"], x["startTime"]) for x in coming])[:160])
check("An absence already marked shows on the coming trip",
      any(x["shiftId"] == A and x["date"] == D1 and x["myAttendance"] == "absent" for x in coming))
r = call("Driver's trips still to come", "GET", "/api/v1/shift/trips?status=scheduled&page=1", DRV2)
check("The driver's coming trips are the ones they drive", C in ids_of(data(r, "trips"), "shiftId")
      and A not in ids_of(data(r, "trips"), "shiftId"))
r = call("Owner's trips of a day beyond the week", "GET", f"/api/v1/shift/service/trips?date={day(12)}&page=1", OWNER,
         note="a day the scheduler has not reached yet is written when it is asked for")
check("A day further out still lists its trips", A in ids_of(data(r, "trips"), "shiftId"))
call("Trips more than 90 days ahead (refused)", "GET", f"/api/v1/shift/trips?date={day(91)}&page=1", DRV2,
     expect=400, note="as far ahead as attendance can be marked")
call("Trips with an unknown status (refused)", "GET", "/api/v1/passenger/shift/trips?status=driving&page=1", P1,
     expect=400, note="scheduled, in_transit, completed, missed or all")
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
r = call("Shift detail carries its link", "GET", f"/api/v1/shift/detail?shift_id={A}", OWNER)
SHIFT_LINK = data(r, "shift", "openUrl")
check("A live shift has a share link", bool(SHIFT_LINK) and "/s/" in (SHIFT_LINK or ""), str(SHIFT_LINK))
r = call("My shift requests carry their links", "GET", "/api/v1/passenger/shift/requests?page=1", P3)
REQUEST_LINK = next((x.get("openUrl") for x in (data(r, "requests") or []) if x.get("id") == ENV["shift_request"]), None)
check("A shift request has a share link", bool(REQUEST_LINK) and "/sr/" in (REQUEST_LINK or ""), str(REQUEST_LINK))
r = call("My Service carries its link", "GET", "/api/v1/pickdrop", OWNER)
SERVICE_LINK = data(r, "service", "openUrl")
check("A Pick & Drop service has a share link", bool(SERVICE_LINK) and "/p/" in (SERVICE_LINK or ""), str(SERVICE_LINK))
open_link("Share · open a shift link", SHIFT_LINK, f"?page=shift&shift_id={A}")
open_link("Share · open a shift request link", REQUEST_LINK, f"?page=shiftrequests&request_id={ENV['shift_request']}")
open_link("Share · open a service link", SERVICE_LINK, f"?page=pickdrop&service_id={S}")
open_link("Share · a code nobody owns", "https://sathsawari.com/s/doesnotexist", "?page=expired")
call("Delete shift request", "DELETE", f"/api/v1/passenger/shift/request?request_id={ENV['shift_request']}", P3)
open_link("Share · a taken back request link stops opening", REQUEST_LINK, "?page=expired")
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

section("TERM SHIFTS")
# a term shift is the long running kind: it needs an end date, its owner is warned as it nears
# and can extend it, and passengers of the service can ask for a seat on it. A passenger also
# sees every shift of the services they belong to, not only the ones they ride.
TERM_END = day(25)
term_shift = {"driverId": DRV2_ID, "vehicleId": V2, "daysOfWeek": ALL_DAYS, "startDate": day(2), "endDate": TERM_END,
              "term": True, "locations": [at(G11, "21:00"), at(BLUE, "21:45")], "passengers": []}
call("Term shift without an end date (refused)", "POST", "/api/v1/shift", OWNER, {**term_shift, "endDate": ""},
     expect=400, note="a term shift always has an end date")
call("Term shift past a year (refused)", "POST", "/api/v1/shift", OWNER, {**term_shift, "endDate": day(500)},
     expect=400, note="at most 366 days from today")
r = call("Create a term shift", "POST", "/api/v1/shift", OWNER, term_shift)
ENV["term_shift"] = data(r, "shiftId")
TERM = ENV["term_shift"]
# a shift and its way back are built together: the return is a linked shift of its own
with_return = {"driverId": DRV2_ID, "vehicleId": V2, "daysOfWeek": [1, 2, 3], "startDate": day(2), "endDate": "",
               "locations": [at(G11, "22:00"), at(BLUE, "22:45")], "passengers": [],
               "returnShift": {"locations": [at(BLUE, "23:00"), at(G11, "23:45")]}}
call("Return shift that overlaps the shift (refused)", "POST", "/api/v1/shift", OWNER,
     {**with_return, "returnShift": {"locations": [at(BLUE, "22:30"), at(G11, "23:15")]}}, expect=400,
     note="the way back is checked like any shift, and refusing it refuses the whole call")
r = call("Create a shift with its return shift", "POST", "/api/v1/shift", OWNER, with_return,
         note="returnShift carries only its route; driver, vehicle, days, dates and kind are the shift's own")
ENV["return_shift"] = data(r, "returnShiftId")
r = call("Open the return shift", "GET", f"/api/v1/shift/detail?shift_id={ENV['return_shift']}", OWNER,
         note="returnOfShiftId names the shift it returns; after that it is edited and deleted like any other")
check("The return says which shift it returns", bool(data(r, "shift", "returnOfShiftId")), "")
ENV["return_outbound"] = data(r, "shift", "returnOfShiftId")
call("Term shifts only", "GET", "/api/v1/shift?term=true&page=1", OWNER, note="term=true or term=false narrows any shift list")
r = call("Passenger lists the shifts of their services", "GET", "/api/v1/passenger/pickdrop/shifts?page=1", P1,
         note="every shift of the services they belong to; myStatus says on_shift or request_pending, canRequestSeat says whether they may ask")
mine = {x["id"]: x for x in (data(r, "shifts") or [])}
check("The term shift is offered to a member who is not on it", mine.get(TERM, {}).get("canRequestSeat") is True, json.dumps(mine.get(TERM)))
check("A shift they ride shows it", mine.get(A, {}).get("myStatus") == "on_shift", json.dumps(mine.get(A)))
call("Passenger lists one service's term shifts", "GET", f"/api/v1/passenger/pickdrop/shifts?service_id={S}&term=true&page=1", P1)
call("Outsider lists a service's shifts (refused)", "GET", f"/api/v1/passenger/pickdrop/shifts?service_id={S}&page=1", P3,
     expect=400, note="only members see a service's shifts")
r = call("Passenger opens a shift they are not on", "GET", f"/api/v1/passenger/shift/detail?shift_id={TERM}", P1,
         note="its route, seats and driver, not who rides it nor the riders' announcements")
check("No riders are shown to somebody not on it", (data(r, "passengers") or []) == [], json.dumps(data(r, "passengers")))
call("Outsider opens a service's shift (refused)", "GET", f"/api/v1/passenger/shift/detail?shift_id={TERM}", P3, expect=400)

call("Ask for a seat on a shift that is not a term shift (refused)", "POST", "/api/v1/passenger/shift/join", P1,
     {"shiftId": A, "locationSequence": 1, "note": ""}, expect=400, note="only a term shift takes requests")
call("Ask for a stop the route does not have (refused)", "POST", "/api/v1/passenger/shift/join", P1,
     {"shiftId": TERM, "locationSequence": 9, "note": ""}, expect=400)
call("Outsider asks for a seat (refused)", "POST", "/api/v1/passenger/shift/join", P3,
     {"shiftId": TERM, "locationSequence": 1, "note": ""}, expect=400, note="only members of the service")
r = call("Ask for a seat on a term shift", "POST", "/api/v1/passenger/shift/join", P1,
         {"shiftId": TERM, "locationSequence": 1, "note": "near the market"}, note="the owner is told")
ENV["shift_join"] = data(r, "requestId")
r = call("Ask for a seat on a term shift (second passenger)", "POST", "/api/v1/passenger/shift/join", P2,
         {"shiftId": TERM, "locationSequence": 2, "note": ""})
ENV["shift_join2"] = data(r, "requestId")
call("Ask twice (refused)", "POST", "/api/v1/passenger/shift/join", P1,
     {"shiftId": TERM, "locationSequence": 1, "note": ""}, expect=400, note="one waiting request per passenger per shift")
call("My seat requests", "GET", "/api/v1/passenger/shift/joins?page=1", P1, note="status: pending, approved, rejected, withdrawn, cancelled or all (default)")
r = call("Owner lists the seat requests", "GET", "/api/v1/shift/joins?page=1", OWNER,
         note="waiting ones by default, oldest first; status=all and shift_id narrow it")
check("Both requests are waiting", len(data(r, "requests") or []) >= 2, json.dumps(data(r, "requests"))[:200])
call("Driver of the shift reads the owner's requests (refused as empty)", "GET", "/api/v1/shift/joins?page=1", DRV2,
     note="only the owner of the service sees them")
call("Withdraw a seat request", "DELETE", f"/api/v1/passenger/shift/join?request_id={ENV['shift_join2']}", P2,
     note="a passenger takes a request back until it is decided")
call("Withdraw it again (refused)", "DELETE", f"/api/v1/passenger/shift/join?request_id={ENV['shift_join2']}", P2, expect=400)
r = call("Owner approves a seat request", "PATCH", "/api/v1/shift/joins", OWNER,
         {"decisions": [{"requestId": ENV["shift_join"], "approve": True},
                        {"requestId": ENV["shift_join2"], "approve": True}]},
         note="each is decided on its own; an approval puts the passenger on the shift the way the owner's own add does, so clashes and seats still count. The withdrawn one is skipped")
check("One approved, the withdrawn one skipped", len(data(r, "applied") or []) == 1 and len(data(r, "skipped") or []) == 1, json.dumps(data(r)))
r = call("Ask again and be turned down", "POST", "/api/v1/passenger/shift/join", P2,
         {"shiftId": TERM, "locationSequence": 2, "note": "please"})
ENV["shift_join3"] = data(r, "requestId")
call("Owner rejects a seat request", "PATCH", "/api/v1/shift/joins", OWNER,
     {"decisions": [{"requestId": ENV["shift_join3"], "approve": False, "reason": "no room at that stop"}]},
     note="the reason goes to the passenger")
r = call("Term shift with its new rider", "GET", f"/api/v1/shift/detail?shift_id={TERM}", OWNER)
check("The approved passenger is on it", [x.get("passengerId") for x in (data(r, "passengers") or [])] == [P1_ID], json.dumps(data(r, "passengers")))

call("Extend a shift that is not a term shift (refused)", "PATCH", "/api/v1/shift/extend", OWNER,
     {"shiftId": A, "endDate": TERM_END}, expect=400)
call("Extend to an earlier date (refused)", "PATCH", "/api/v1/shift/extend", OWNER,
     {"shiftId": TERM, "endDate": day(10)}, expect=400, note="the new end date has to be later than the current one")
r = call("Extend a term shift", "PATCH", "/api/v1/shift/extend", OWNER, {"shiftId": TERM, "endDate": day(40)},
         note="the driver, the riders and the vehicle's owner are told. The owner is warned seven days before the end (the worker sends shift_ending once per end date), and extending re-arms that warning")
check("The end date moved", data(r, "shift", "endDate") == day(40), str(data(r, "shift", "endDate")))
call("Change a running shift's driver", "PATCH", "/api/v1/shift", OWNER, {"shiftId": TERM, "driverId": OWNER_ID},
     note="the owner may change driver, vehicle, route and passengers of a shift that has already started; everybody involved is told")
call("Delete the term shift", "DELETE", f"/api/v1/shift?shift_id={TERM}", OWNER,
     note="its waiting seat requests are cancelled with it")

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
call("Place alerts driver pin", "POST", "/api/v1/driver/pin", PA, {"pin": "141414"})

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
call("Ride with markup in a place (refused)", "POST", "/api/v1/ride/create", OWNER,
     dict(ride_body, startLocation="<b>Location A</b>", makeTemplate=False), expect=400,
     note="rides are public, so places, route points and route details refuse < and >")
call("Ride with a route point over 50 characters (refused)", "POST", "/api/v1/ride/create", OWNER,
     dict(ride_body, routePoints=["Location A1", "x" * 51], makeTemplate=False), expect=400,
     note="each route point is a place name of at most 50 characters, like the start and the end")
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
r = call("Get one ride", "GET", f"/api/v1/ride?ride_id={ENV['ride']}", OPEN_TOKEN,
         note="the booking code is what a rider has to get from the driver, so nobody but the driver is shown it")
check("Somebody not signed in is not shown the ride's booking code", "code" not in (data(r, "ride") or {"code": 1}))
r = call("Another driver reads the ride", "GET", f"/api/v1/ride?ride_id={ENV['ride']}", DRV2)
check("A signed in driver who does not drive the ride is not shown its code", "code" not in (data(r, "ride") or {"code": 1}))
r = call("A passenger reads the ride", "GET", f"/api/v1/ride?ride_id={ENV['ride']}", P1)
check("A signed in passenger is not shown the ride's code", "code" not in (data(r, "ride") or {"code": 1}))
r = call("The driver reads their own ride", "GET", f"/api/v1/ride?ride_id={ENV['ride']}", OWNER,
         note="the ride's own driver may send their session instead of the open token, and is shown the code")
check("The ride's own driver is shown its booking code", len(str(data(r, "ride", "code") or "")) == 6, data(r, "ride", "code"))
call("Read a ride that does not exist (refused)", "GET", "/api/v1/ride?ride_id=00000000-0000-4000-8000-000000000000", OPEN_TOKEN,
     expect=400, note="a ride that is gone, closed or whose driver cannot drive is not found")
r = call("Filtered rides", "GET",
         f"/api/v1/ride/filtered?page=1&search=LocationA1&start_time={quote(D_RIDE + ' 00:00:00')}"
         f"&estimated_end_time={quote(D_RIDE + ' 23:59:59')}", OPEN_TOKEN,
         note="without dates the search only looks at the next seven days, the ride is further out")
check("The search finds the carpool ride", ENV["ride"] in ids_of(data(r, "rides"), "id"))
check("The search shows nobody a booking code", not any("code" in x for x in (data(r, "rides") or [])))
r = call("The driver's rides", "GET", "/api/v1/driver/rides?page=1&status=all", OWNER)
check("The driver's own rides carry their booking codes",
      all(len(str(x.get("code") or "")) == 6 for x in (data(r, "rides") or [])) and bool(data(r, "rides")))
r = call("Ride templates", "GET", "/api/v1/ride/templates", OWNER)
templates = data(r) or []
ENV["ride_template"] = next((t["id"] for t in templates if t.get("rideId") == ENV["ride"]), None)
call("Another driver deletes the template (refused)", "DELETE", f"/api/v1/ride/template?ride_template_id={ENV['ride_template']}", DRV2,
     expect=400, note="a template belongs to the driver who made it, anybody else's id is not found")
call("Delete ride template", "DELETE", f"/api/v1/ride/template?ride_template_id={ENV['ride_template']}", OWNER)
r = call("Passenger ride request", "POST", "/api/v1/passenger/ride/request", OPEN_TOKEN, {
    "startDatetime": f"{D_RIDE} 15:30:00", "estimatedEndDatetime": f"{D_RIDE} 17:00:00",
    "numberOfSeats": 2, "startLocation": "Location A", "endLocation": "Location B",
    "routeDetails": "via gt road", "contactNumber": "+923301221121"})
ENV["ride_request"] = data(r, "requestId")
_PAST = pkt_now() - timedelta(hours=2)
call("Ride request for a time already passed (refused)", "POST", "/api/v1/passenger/ride/request", OPEN_TOKEN, {
    "startDatetime": _PAST.strftime("%Y-%m-%d %H:%M:%S"), "estimatedEndDatetime": (_PAST + timedelta(minutes=30)).strftime("%Y-%m-%d %H:%M:%S"),
    "numberOfSeats": 1, "startLocation": "Location A", "endLocation": "Location B",
    "routeDetails": "via gt road", "contactNumber": "+923301221122"}, expect=400,
    note="request times are Pakistan time, whatever time zone the server runs in")
call("Ride request with markup (refused)", "POST", "/api/v1/passenger/ride/request", OPEN_TOKEN, {
    "startDatetime": f"{D_RIDE} 15:30:00", "estimatedEndDatetime": f"{D_RIDE} 17:00:00",
    "numberOfSeats": 1, "startLocation": "<i>Location A</i>", "endLocation": "Location B",
    "routeDetails": "via gt road", "contactNumber": "+923301221123"}, expect=400)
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
r = call("The driver reads the code out to a caller", "GET", f"/api/v1/ride?ride_id={ENV['ride']}", OWNER,
         note="the code only reaches the driver, who reads it out to whoever books")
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

section("DASHBOARDS")
# one call per dashboard tab: a driver's (rides, the shift trips they drive, what owners
# paid them, their rating) and a Pick & Drop owner's (members, today's trips, the week,
# this month's money). Each figure is checked against the list endpoint it summarises.
def attention_of(r):
    return {a["type"]: a for a in (data(r, "attention") or [])}


def action_of(item, label):
    return next((a for a in ((item or {}).get("actions") or []) if a.get("label") == label), None)


def act(label, token, action, body=None, expect=200, note=""):
    """Sends a dashboard action exactly as the server described it, which is what the
    app does: its method, its path with the query, and its body (or the form's)."""
    return call(label, action["method"], action["path"], token,
                body if body is not None else action.get("body"), expect=expect, note=note)


def sweep_list_actions(token, r):
    """Every list action anywhere on a dashboard has to answer 200, or the app would
    open a screen onto an error. Not recorded: it is a check, not an example."""
    found = []
    def walk(node):
        if isinstance(node, dict):
            if node.get("kind") == "list" and node.get("path"):
                found.append(node["path"])
            for value in node.values():
                walk(value)
        elif isinstance(node, list):
            for value in node:
                walk(value)
    walk(data(r))
    failed = []
    for path in found:
        req = urllib.request.Request(BASE + path)
        req.add_header("Authorization", "Bearer " + token)
        try:
            with urllib.request.urlopen(req, timeout=15) as resp:
                status = resp.status
        except urllib.error.HTTPError as e:
            status = e.code
        if status != 200:
            failed.append(f"{status} {path}")
    return found, failed


r = call("Driver dashboard (ride share)", "GET", "/api/v1/driver/dashboard", OWNER,
         note="rides offered, bookings waiting, this month, rating and what needs doing")
rides = data(r, "rides") or {}
check("The dashboard is for today, in Pakistan time", data(r, "date") == TODAY_S, json.dumps(data(r, "date")))
check("Upcoming rides and the next one are there", rides.get("upcoming", 0) >= 1 and (rides.get("nextRide") or {}).get("rideId"),
      json.dumps(rides)[:200])
check("The next ride is the earliest still to come", (rides.get("nextRide") or {}).get("rideId") == ENV["ride"],
      json.dumps(rides.get("nextRide")))
check("The booking a rider made is waiting to be reserved",
      rides.get("bookingsToConfirm", 0) >= 1 and "bookings_to_confirm" in attention_of(r), json.dumps(data(r, "attention")))
check("Open ride requests are counted", rides.get("openRideRequests", 0) >= 1)
paths, failed = sweep_list_actions(OWNER, r)
check("Every list action on the driver's dashboard opens", paths and not failed, json.dumps(failed))
check("The next ride offers its bookings and a change of seats",
      action_of(rides.get("nextRide"), "See bookings") and action_of(rides.get("nextRide"), "Change seats"),
      json.dumps((rides.get("nextRide") or {}).get("actions")))
bookings_item = attention_of(r).get("bookings_to_confirm")
reserve_all = action_of(bookings_item, "Reserve all")
check("Waiting bookings can be reserved in one tap",
      reserve_all and reserve_all["kind"] == "request" and len(reserve_all["body"]["bookingIds"]) == bookings_item["count"],
      json.dumps(bookings_item))
r = call("Pending bookings", "GET", "/api/v1/driver/bookings/pending?page=1", OWNER,
         note="every booking on the driver's active rides still waiting to be reserved, soonest ride first")
pending = data(r, "bookings") or []
check("The rider who booked directly is waiting, with the ride they booked",
      any(b.get("name") == "Direct Rider" and b.get("rideId") == ENV["ride"] for b in pending), json.dumps(pending)[:240])
call("Reserve no bookings (refused)", "PATCH", "/api/v1/driver/bookings/reserve", OWNER, {"bookingIds": []}, expect=400)
call("Reserve the same booking twice in one call (refused)", "PATCH", "/api/v1/driver/bookings/reserve", OWNER,
     {"bookingIds": [pending[0]["bookingId"], pending[0]["bookingId"]]} if pending else {"bookingIds": ["x", "x"]}, expect=400)
r = call("Another driver reserves the bookings (skipped)", "PATCH", "/api/v1/driver/bookings/reserve", DRV2,
         {"bookingIds": [b["bookingId"] for b in pending]}, note="only bookings on the driver's own active rides")
check("Another driver's attempt is skipped as not found",
      not data(r, "applied") and all(x.get("reason") == "Booking not found" for x in data(r, "skipped") or []), json.dumps(data(r)))
r = act("Reserve all from the dashboard", OWNER, reserve_all,
        note="the dashboard's action sent as it is: every waiting booking reserved in one call")
check("Every waiting booking was reserved", len(data(r, "applied") or []) == len(reserve_all["body"]["bookingIds"]), json.dumps(data(r)))
r = call("Reserve bookings again (skipped)", "PATCH", "/api/v1/driver/bookings/reserve", OWNER,
         {"bookingIds": reserve_all["body"]["bookingIds"][:1] + ["SS-unknown"]})
check("Reserved and unknown bookings come back skipped with why",
      sorted(x.get("reason") for x in data(r, "skipped") or []) == ["Booking not found", "This booking is already reserved"],
      json.dumps(data(r, "skipped")))
r = call("Driver dashboard after reserving", "GET", "/api/v1/driver/dashboard", OWNER)
check("Nothing is left to reserve", data(r, "rides", "bookingsToConfirm") == 0 and "bookings_to_confirm" not in attention_of(r),
      json.dumps(data(r, "attention")))
check("A driver with vehicles is not told to register one",
      data(r, "activeVehicles") >= 1 and "no_vehicle" not in attention_of(r))

r = call("Driver dashboard (shift driver)", "GET", "/api/v1/driver/dashboard", DRV2,
         note="the Pick & Drop trips they drive and the payments owners made to them")
shifts, payments = data(r, "shifts") or {}, data(r, "payments") or {}
check("Today's two trips are counted and completed",
      shifts.get("tripsToday", 0) >= 2 and shifts.get("completedToday", 0) >= 2, json.dumps(shifts))
check("The next trip to drive is named", (shifts.get("nextTrip") or {}).get("shiftId"), json.dumps(shifts.get("nextTrip")))
paths, failed = sweep_list_actions(DRV2, r)
check("Every list action on the shift driver's dashboard opens", paths and not failed, json.dumps(failed))
announce = action_of(shifts.get("nextTrip"), "Tell passengers")
check("The next trip offers a message to its passengers", announce and announce["kind"] == "form", json.dumps(shifts.get("nextTrip")))
act("Tell passengers from the dashboard", DRV2, announce, dict(announce["body"], message="Running five minutes late tomorrow"),
    note="the form's body is the known part, the driver adds the message")
r2 = call("Driver's payments for the dashboard check", "GET", f"/api/v1/pickdrop/payments/mine?status=received&start_date={TODAY}&page=1", DRV2)
check("What reached them this month matches their payments list",
      payments.get("receivedThisMonth") == data(r2, "summary", "receivedAmount") and payments.get("toAcknowledge") == 0,
      json.dumps(payments))
check("The latest reviews come with the rating",
      isinstance(data(r, "rating", "latestReviews"), list) and len(data(r, "rating", "latestReviews")) <= 3)

r = call("Driver dashboard (no vehicle)", "GET", "/api/v1/driver/dashboard", OWNER3,
         note="a driver with nothing registered yet is told to register a vehicle")
check("A driver with no vehicle is told to register one",
      data(r, "activeVehicles") == 0 and "no_vehicle" in attention_of(r) and data(r, "rides", "nextRide") is None,
      json.dumps(data(r, "attention")))
register = action_of(attention_of(r).get("no_vehicle"), "Register a vehicle")
check("It comes with the form to register one",
      register and register["method"] == "POST" and register["path"] == "/api/v1/vehicle/register", json.dumps(register))
call("Driver dashboard as a passenger (refused)", "GET", "/api/v1/driver/dashboard", P1, expect=403)

r = call("Owner dashboard", "GET", "/api/v1/pickdrop/dashboard", OWNER,
         note="members, waiting requests, today's trips, the week, this month's fees and payouts, and the rating")
today, fees, payout = data(r, "today") or {}, data(r, "fees") or {}, data(r, "driverPayments") or {}
check("It is the owner's active service", data(r, "serviceId") == S and data(r, "month") == THIS_MONTH)
check("Members and seats are counted",
      data(r, "members", "passengers") >= 2 and data(r, "members", "drivers") >= 1
      and data(r, "members", "freeSeats") == data(r, "members", "seatCapacity") - data(r, "members", "occupiedSeats"),
      json.dumps(data(r, "members")))
check("Today's completed trips and who travelled on them, each passenger counted once",
      today.get("trips", {}).get("completed", 0) >= 2
      and 1 <= today.get("passengersTravelling", 0) <= data(r, "members", "passengers"), json.dumps(today)[:220])
check("The next trip of the service is named", (data(r, "nextTrip") or {}).get("shiftId"), json.dumps(data(r, "nextTrip")))
check("The week's trips ended well",
      data(r, "lastDays", "completed") >= 2
      and (data(r, "lastDays", "missed") > 0 or data(r, "lastDays", "completionRate") == 100), json.dumps(data(r, "lastDays")))
r2 = call("Owner's fees for the dashboard check", "GET", f"/api/v1/pickdrop/fees?month={THIS_MONTH}&page=1", OWNER)
check("This month's fees match the Fees screen",
      fees.get("expectedAmount") == data(r2, "summary", "expectedAmount")
      and fees.get("outstandingAmount") == data(r2, "summary", "outstandingAmount")
      and fees.get("confirmedAmount") == data(r2, "summary", "confirmedAmount"), json.dumps(fees))
check("Payouts count what stands: the withdrawn one is left out, the bonus is not received",
      payout.get("paidAmount") == 32000 and payout.get("receivedAmount") == 30000
      and payout.get("notReceivedAmount") == 2000 and payout.get("openNotReceived") == 1, json.dumps(payout))
check("The payment marked not received asks for attention",
      attention_of(r).get("payments_not_received", {}).get("count") == 1, json.dumps(data(r, "attention")))
paths, failed = sweep_list_actions(OWNER, r)
check("Every list action on the owner's dashboard opens", len(paths) >= 3 and not failed, json.dumps(failed))
check("Reminding is not offered again within the day it was sent",
      not action_of(attention_of(r).get("fees_outstanding"), "Remind everyone owing")
      and action_of(attention_of(r).get("fees_outstanding"), "See who owes"), json.dumps(attention_of(r).get("fees_outstanding")))
act("Owner opens the payments not received from the dashboard", OWNER,
    action_of(attention_of(r).get("payments_not_received"), "Review payments"))
check("Owed fees ask for attention when anything is owed",
      ("fees_outstanding" in attention_of(r)) == (fees.get("passengersOwing", 0) > 0), json.dumps(fees))

r = call("Owner dashboard (claims waiting)", "GET", "/api/v1/pickdrop/dashboard", OWNER3,
         note="the third service: Ayesha said she paid Rs 2,500 and nobody has confirmed it")
claims = attention_of(r).get("fee_claims", {})
check("The claim waiting on the owner is counted with its amount",
      claims.get("count") == 1 and claims.get("amount") == 2500 and data(r, "fees", "unconfirmedAmount") == 2500,
      json.dumps(data(r, "attention")))
check("No fee is set, so nothing is owed", "fees_outstanding" not in attention_of(r), json.dumps(data(r, "fees")))
r = act("Owner opens the claims from the dashboard", OWNER3, action_of(claims, "Confirm or dispute"),
        note="the list the claim is confirmed or disputed from")
check("The claim waiting is in the list it opens", roster_row(r, P1_ID).get("awaitingConfirmation") == 1,
      json.dumps(roster_row(r, P1_ID))[:200])
call("Owner dashboard for a driver who owns no service (refused)", "GET", "/api/v1/pickdrop/dashboard", DRV2,
     expect=400, note="only the owner of an active service")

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
call("Lifecycle driver · Set pin", "POST", "/api/v1/driver/pin", LC, {"pin": "151515"})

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
r = call("Lifecycle driver · Register a car", "POST", "/api/v1/vehicle/register", LC,
         {"vehicleNumber": f"PD-{SUF}L", "vehicleInfo": "Suzuki Swift", "numberOfSeats": 3, "hasAC": True,
          "hasHeating": False, "pin": "171717"})
LC_V = data(r, "vehicleId")
r = call("Lifecycle driver · Offer a ride", "POST", "/api/v1/ride/create", LC,
         {"startDatetime": f"{D_RIDE} 16:00:00", "estimatedEndDatetime": f"{D_RIDE} 17:00:00", "numberOfSeats": 3,
          "startLocation": "Gulberg Greens", "endLocation": "Blue Area", "routePoints": [], "fare": 300,
          "routeDetails": "Expressway", "vehicleId": LC_V, "makeTemplate": False, "isRecurring": False,
          "frequency": 1, "period": 1, "daysOfWeek": [1]})
LC_RIDE = data(r, "id")
r = call("Lifecycle driver's ride", "GET", f"/api/v1/ride?ride_id={LC_RIDE}", LC)
LC_CODE = data(r, "ride", "code")
call("A passenger with an account books the lifecycle driver's ride", "POST", "/api/v1/passenger/seat/book", OPEN_TOKEN,
     {"rideId": LC_RIDE, "name": "Ayesha", "mobileNumber": PSG1_M, "seats": 1, "code": LC_CODE})
call("Driver · Switch own driving off", "PATCH", "/api/v1/user/role/status", LC,
     {"role": "driver", "status": "inactive"},
     note="one role at a time: the account and any other role it holds are untouched; their rides go out of sight "
          "and riders with an account who hold seats are told the ride is on hold")
call("A ride whose driver stopped driving is not found", "GET", f"/api/v1/ride?ride_id={LC_RIDE}", OPEN_TOKEN,
     expect=400, note="it comes back when the driver drives again")
r = call("Book a seat on a ride whose driver stopped driving (refused)", "POST", "/api/v1/passenger/seat/book", OPEN_TOKEN,
         {"rideId": LC_RIDE, "name": "Late Rider", "mobileNumber": "+923001112255", "seats": 1, "code": LC_CODE}, expect=400)
check("The rider is told the ride cannot be booked", "cannot be booked" in str(r.get("message")), str(r.get("message")))
check("The rider holding a seat was told the ride is on hold", await_notification(P1, "Ride On Hold", None, "ride_on_hold"))
call("Driver · Switch own driving back on", "PATCH", "/api/v1/user/role/status", LC,
     {"role": "driver", "status": "active"})
r = call("The ride is back once its driver drives again", "GET", f"/api/v1/ride?ride_id={LC_RIDE}", OPEN_TOKEN)
check("The ride and its booked seat are back", data(r, "ride", "seatsTaken") == 1, json.dumps(data(r, "ride"))[:200])
call("Driver · Retire a vehicle whose ride has a booked seat (refused)", "PATCH", "/api/v1/vehicle/update", LC,
     {"vehicleId": LC_V, "status": "inactive", "pin": "171717"}, expect=400,
     note="retiring it would delete the ride under its riders; unbook them or let the ride finish first")
call("Driver · Give up driving while a rider holds a seat (refused)", "DELETE", "/api/v1/driver/delete", LC, {"pin": "171717"},
     expect=400, note="the same rule as cancelling that one ride")
call("Driver · Unbook the rider", "POST", "/api/v1/driver/seat/book", LC,
     {"rideId": LC_RIDE, "mobileNumber": PSG1_M, "code": LC_CODE, "isBook": False})

r = call("Lifecycle passenger · Register", "POST", "/api/v1/user/register/passenger", OPEN_TOKEN,
         {"deviceId": "lcp", "mobile": LC_P_M, "name": "Lifecycle Passenger", "gender": "female", "password": "Golang@12122"})
call("Register again with another password while a code is out (refused)", "POST", "/api/v1/user/register/passenger", OPEN_TOKEN,
     {"deviceId": "stranger", "mobile": LC_P_M, "name": "Somebody Else", "gender": "male", "password": "Str4nger!Pass"},
     expect=400, note="a registration waiting on its code belongs to the password that began it, for 15 minutes")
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
call("Driver · Give up driving", "DELETE", "/api/v1/driver/delete", LC, {"pin": "171717"})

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
call("Delete today's second shift", "DELETE", f"/api/v1/shift?shift_id={T2}", OWNER)
r = call("Completed trips after the shift was deleted", "GET", "/api/v1/passenger/shift/trips?status=completed&page=1", P1)
check("A passenger's trips outlive the shift", T in ids_of(data(r, "trips"), "shiftId"))
call("Read a deleted shift (refused)", "GET", f"/api/v1/shift/detail?shift_id={T}", OWNER,
     expect=400, note="the shift is gone, its trips remain as history")
call("Delete the touching shift", "DELETE", f"/api/v1/shift?shift_id={C}", OWNER)
call("Delete the shift on the member's van", "DELETE", f"/api/v1/shift?shift_id={ENV['shift_v5']}", OWNER)
call("Delete the shift on the member's car", "DELETE", f"/api/v1/shift?shift_id={ENV['shift_v6']}", OWNER)
# the shift built with its way back is deleted like any other, the return on its own
call("Delete the return shift", "DELETE", f"/api/v1/shift?shift_id={ENV['return_shift']}", OWNER)
call("Delete the shift the return belonged to", "DELETE", f"/api/v1/shift?shift_id={ENV['return_outbound']}", OWNER)
call("Vehicles only member takes a vehicle out", "DELETE", f"/api/v1/pickdrop/vehicle/offer?vehicle_id={V5}", DRV3)
call("Take the last vehicle of a vehicles only member out (refused)", "DELETE",
     f"/api/v1/pickdrop/vehicle/offer?vehicle_id={V6}", DRV3,
     expect=400, note="they belong through their vehicles, they leave the service instead")
call("Vehicles only member leaves the service", "DELETE", "/api/v1/pickdrop/leave", DRV3)
call("Driver leaves the service", "DELETE", "/api/v1/pickdrop/leave", DRV2)
call("Delete shift", "DELETE", f"/api/v1/shift?shift_id={A}", OWNER)
r = call("Shift history", "GET", "/api/v1/shift/history?page=1", OWNER)
check("Deleted shifts stay in the history", any(x["id"] == A and x.get("deletedAt") for x in (data(r, "shifts") or [])))
call("Trips of the service", "GET", "/api/v1/shift/service/trips?page=1", OWNER)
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
r = call("Trips after disabling the service", "GET", "/api/v1/shift/service/trips?status=completed&page=1", OWNER,
         note="the owner keeps reading the trips of the service they last ran; pass service_id for an older one")
check("A disabled service's trips are still readable", T in ids_of(data(r, "trips"), "shiftId"))
call("Another driver reads its trips by id (refused)", "GET", f"/api/v1/shift/service/trips?page=1&service_id={S}", DRV2,
     expect=400, note="only the owner of a service reads its trips")
section("RIDE CODE GUESSING")
# a ride's code is six digits, so a ride takes only so many wrong codes an hour before
# booking it with a code is paused, whoever asks and whatever number they give. Right
# codes never use the allowance up, and a burst of parallel guesses is held to it too.
import threading


def code_ride(start, end):
    r = call(f"Offer a ride {start}", "POST", "/api/v1/ride/create", OWNER,
             {"startDatetime": f"{D_RIDE} {start}:00", "estimatedEndDatetime": f"{D_RIDE} {end}:00", "numberOfSeats": 3,
              "startLocation": "Saddar", "endLocation": "Blue Area", "routePoints": [], "fare": 200,
              "routeDetails": "Murree Road", "vehicleId": V1, "makeTemplate": False, "isRecurring": False,
              "frequency": 1, "period": 1, "daysOfWeek": [1]})
    ride = data(r, "id")
    return ride, data(call(f"The driver reads the code of the {start} ride", "GET", f"/api/v1/ride?ride_id={ride}", OWNER),
                      "ride", "code")


def post_status(path, token, body):
    """One POST that is not recorded, for the guesses the collection does not show."""
    req = urllib.request.Request(BASE + path, data=json.dumps(body).encode(), method="POST")
    req.add_header("Content-Type", "application/json")
    req.add_header("Authorization", "Bearer " + token)
    try:
        with urllib.request.urlopen(req, timeout=25) as r:
            return r.status
    except urllib.error.HTTPError as e:
        return e.code


def guess(ride, n, code="000000", label=None):
    # 000000 is never a code, they are drawn from 100000-999999
    body = {"rideId": ride, "name": "Guesser", "mobileNumber": f"+92300{SUF}{n % 10}", "seats": 1, "code": code}
    if label:
        return call(label, "POST", "/api/v1/passenger/seat/book", OPEN_TOKEN, body, expect=400)
    return post_status("/api/v1/passenger/seat/book", OPEN_TOKEN, body)


CODE_RIDE, CODE = code_ride("18:00", "19:00")
for n in range(8):
    guess(CODE_RIDE, n)
r = guess(CODE_RIDE, 8, label="A wrong code is refused like any other refusal")
check("A wrong code is not told apart from a full ride", r.get("message") == "This ride cannot be booked, it is full, no longer available or the code is wrong",
      str(r.get("message")))
call("A rider with the right code still books after nine wrong ones", "POST", "/api/v1/passenger/seat/book", OPEN_TOKEN,
     {"rideId": CODE_RIDE, "name": "Right Code", "mobileNumber": f"+92301{SUF}1", "seats": 1, "code": CODE},
     note="a right code gives its attempt back, only wrong codes use up the ride's allowance")
guess(CODE_RIDE, 9, label="The tenth wrong code pauses booking the ride with a code")
r = call("The right code while booking is paused (refused)", "POST", "/api/v1/passenger/seat/book", OPEN_TOKEN,
         {"rideId": CODE_RIDE, "name": "Late Rider", "mobileNumber": f"+92301{SUF}2", "seats": 1, "code": CODE},
         expect=429, note="the pause holds for every code, the right one too, so guessing on cannot find it")
check("The pause says what to do", "Ask the driver to book your seat" in str(r.get("message")), str(r.get("message")))
check("The driver hears that booking with the code is paused",
      await_notification(OWNER, "Ride Code Paused", None, kind="ride_code_locked"))
call("The driver still books a rider while the code is paused", "POST", "/api/v1/driver/seat/book", OWNER,
     {"rideId": CODE_RIDE, "name": "Phone Caller", "mobileNumber": f"+92301{SUF}3", "code": CODE, "seats": 1, "isBook": True},
     note="booking a rider themselves is the driver's way round a pause, it never counts against the code")

BURST_RIDE, BURST_CODE = code_ride("20:00", "21:00")
statuses = []
lock = threading.Lock()


def burst_guess(n):
    status = guess(BURST_RIDE, n)
    with lock:
        statuses.append(status)


threads = [threading.Thread(target=burst_guess, args=(n,)) for n in range(30)]
for t in threads:
    t.start()
for t in threads:
    t.join()
check("Thirty wrong codes at once: only ten reach the code, the rest are held back",
      statuses.count(400) == 10 and statuses.count(429) == 20, f"400: {statuses.count(400)}, 429: {statuses.count(429)}")

section("VERIFIED BADGE")
# a driver asks to be verified, an admin approves, rejects or later revokes, and the
# badge follows from the approved requests
r = call("Verification · status before applying", "GET", "/api/v1/driver/verification", OWNER)
check("A new driver is not verified and may apply", data(r, "verified") is False and data(r, "canApply") is True,
      json.dumps(r.get("data"))[:200])
call("Verification · a passenger cannot ask (refused)", "POST", "/api/v1/driver/verification", P1, {}, expect=403)
call("Verification · an unknown kind (refused)", "POST", "/api/v1/driver/verification", OWNER, {"kind": "kyc"}, expect=400)
r = call("Verification · apply", "POST", "/api/v1/driver/verification", OWNER, {"message": "Please verify me"})
VER_REQ = data(r, "request", "id")
check("The request waits for an admin", data(r, "request", "status") == "pending" and data(r, "canApply") is False,
      json.dumps(r.get("data"))[:200])
call("Verification · apply again while one waits (refused)", "POST", "/api/v1/driver/verification", OWNER, {}, expect=400)
call("Verification · withdraw somebody else's request (refused)", "DELETE",
     f"/api/v1/driver/verification?request_id={VER_REQ}", DRV2, expect=400)

r = call("Verification · admin lists the waiting requests", "GET", "/api/v1/admin/verifications", adm)
check("The console lists it with who is asking",
      any(x.get("id") == VER_REQ and x.get("userMobile") for x in (data(r, "verifications") or [])),
      json.dumps(r.get("data"))[:200])
call("Verification · list with an unknown status (refused)", "GET", "/api/v1/admin/verifications?status=nope", adm, expect=400)
call("Verification · a driver cannot reach the console list (refused)", "GET", "/api/v1/admin/verifications", OWNER, expect=403)

r = call("Verification · withdraw", "DELETE", f"/api/v1/driver/verification?request_id={VER_REQ}", OWNER)
check("A withdrawn request lets the driver apply again", data(r, "request", "status") == "withdrawn" and data(r, "canApply") is True,
      json.dumps(r.get("data"))[:200])
call("Verification · withdraw twice (refused)", "DELETE", f"/api/v1/driver/verification?request_id={VER_REQ}", OWNER, expect=400)
call("Verification · approve a withdrawn request (refused)", "PATCH", f"/api/v1/admin/verification?request_id={VER_REQ}", adm,
     {"action": "approve"}, expect=400)

r = call("Verification · apply again", "POST", "/api/v1/driver/verification", OWNER, {})
VER_REQ = data(r, "request", "id")
call("Verification · reject without a reason (refused)", "PATCH", f"/api/v1/admin/verification?request_id={VER_REQ}", adm,
     {"action": "reject"}, expect=400)
call("Verification · an unknown action (refused)", "PATCH", f"/api/v1/admin/verification?request_id={VER_REQ}", adm,
     {"action": "maybe"}, expect=400)
call("Verification · reject", "PATCH", f"/api/v1/admin/verification?request_id={VER_REQ}", adm,
     {"action": "reject", "note": "The photo is not clear, please apply again"})
r = call("Verification · status after a rejection", "GET", "/api/v1/driver/verification", OWNER)
check("The driver sees the reason and may try again",
      data(r, "request", "status") == "rejected" and data(r, "request", "reviewNote") and data(r, "canApply") is True,
      json.dumps(r.get("data"))[:200])
call("Verification · answer a rejected request again (refused)", "PATCH", f"/api/v1/admin/verification?request_id={VER_REQ}", adm,
     {"action": "approve"}, expect=400)
check("The driver hears the decision", await_notification(OWNER, "Verification Update", None, kind="verification_decision"))

r = call("Verification · apply once more", "POST", "/api/v1/driver/verification", OWNER, {})
VER_REQ = data(r, "request", "id")
call("Verification · approve", "PATCH", f"/api/v1/admin/verification?request_id={VER_REQ}", adm, {"action": "approve"})
r = call("Verification · status once verified", "GET", "/api/v1/driver/verification", OWNER)
check("The driver is verified, with a date, and cannot apply",
      data(r, "verified") is True and data(r, "verifiedAt") and data(r, "canApply") is False, json.dumps(r.get("data"))[:200])
call("Verification · apply while verified (refused)", "POST", "/api/v1/driver/verification", OWNER, {}, expect=400)
r = call("Verification · the badge on the driver's info", "GET", "/api/v1/driver/info", OWNER)
check("/driver/info carries the badge", data(r, "driverDetails", "verified") is True, json.dumps(r.get("data"))[:200])
r = call("Verification · the badge on the account", "GET", "/api/v1/user/info", OWNER)
check("/user/info carries the badge", data(r, "user", "driver", "verified") is True, json.dumps(r.get("data"))[:200])
r = call("Verification · the badge on the console's drivers", "GET", "/api/v1/admin/drivers", adm)
check("The console's driver list carries the badge",
      any(x.get("id") == ENV["owner_id"] and x.get("verified") is True for x in (data(r, "drivers") or [])),
      json.dumps(r.get("data"))[:200])
r = call("Verification · admin lists approved requests", "GET", "/api/v1/admin/verifications?status=approved&kind=identity", adm)
check("The approved list carries it",
      any(x.get("id") == VER_REQ for x in (data(r, "verifications") or [])), json.dumps(r.get("data"))[:200])

call("Verification · revoke without a reason (refused)", "PATCH", f"/api/v1/admin/verification?request_id={VER_REQ}", adm,
     {"action": "revoke"}, expect=400)
call("Verification · revoke", "PATCH", f"/api/v1/admin/verification?request_id={VER_REQ}", adm,
     {"action": "revoke", "note": "The licence on file has expired"})
r = call("Verification · status after a revoke", "GET", "/api/v1/driver/verification", OWNER)
check("The badge is gone and the driver may apply again",
      data(r, "verified") is False and data(r, "request", "status") == "revoked" and data(r, "canApply") is True,
      json.dumps(r.get("data"))[:200])
call("Verification · revoke twice (refused)", "PATCH", f"/api/v1/admin/verification?request_id={VER_REQ}", adm,
     {"action": "revoke", "note": "again"}, expect=400)
r = call("Verification · apply after a revoke", "POST", "/api/v1/driver/verification", OWNER, {})
call("Verification · approve again", "PATCH", f"/api/v1/admin/verification?request_id={data(r, 'request', 'id')}", adm,
     {"action": "approve"})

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
