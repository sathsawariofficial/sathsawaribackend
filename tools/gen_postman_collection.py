import json
import os
import re
from datetime import datetime, timedelta, timezone

BASE = "{{base-url}}"
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
# the responses captured by tools/flow_test.py against a live server
RECORDED_PATH = os.path.join(ROOT, ".sath", "responses.json")

# dates the bodies start from, editable as collection variables
PKT_TODAY = (datetime.now(timezone.utc) + timedelta(hours=5)).date()
START_DATE = (PKT_TODAY + timedelta(days=2)).isoformat()
END_DATE = (PKT_TODAY + timedelta(days=16)).isoformat()
RIDE_DATE = (PKT_TODAY + timedelta(days=10)).isoformat()


def url(path, query=None):
    segs = [s for s in path.strip("/").split("/") if s]
    u = {"raw": BASE + "/" + "/".join(segs), "host": [BASE], "path": segs}
    if query:
        u["raw"] += "?" + "&".join(f"{q['key']}={q['value']}" for q in query if not q.get("disabled"))
        u["query"] = query
    return u


def q(key, value, disabled=False):
    d = {"key": key, "value": value}
    if disabled:
        d["disabled"] = True
    return d


def at(name, lat, lng, time):
    return {"location": name, "lat": lat, "lng": lng, "time": time}


BAHRIA = ("Bahria Town Phase 4", 33.5121, 73.0951)
DHA = ("DHA Phase 2", 33.5350, 73.1350)
ROOTS = ("Roots School F-8", 33.7101, 73.0441)
MARKAZ = ("F-8 Markaz", 33.7090, 73.0400)
G11 = ("G-11 Markaz", 33.6680, 72.9980)
BLUE = ("Blue Area", 33.7100, 73.0600)


# Real responses captured by driving the whole product against a live database
# (tools/flow_test.py). Keyed by the label used there, so an example is never invented.
try:
    with open(RECORDED_PATH) as _f:
        RECORDED = {r["label"]: r for r in json.load(_f)["results"]}
except Exception:
    RECORDED = {}

# pictures, ride edits, basic info and mobile change, from tools/profile_test.py
try:
    with open(os.path.join(ROOT, ".sath", "profile_responses.json")) as _f:
        RECORDED.update({r["label"]: r for r in json.load(_f)["results"]})
except Exception:
    pass

# the admin console's own recording, from tools/admin_console_test.py
try:
    with open(os.path.join(ROOT, ".sath", "admin_console_responses.json")) as _f:
        RECORDED.update({r["label"]: r for r in json.load(_f)["results"]})
except Exception:
    pass


# the agent system, from tools/agent_test.py
try:
    with open(os.path.join(ROOT, ".sath", "agent_responses.json")) as _f:
        RECORDED.update({r["label"]: r for r in json.load(_f)["results"]})
except Exception:
    pass

# the admin portal API (detail pages, actions, reports, documents), from tools/admin_portal_test.py
try:
    with open(os.path.join(ROOT, ".sath", "admin_portal_responses.json")) as _f:
        RECORDED.update({r["label"]: r for r in json.load(_f)["results"]})
except Exception:
    pass


# chat groups, polls and shifts built from polls, from tools/chat_test.py
try:
    with open(os.path.join(ROOT, ".sath", "chat_responses.json")) as _f:
        _chat = json.load(_f)["results"]
    for _r in _chat:
        _r["request"] = _r.pop("body", None)
    RECORDED.update({r["label"]: r for r in _chat})
except Exception:
    pass


# the chat of a carpool ride, from tools/ride_chat_test.py
try:
    with open(os.path.join(ROOT, ".sath", "ride_chat_responses.json")) as _f:
        _ride_chat = json.load(_f)["results"]
    for _r in _ride_chat:
        _r["request"] = _r.pop("body", None)
    RECORDED.update({r["label"]: r for r in _ride_chat})
except Exception:
    pass


def example(label):
    """Build a postman saved-response block out of one recorded call."""
    rec = RECORDED.get(label)
    if not rec:
        return None

    status_text = {200: "OK", 302: "Found", 400: "Bad Request", 401: "Unauthorized"}.get(rec["status"], "Response")
    name = ("SUCCESS" if rec["status"] in (200, 302) else "ERROR") + " · " + label
    if rec.get("note"):
        name += " · " + rec["note"][:70]

    original = {
        "method": rec["method"],
        "header": [{"key": k, "value": v} for k, v in (rec.get("headers") or {}).items()],
        "url": url(rec["path"].split("?")[0],
                   [q(k, v) for k, v in (
                       [kv.split("=", 1) for kv in rec["path"].split("?", 1)[1].split("&")]
                       if "?" in rec["path"] else [])]),
    }
    request = rec.get("request")
    if isinstance(request, dict) and rec["path"].startswith("/api/v1/admin/login"):
        # an admin's credentials never travel with the collection, not even a test one
        request = dict(request, username="{{admin_username}}", password="{{admin_password}}")
    if request is not None:
        original["body"] = {
            "mode": "raw",
            "raw": json.dumps(request, indent=4),
            "options": {"raw": {"language": "json"}},
        }

    return {
        "name": name,
        "originalRequest": original,
        "status": status_text,
        "code": rec["status"],
        "_postman_previewlanguage": "json",
        "header": [{"key": "Content-Type", "value": "application/json; charset=utf-8"}],
        "cookie": [],
        # a session token is a credential, so examples show its shape, never a real one
        "body": re.sub(r"eyJ[\w-]+\.[\w-]+\.[\w-]+", "eyJhbGciOi...(session token)", json.dumps(rec["response"], indent=4)),
    }


def req(name, method, path, token, body=None, query=None, tests=None, desc=None, examples=None, headers=None,
        prerequest=None, form=None):
    """One request. examples are the flow_test labels whose recorded responses it
    carries, typically the success plus the refusals that prove its rules. A body value
    written "{{num:var}}" goes out as the bare number held in var, not as a string."""
    r = {
        "auth": {"type": "bearer", "bearer": [{"key": "token", "value": "{{" + token + "}}", "type": "string"}]},
        "method": method,
        "header": [{"key": k, "value": v, "type": "text"} for k, v in (headers or {}).items()],
        "url": url(path, query),
    }
    if body is not None:
        r["body"] = {
            "mode": "raw",
            "raw": re.sub(r'"\{\{num:(\w+)\}\}"', r"{{\1}}", json.dumps(body, indent=4)),
            "options": {"raw": {"language": "json"}},
        }
    if form is not None:
        # a multipart form: text fields as given, a picture as a file the sender picks
        r["body"] = {"mode": "formdata", "formdata": [
            {"key": k, "type": "file", "src": []} if v is None else {"key": k, "value": v, "type": "text"}
            for k, v in form.items()]}
    if desc:
        r["description"] = desc

    saved = []
    for label in (examples or [name]):
        block = example(label)
        if block:
            saved.append(block)

    item = {"name": name, "request": r, "response": saved}
    events = []
    if prerequest:
        events.append({
            "listen": "prerequest",
            "script": {"exec": prerequest, "type": "text/javascript", "packages": {}},
        })
    if tests:
        events.append({
            "listen": "test",
            "script": {"exec": tests, "type": "text/javascript", "packages": {}},
        })
    if events:
        item["event"] = events
    return item


def save(var, expr, label=None):
    return [
        "const r = pm.response.json();",
        f"if (r.data && ({expr}) !== undefined && ({expr}) !== null) {{",
        f'    pm.environment.set("{var}", {expr});',
        f'    console.log("{label or var} saved:", {expr});',
        "} else {",
        f'    console.error("{var} not found in response");',
        "}",
    ]


def save_from_list(var, list_expr, match_field, match_var, value_field):
    """Picks one row out of a list response by an id already in the environment."""
    return [
        "const r = pm.response.json();",
        f"const rows = (r.data && {list_expr}) || [];",
        f'const row = rows.find(x => x.{match_field} === pm.environment.get("{match_var}"));',
        "if (row) {",
        f'    pm.environment.set("{var}", row.{value_field});',
        f'    console.log("{var} saved:", row.{value_field});',
        "} else {",
        f'    console.error("{var} not found in response");',
        "}",
    ]


def driver_account(prefix, label, name, mobile, device, pin, session_var, id_var, otp_var):
    return [
        req(f"{prefix} · Register", "POST", "/api/v1/user/register/driver", "open_token",
            body={"deviceId": device, "mobile": mobile, "name": name, "password": "Golang@12122", "gender": "male"},
            tests=save(otp_var, "r.data.tempOTP"), examples=[f"Register {label}"]),
        req(f"{prefix} · Verify OTP", "POST", "/api/v1/otp/verify", "open_token",
            body={"mobile": mobile, "otp": "{{" + otp_var + "}}", "operation": "ACTIVATE_ROLE_DRIVER"},
            examples=["Verify driver otp" if label == "owner driver" else "Verify driver 2 otp"]),
        req(f"{prefix} · Login", "POST", "/api/v1/user/login", "open_token",
            body={"deviceId": device, "mobile": mobile, "password": "Golang@12122", "fcm": "<device fcm token>"},
            desc=("One login for the whole platform; what comes back lists every role the account holds. Send "
                  "role to narrow the token to one of them.\n\n"
                  "Send fcm to register this phone for push. The token is taken off any other account that held "
                  "it, so a shared phone only ever reaches whoever signed in last, and it is cleared again on "
                  "logout — so the app should send it on every login, not only the first."),
            tests=save(session_var, "r.data.sessionId") + save(id_var, "r.data.user.id"),
            examples=["Login owner driver" if label == "owner driver" else "Login second driver"]),
        req(f"{prefix} · Set Pin", "POST", "/api/v1/driver/pin", session_var,
            body={"pin": pin}, headers={"Content-Type": "application/json"}, examples=["Set pin" if label == "owner driver" else "Second driver pin"]),
    ]


def passenger_account(prefix, name, gender, mobile, device, session_var, id_var, otp_var):
    return [
        req(f"{prefix} · Register", "POST", "/api/v1/user/register/passenger", "open_token",
            body={"deviceId": device, "mobile": mobile, "name": name, "gender": gender, "password": "Golang@12122"},
            tests=save(otp_var, "r.data.tempOTP"), examples=[f"Register passenger {name}"]),
        req(f"{prefix} · Verify OTP", "POST", "/api/v1/otp/verify", "open_token",
            body={"mobile": mobile, "otp": "{{" + otp_var + "}}", "operation": "ACTIVATE_ROLE_PASSENGER"},
            examples=[f"Verify passenger {name} otp"]),
        req(f"{prefix} · Login", "POST", "/api/v1/user/login", "open_token",
            body={"deviceId": device, "mobile": mobile, "password": "Golang@12122"},
            tests=save(session_var, "r.data.sessionId") + save(id_var, "r.data.user.id"),
            examples=[f"Login passenger {name}"]),
    ]


# ---------------------------------------------------------------- 0 admin ----
admin = {"name": "0 · Admin Console", "item": [
    req("Admin Login", "POST", "/api/v1/admin/login", "open_token",
        body={"username": "{{admin_username}}", "password": "{{admin_password}}"},
        desc=("Set admin_username and admin_password in your environment; the collection never carries them.\n\n"
              "THE OPEN TOKEN is only for login and the public endpoints (register, OTP, get-in-touch, app config). "
              "Every other /admin route needs the sessionId this returns and answers 401 to the open token. "
              "A session that is invalid or expired is a 401, a missing permission is a 403."),
        tests=save("admin_session", "r.data.sessionId"), examples=["Admin login", "Admin · login (open token)"]),

    req("Platform Overview", "GET", "/api/v1/admin/overview", "admin_session",
        desc=("Drivers, passengers, vehicles, carpool rides, Pick & Drop services and shifts, each as a total "
              "with the live slice of it, plus advertisements, open shift requests and join requests still "
              "waiting on a decision. Pick & Drop stays run by each service's owner, the admin only ever looks."),
        examples=["Admin overview (populated)", "Admin overview"]),

    req("List Passengers", "GET", "/api/v1/admin/passengers", "admin_session",
        query=[q("page", "1"), q("search", "", True), q("status", "", True)],
        desc="search matches the name or the mobile number, status filters active, inactive or pending.",
        examples=["Admin list passengers"]),

    req("Passenger Profile", "GET", "/api/v1/admin/passenger", "admin_session",
        query=[q("passenger_id", "{{passenger1_id}}")], examples=["Admin passenger profile"]),

    req("Suspend A Passenger", "PATCH", "/api/v1/admin/passenger/status", "admin_session",
        query=[q("passenger_id", "{{passenger3_id}}")], body={"status": "inactive"},
        desc=("A suspended account cannot log in, nothing it was part of is destroyed. Send active to restore it.\n\n"
              "A suspended passenger is taken off every active shift, the seats are given back and each owner "
              "is told. Their memberships stay, so after restoring them an owner can seat them again.\n\n"
              "Only an admin can lift the suspension: the passenger cannot switch the role back on or register it again."),
        examples=["Admin suspend passenger", "Suspended passenger's session is refused",
                  "Suspended passenger cannot log in", "Admin restore passenger",
                  "Admin suspends a passenger who rides a shift", "The shift after its passenger was suspended"]),

    req("Suspend A Driver", "PATCH", "/api/v1/admin/driver/status", "admin_session",
        query=[q("driver_id", "{{driver2_id}}")], body={"status": "inactive"},
        desc=("A suspended driver's shifts stay as they are, the owner of each is told to assign another driver, "
              "and the shift reads driverSuspended true until the driver is restored or replaced.\n\n"
              "Only an admin can lift the suspension: the driver cannot switch the role back on or register it again."),
        examples=["Admin suspend driver", "A shift whose driver is suspended", "Admin restore driver"]),

    req("Delete A Driver", "DELETE", "/api/v1/admin/driver", "admin_session",
        query=[q("driver_id", "{{owner_id}}")],
        desc="Refused while the driver owns a Pick & Drop service or drives an active shift.",
        examples=["Delete a driver who owns a service (refused)", "Admin · delete driver"]),

    req("Delete A Passenger", "DELETE", "/api/v1/admin/passenger", "admin_session",
        query=[q("passenger_id", "{{passenger3_id}}")],
        desc=("Archives the account, takes it off its active shifts, ends its Pick & Drop membership and "
              "archives its availability and shift requests. Its travel history stays."),
        examples=["Admin deletes a passenger"]),

    req("List Vehicles", "GET", "/api/v1/admin/vehicles", "admin_session",
        query=[q("page", "1"), q("limit", "20", True), q("search", "", True), q("status", "", True), q("driver_id", "", True)],
        tests=save("portal_vehicle_id", "r.data.vehicles[0].id"),
        desc=("Needs vehicles.view. Answers vehicles, totalPages, totalCount, page and limit. search matches the number, "
              "the make and model, the owner's name and mobile. status is active, inactive, blocked or restricted."),
        examples=["Admin · vehicles list"]),
    req("List Drivers", "GET", "/api/v1/admin/drivers", "admin_session",
        query=[q("page", "1"), q("limit", "20", True), q("search", "", True), q("status", "", True), q("verified", "", True)],
        tests=save("portal_driver_id", "r.data.drivers[0].id"),
        desc=("Needs users.view. Answers drivers, totalPages, totalCount, page and limit. Every row carries verified "
              "and userId. status is active or inactive (suspended), verified is true or false, search matches name, "
              "mobile and vehicle number. An empty result is 200 with an empty list."),
        examples=["Admin · drivers list"]),
    req("List Rides", "GET", "/api/v1/admin/rides", "admin_session",
        query=[q("page", "1"), q("limit", "20", True), q("search", "", True), q("status", "", True), q("driver_id", "", True),
               q("start_date", "", True), q("end_date", "", True)],
        tests=save("portal_ride_id", "r.data.rides[0].id"),
        desc=("Needs rides.view. status is active, completed or cancelled. Keys are camelCase "
              "(startLocation, startDatetime, numberOfSeats ...). Cancelled rides are listed too."),
        examples=["Admin · rides list"]),

    req("Broadcast A Notification", "POST", "/api/v1/admin/broadcast", "admin_session",
        body={"userType": "driver", "title": "Fare update", "message": "Fares are unchanged this month",
              "notificationType": "information"},
        desc=("userType is the role the broadcast goes to, driver or passenger, spelled out rather than "
              "numbered so a role added later needs no new number. notificationType is information or marketing. "
              "Needs broadcast.send. scheduleAt (optional, an ISO time in the future, at most 90 days out) holds the "
              "push back until then; Broadcast History shows it unsent and Cancel A Broadcast takes it back."),
        examples=["Admin broadcasts a notification", "Console · schedule a broadcast", "Console · past schedule refused",
                  "Console · finance is refused a broadcast"]),

    req("Post An Announcement", "POST", "/api/v1/admin/announcement", "admin_session",
        body={"title": "Eid holiday hours", "message": "Reduced service Eid week", "type": "general", "link": ""},
        desc=("Shows up on GET /api/v1/announcements, the public board every app reads on launch. Needs "
              "broadcast.send. scheduleAt (optional, future) keeps it off the board until then."),
        examples=["Admin posts an announcement", "Console · schedule an announcement"]),

    req("Get-In-Touch Requests", "GET", "/api/v1/admin/approach", "admin_session",
        query=[q("type", "contact", True), q("handled", "false", True), q("search", "", True), q("page", "1")],
        tests=save("approch_id", "r.data.approaches[0].id"),
        desc=("Submissions from the public get-in-touch form. Needs complaints.view. The key is approaches; the old "
              "path /admin/approch answers the same. type is contact or complain, handled is true or false. "
              "Each row has id, name, number, email, message, type, handled, handledBy, handledAt, handledNote, complaintId."),
        examples=["Admin · get-in-touch list"]),

    req("List Pick & Drop Services", "GET", "/api/v1/admin/pickdrop/services", "admin_session",
        query=[q("page", "1"), q("search", "", True), q("status", "", True)],
        desc=("Every service on the platform, active or disabled, with the same roster counts an owner sees on "
              "their own. Read only — Pick & Drop stays run by each service's owner."),
        examples=["Admin lists every Pick & Drop service", "Admin searches services by name"]),
    req("Pick & Drop Service Detail", "GET", "/api/v1/admin/pickdrop/service", "admin_session",
        query=[q("service_id", "{{service_id}}")],
        desc="The service, its full roster breakdown (approved by kind, pending, vehicles-only counted apart), and every active shift it runs.",
        examples=["Admin reads one service", "Read a service that does not exist (refused)"]),
    req("List Advertisements", "GET", "/api/v1/admin/pickdrop/advertisements", "admin_session",
        query=[q("page", "1"), q("search", "", True)],
        examples=["Admin lists advertisements"]),
    req("List Shifts", "GET", "/api/v1/admin/shifts", "admin_session",
        query=[q("page", "1"), q("search", "", True), q("day_of_week", "", True),
               q("start_time", "", True), q("end_time", "", True), q("status", "", True)],
        desc="Every shift on the platform, in any service, filtered exactly like the owner's own shift search. status is active, completed or all (default all).",
        examples=["Admin lists every shift on the platform", "Admin searches shifts by service name"]),
    req("List Open Shift Requests", "GET", "/api/v1/admin/shift/requests", "admin_session",
        query=[q("page", "1"), q("search", "", True), q("day_of_week", "", True),
               q("start_time", "", True), q("end_time", "", True)],
        desc="Every rider requirement not yet met by a shift, addressed to one service or still open to any of them.",
        examples=["Admin lists open shift requests"]),
]}

# ------------------------------------------------------------- 1 accounts ----
accounts = {"name": "1 · Accounts", "item": (
    driver_account("Owner Driver", "owner driver", "Owner Driver", "+923400000001", "flow", "121212",
                   "owner_session", "owner_id", "owner_otp") + [
        req("Owner Driver · Profile", "GET", "/api/v1/driver/info", "owner_session", examples=["Driver profile"]),
        req("Owner Driver · Register Vehicle (7 seats)", "POST", "/api/v1/vehicle/register", "owner_session",
            body={"vehicleNumber": "PD-0001A", "vehicleInfo": "Hiace van", "numberOfSeats": 7,
                  "hasAC": True, "hasHeating": False, "pin": "121212"},
            tests=save("vehicle_id", "r.data.vehicleId"),
            desc=("The car's picture can go with this request: send it as multipart/form-data with the same fields "
                  "(hasAC, numberOfSeats and the rest as text) plus the file in the field picture, which is how the "
                  "app registers a car it has just photographed. JSON without a picture still works, and the "
                  "picture is optional. JPEG, PNG or WebP, at most 5 MB, checked by its content. The answer's "
                  "picture is the address to show; a picture for a car that was not registered is thrown away. "
                  "Use Register Vehicle With A Picture in folder 16 for the form version.\n\n"
                  "A vehicle needs a seat count before it can go on a shift, and a ride can never offer more seats than it has. "
                  "The number is kept trimmed, spaces collapsed and upper case, and a plate another live vehicle "
                  "already has, in any case or spacing, is refused."),
            examples=["Register vehicle (7 seats)", "Register a plate that differs only in case and spacing (refused)",
                      "Register the same plate without its hyphen (refused)", "Register a vehicle with no seat count"]),
        req("Owner Driver · Register Small Vehicle (1 seat)", "POST", "/api/v1/vehicle/register", "owner_session",
            body={"vehicleNumber": "PD-0001C", "vehicleInfo": "Mehran", "numberOfSeats": 1,
                  "hasAC": False, "hasHeating": False, "pin": "121212"},
            tests=save("vehicle3_id", "r.data.vehicleId"), examples=["Register small vehicle (1 seat)"]),
        req("Owner Driver · Get Vehicles", "GET", "/api/v1/vehicle/", "owner_session", examples=["Get vehicles"]),
        req("Update Vehicle (seats / number)", "PATCH", "/api/v1/vehicle/update", "owner_session",
            body={"vehicleId": "{{vehicle_id}}", "numberOfSeats": 8, "hasAC": True, "hasHeating": False, "pin": "121212"},
            desc=("Every active shift on the vehicle takes the new seat count, and the vehicle cannot drop below "
                  "the passengers an active shift already carries in it. A shift is named after its vehicle, so "
                  "a new vehicleNumber renames its active shifts and their upcoming trips. Retiring it "
                  "(status inactive) is refused while it is on an active shift or a ride of it has seats booked."),
            examples=["Grow the vehicle", "Shrink the vehicle under a seated shift (refused)", "Rename the vehicle",
                      "Driver · Retire a vehicle whose ride has a booked seat (refused)"]),
    ] +
    driver_account("Second Driver", "second driver", "Second Driver", "+923400000002", "flow2", "131313",
                   "driver2_session", "driver2_id", "driver2_otp") + [
        req("Second Driver · Register Vehicle (4 seats)", "POST", "/api/v1/vehicle/register", "driver2_session",
            body={"vehicleNumber": "PD-0001B", "vehicleInfo": "Corolla", "numberOfSeats": 4,
                  "hasAC": True, "hasHeating": True, "pin": "131313"},
            tests=save("vehicle2_id", "r.data.vehicleId"), examples=["Register second vehicle"]),
        req("Second Driver · Register Another Vehicle", "POST", "/api/v1/vehicle/register", "driver2_session",
            body={"vehicleNumber": "PD-0001D", "vehicleInfo": "Cultus", "numberOfSeats": 4,
                  "hasAC": True, "hasHeating": False, "pin": "131313"},
            tests=save("vehicle4_id", "r.data.vehicleId"), examples=["Register fourth vehicle"]),
        req("Vehicle Owner · Register", "POST", "/api/v1/user/register/driver", "open_token",
            body={"deviceId": "flow3", "mobile": "+923400000006", "name": "Vehicle Owner",
                  "password": "Golang@12122", "gender": "male"},
            tests=save("driver3_otp", "r.data.tempOTP"),
            desc="A driver who will join a service with their vehicles only.",
            examples=["Register vehicle owner"]),
        req("Vehicle Owner · Verify OTP", "POST", "/api/v1/otp/verify", "open_token",
            body={"mobile": "+923400000006", "otp": "{{driver3_otp}}", "operation": "ACTIVATE_ROLE_DRIVER"},
            examples=["Verify vehicle owner otp"]),
        req("Vehicle Owner · Login", "POST", "/api/v1/user/login", "open_token",
            body={"deviceId": "flow3", "mobile": "+923400000006", "password": "Golang@12122"},
            tests=save("driver3_session", "r.data.sessionId") + save("driver3_id", "r.data.driver.id"),
            examples=["Login vehicle owner"]),
        req("Vehicle Owner · Set Pin", "POST", "/api/v1/driver/pin", "driver3_session",
            body={"pin": "141414"}, headers={"Content-Type": "application/json"}, examples=["Vehicle owner pin"]),
        req("Vehicle Owner · Register A Van", "POST", "/api/v1/vehicle/register", "driver3_session",
            body={"vehicleNumber": "PD-0001E", "vehicleInfo": "Hiace van", "numberOfSeats": 10,
                  "hasAC": True, "hasHeating": False, "pin": "141414"},
            tests=save("vehicle5_id", "r.data.vehicleId"), examples=["Vehicle owner registers a van"]),
        req("Vehicle Owner · Register A Car", "POST", "/api/v1/vehicle/register", "driver3_session",
            body={"vehicleNumber": "PD-0001F", "vehicleInfo": "Corolla", "numberOfSeats": 4,
                  "hasAC": True, "hasHeating": True, "pin": "141414"},
            tests=save("vehicle6_id", "r.data.vehicleId"), examples=["Vehicle owner registers a car"]),
    ] +
    passenger_account("Passenger 1", "Ayesha", "female", "+923400000003", "p1",
                      "passenger_session", "passenger1_id", "passenger1_otp") +
    passenger_account("Passenger 2", "Bilal", "male", "+923400000004", "p2",
                      "passenger2_session", "passenger2_id", "passenger2_otp") +
    passenger_account("Passenger 3", "Sana", "female", "+923400000005", "p3",
                      "passenger3_session", "passenger3_id", "passenger3_otp") + [
        req("Passenger · Profile", "GET", "/api/v1/user/info", "passenger_session", examples=["Passenger profile"]),
        req("Passenger · Forgot Password", "GET", "/api/v1/user/password/forgot", "open_token",
            query=[q("mobile_number", "%2B923400000003")], examples=["Passenger forgot password"]),
        req("My Roles", "GET", "/api/v1/user/roles", "owner_session",
            desc="Every role the signed in account holds, with each role's own status.",
            examples=["Roles the owner holds"]),
        req("Add A Role To My Account", "POST", "/api/v1/user/role", "owner_session",
            body={"role": "passenger"},
            tests=save("owner_session", "r.data.sessionId"),
            desc=("Picks up another role on the account already signed in. There is one account per mobile "
                  "number, so a driver who wants to ride does not register again, they add the role here. "
                  "The response carries a new sessionId listing every active role, the new one included: "
                  "use it from here on. The session held before still works but lists the old roles, so "
                  "it is refused (403) on the new role's routes. Only driver and passenger can be asked "
                  "for; an admin is made by another admin."),
            examples=["Owner picks up the passenger role",
                      "The session from before the new role cannot reach passenger routes (refused)",
                      "The new session reaches passenger routes straight away",
                      "Picking up a role twice (refused)"]),
        req("Passenger · Logout", "GET", "/api/v1/user/logout", "passenger_session",
            desc=("Ends the session for every role at once, since there is one session per person, and clears "
                  "the device token so nothing is pushed to a phone nobody is signed in on. Followed places and "
                  "everything else are kept; signing back in with an fcm resumes notifications."),
            examples=["Passenger logout"]),
        req("Driver · Logout", "GET", "/api/v1/user/logout", "owner_session", examples=["Driver logout"]),
    ]
)}

# ------------------------------------------------------ 2 pick & drop owner ----
owner = {"name": "2 · Pick & Drop · Owner", "item": [
    req("Enable Pick & Drop", "POST", "/api/v1/pickdrop", "owner_session",
        body={"name": "Islamabad School Run", "description": "Morning and afternoon school runs",
              "vehicleIds": ["{{vehicle_id}}"],
              "advertisement": {"title": "Islamabad school run", "description": "Morning pick up in an AC van",
                                "fare": 6000, "daysOfWeek": [1, 2, 3, 4, 5], "startTime": "06:30", "endTime": "08:30",
                                "locations": [{"location": "Bahria Town", "lat": 33.5651, "lng": 73.0169},
                                              {"location": "F-8 Markaz", "lat": 33.7100, "lng": 73.0371}]}},
        tests=save("service_id", "r.data.serviceId") + ['pm.environment.set("service_code", r.data.openUrl.split("/").pop());'],
        desc=("The driver becomes the one and only owner of the service. vehicleIds is optional, vehicles can "
              "be added later. A driver owns or belongs to at most one service, so this is refused for an "
              "owner, a member, or a driver with a request waiting. No two live services share a name, "
              "compared ignoring case and spacing, since passengers choose a service by it. The advertisement is "
              "required, so every service starts with one (same fields as Create Advertisement)."),
        examples=["Enable Pick & Drop", "Enable a second service (refused)",
                  "Enable a service with another live service's name (refused)",
                  "Enable a service while a request is open (refused)", "Vehicles only member enables a service (refused)"]),

    req("My Service", "GET", "/api/v1/pickdrop", "owner_session",
        desc=("role is owner, driver or none. An owner gets the counts, including the advertisement limit, "
              "which is the approved vehicles with their seats set times two, worked out on every read. "
              "A vehicle with no seat count can be in the service but earns no advertisements. pastServices lists the "
              "services this driver owned and disabled, whose ids read their history with service_id. "
              "rejoinCooldowns, filled only for a driver who belongs nowhere, lists the services that turned "
              "them down or removed them within the last seven days, each with canRequestAgainFrom (YYYY-MM-DD)."),
        examples=["My service (owner)", "My service with a seatless vehicle", "My service after adding a vehicle",
                  "Turned-down driver's own Pick & Drop view",
                  "My service after disabling",
                  "My service lists the disabled one",
                  "Passenger token on a driver route (refused)"]),

    req("Rename Pick & Drop", "PATCH", "/api/v1/pickdrop", "owner_session",
        body={"name": "Islamabad School Run v2"},
        desc=("Only the owner may rename their service, everything else about it stays the same and members are "
              "not notified. Same length rule as enabling the service."),
        examples=["Second owner renames their service", "Rename with an empty name (refused)", "Rename with markup (refused)",
                  "A member, not the owner, renames (refused)"]),

    req("Add Own Vehicles", "POST", "/api/v1/pickdrop/vehicles", "owner_session",
        body={"vehicleIds": ["{{vehicle3_id}}"]},
        desc="The owner's own vehicles go straight in, approved.",
        examples=["Add another own vehicle", "Add the seatless vehicle to the service", "Member driver adds vehicles as owner (refused)"]),

    req("Remove A Vehicle", "DELETE", "/api/v1/pickdrop/vehicle", "owner_session",
        query=[q("vehicle_id", "{{vehicle3_id}}")],
        desc="Refused while the vehicle is on an active shift.", examples=["Owner takes a vehicle out"]),

    req("Join Requests · Drivers", "GET", "/api/v1/pickdrop/requests", "owner_session",
        query=[q("type", "driver"), q("page", "1"), q("status", "", True)],
        tests=save_from_list("driver2_request_id", "r.data.requests", "driverId", "driver2_id", "requestId"),
        desc="status defaults to pending, send all or any membership status to see decided ones.",
        examples=["Pending driver requests"]),

    req("Join Requests · Vehicles", "GET", "/api/v1/pickdrop/requests", "owner_session",
        query=[q("type", "vehicle"), q("page", "1")],
        tests=save_from_list("vehicle2_request_id", "r.data.requests", "vehicleId", "vehicle2_id", "requestId"),
        desc=("ownerJoinType is owner, driver or vehicles. A vehicle whose owner joined with vehicles only is "
              "always driven by somebody else."),
        examples=["Pending vehicle requests", "Pending vehicle requests (vehicles only member)"]),

    req("Join Requests · Passengers", "GET", "/api/v1/pickdrop/requests", "owner_session",
        query=[q("type", "passenger"), q("page", "1")],
        tests=(save_from_list("passenger1_request_id", "r.data.requests", "passengerId", "passenger1_id", "requestId") +
               ["{"] + save_from_list("passenger2_request_id", "r.data.requests", "passengerId", "passenger2_id", "requestId") + ["}"]),
        desc="Each passenger comes with the weekly demand they filled in, once they have.",
        examples=["Pending passenger requests"]),

    req("Join Request Detail", "GET", "/api/v1/pickdrop/request", "owner_session",
        query=[q("type", "driver"), q("request_id", "{{driver2_request_id}}")], examples=["Join request detail"]),

    req("Decide Requests (bulk)", "PATCH", "/api/v1/pickdrop/requests", "owner_session",
        body={"decisions": [
            {"type": "driver", "requestId": "{{driver2_request_id}}", "action": "approve"},
            {"type": "vehicle", "requestId": "{{vehicle2_request_id}}", "action": "approve"},
            {"type": "passenger", "requestId": "{{passenger1_request_id}}", "action": "approve"},
            {"type": "passenger", "requestId": "{{passenger2_request_id}}", "action": "approve"},
        ]},
        desc=("approve, reject or remove, for drivers, vehicles and passengers in one call. Drivers are settled "
              "first, then vehicles, then passengers, whatever order they are sent in. A line that cannot be "
              "applied comes back in skipped with the reason instead of failing the call: a vehicle whose "
              "driver is not approved, a request already decided, removing somebody who is not approved. "
              "Removing a passenger takes them off the service's shifts, removing a driver or vehicle is "
              "refused while they are on an active shift."),
        examples=["Decide requests in bulk", "Approve a vehicle before its driver (skipped)",
                  "Remove a rejected passenger (skipped)", "Re-decide the same requests (all skipped)",
                  "Approve a vehicles only member and their vehicles"]),

    req("Available Drivers", "GET", "/api/v1/pickdrop/drivers/available", "owner_session",
        query=[q("page", "1"), q("days_of_week", "1,2,3,4,5,6,7", True), q("start_date", "{{start_date}}", True),
               q("end_date", "", True), q("start_time", "07:00", True), q("end_time", "08:00", True),
               q("exclude_shift_id", "", True)],
        desc=("The owner and the approved drivers, never a member who joined with vehicles only. Send the "
              "schedule of the shift you are about to build, all of days_of_week, start_date, start_time and "
              "end_time, and each driver says isAvailable and, if not, the conflict."),
        examples=["Available drivers", "Available drivers for a schedule", "Available drivers leave out vehicles only members"]),

    req("Available Vehicles", "GET", "/api/v1/pickdrop/vehicles/available", "owner_session",
        query=[q("page", "1"), q("days_of_week", "", True), q("start_date", "", True),
               q("start_time", "", True), q("end_time", "", True)],
        desc=("Approved vehicles with hasValidSeats, a vehicle without seats cannot go on a shift. ownerJoinType "
              "vehicles means the vehicle's owner does not drive, pick another driver for it."),
        examples=["Available vehicles"]),

    req("Available Passengers (weekly demand)", "GET", "/api/v1/pickdrop/passengers/available", "owner_session",
        query=[q("page", "1"), q("day_of_week", "", True)],
        desc="Approved passengers with the days and places they need the service.",
        examples=["Available passengers with weekly demand"]),

    req("Create Advertisement", "POST", "/api/v1/pickdrop/advertisement", "owner_session",
        body={"title": "Bahria to F-8 school run", "description": "Morning pick up in an AC van", "fare": 6000,
              "daysOfWeek": [1, 2, 3, 4, 5], "startTime": "06:30", "endTime": "08:30",
              "locations": [at(*BAHRIA, "06:45"), at(*DHA, "07:10"), at(*ROOTS, "08:00")]},
        tests=save("advertisement_id", "r.data.advertisementId") + ['pm.environment.set("advertisement_code", r.data.openUrl.split("/").pop());'],
        desc=("Up to ten places, each with the time it is reached, all between startTime and endTime. An owner "
              "may hold approved vehicles times two advertisements."),
        examples=["Create advertisement", "Create second advertisement", "Advertisement over the limit (refused)",
                  "Advertisement with eleven places (refused)"]),

    req("My Advertisements", "GET", "/api/v1/pickdrop/advertisements", "owner_session",
        query=[q("page", "1")], examples=["My advertisements"]),

    req("Delete Advertisement", "DELETE", "/api/v1/pickdrop/advertisement", "owner_session",
        query=[q("advertisement_id", "{{advertisement_id}}")],
        desc="Archived to del_pick_drop_advertisements, then deleted.",
        examples=["Delete advertisement", "Delete the last advertisement"]),

    req("Leave (owner)", "DELETE", "/api/v1/pickdrop/leave", "owner_session",
        desc="An owner cannot leave, they disable the service instead.",
        examples=["Owner leaves their own service (refused)"]),

    req("Disable Pick & Drop", "DELETE", "/api/v1/pickdrop", "owner_session",
        desc=("Refused while the service has active shifts. Otherwise every open request and membership is "
              "closed and its advertisements archived, so its drivers and passengers are free to join another."),
        examples=["Disable the service", "Disable the service with active shifts (refused)"]),
]}

# ----------------------------------------------------- 3 pick & drop driver ----
member = {"name": "3 · Pick & Drop · Joining Driver", "item": [
    req("Find Services", "GET", "/api/v1/pickdrop/search", "driver2_session",
        query=[q("page", "1"), q("search", "School", True)], examples=["Search services (driver)"]),

    req("Request To Join", "POST", "/api/v1/pickdrop/request", "driver2_session",
        body={"serviceId": "{{service_id}}", "joinType": "driver", "vehicleIds": ["{{vehicle2_id}}"]},
        desc=("joinType driver (the default) joins as somebody who can drive the service's shifts. vehicleIds "
              "is optional, each proposed vehicle becomes its own request the owner approves separately, after "
              "the driver."),
        examples=["Driver join request (with a vehicle)", "Duplicate join request (refused)",
                  "Rejected driver asks again straight away (refused)",
                  "Owner asks to join a service (refused)"]),

    req("Request To Join (vehicles only)", "POST", "/api/v1/pickdrop/request", "driver3_session",
        body={"serviceId": "{{service_id}}", "joinType": "vehicles", "vehicleIds": ["{{vehicle5_id}}", "{{vehicle6_id}}"]},
        desc=("joinType vehicles joins only through the vehicles offered, at least one. The driver belongs to the "
              "service but is never put behind the wheel of its shifts and never listed as an available driver. "
              "The owner approves the driver, then each vehicle, and puts the vehicles on shifts with other "
              "drivers, different vehicles on different shifts. The last vehicle cannot be taken out, the member "
              "leaves the service instead. Belonging to one service still rules out owning or joining another."),
        examples=["Join with vehicles only", "Join with vehicles only and no vehicle (refused)"]),

    req("My Service (member)", "GET", "/api/v1/pickdrop", "driver2_session",
        desc="membership.joinType is driver or vehicles.",
        examples=["My service (member driver)", "My service (vehicles only member)"]),

    req("Offer Vehicles", "POST", "/api/v1/pickdrop/vehicles/offer", "driver2_session",
        body={"vehicleIds": ["{{vehicle4_id}}"]},
        desc="A member driver proposes more of their vehicles, each waits for the owner.",
        examples=["Offer another vehicle"]),

    req("Withdraw A Vehicle", "DELETE", "/api/v1/pickdrop/vehicle/offer", "driver2_session",
        query=[q("vehicle_id", "{{vehicle4_id}}")],
        desc=("Withdraws a waiting offer, or takes an approved vehicle out when it is on no active shift. A member "
              "who joined with vehicles only keeps at least one. A request to join with vehicles only that is still "
              "waiting is withdrawn together with its last vehicle: data.requestWithdrawn is then true and the owner "
              "is told the request was withdrawn."),
        examples=["Withdraw the offered vehicle", "Withdraw the only vehicle of a waiting vehicles only request",
                  "Vehicles only member takes a vehicle out",
                  "Withdraw a vehicle that is not offered (refused)", "Withdraw a vehicle that is on a shift (refused)",
                  "Take the last vehicle of a vehicles only member out (refused)"]),

    req("Leave The Service", "DELETE", "/api/v1/pickdrop/leave", "driver2_session",
        desc="Refused while the driver, or a vehicle they brought, is on an active shift.",
        examples=["Driver leaves the service", "Vehicles only member leaves the service",
                  "Driver leaves while on a shift (refused)"]),
]}

# -------------------------------------------------- 4 pick & drop passenger ----
passenger = {"name": "4 · Pick & Drop · Passenger", "item": [
    req("Search Advertisements (public)", "GET", "/api/v1/pickdrop/advertisements/search", "open_token",
        query=[q("page", "1"), q("search", "Bahria", True), q("day_of_week", "1", True),
               q("start_time", "", True), q("end_time", "", True)],
        desc="Open to anybody. search matches the advertised places, day_of_week and the time window narrow it further.",
        examples=["Search advertisements (public)"]),

    req("Find Services", "GET", "/api/v1/passenger/pickdrop/search", "passenger_session",
        query=[q("page", "1"), q("search", "School", True)], examples=["Search services (passenger)"]),

    req("Request To Join", "POST", "/api/v1/passenger/pickdrop/request", "passenger_session",
        body={"serviceId": "{{service_id}}"},
        desc=("A passenger may belong to several services at once now, only one open request per service is "
              "refused as a duplicate. What still cannot overlap is which shift they are actually on: putting "
              "them on a shift that clashes with one they already ride, in any service, is refused when the "
              "shift is built.\n\nA passenger the owner rejected or removed waits seven days before asking the "
              "same service again; the refusal says from when. Leaving on your own carries no wait."),
        examples=["Passenger Ayesha join request", "Passenger duplicate join request (refused)",
                  "Rejected passenger asks again straight away (refused)",
                  "Passenger already in S joins S2 too", "Passenger joins the same service twice (refused)"]),

    req("Passenger 2 · Request To Join", "POST", "/api/v1/passenger/pickdrop/request", "passenger2_session",
        body={"serviceId": "{{service_id}}"}, examples=["Passenger Bilal join request"]),

    req("Passenger 3 · Request To Join", "POST", "/api/v1/passenger/pickdrop/request", "passenger3_session",
        body={"serviceId": "{{service_id}}"}, examples=["Passenger Sana join request"]),

    req("My Membership", "GET", "/api/v1/passenger/pickdrop", "passenger_session",
        desc=("Every service the caller belongs to or is waiting on, most recently requested first — a list "
              "now that a passenger may hold more than one, empty rather than role none when there are none. "
              "A service that turned the passenger down or removed them stays listed for the seven day "
              "cooldown with status rejected or removed and membership.canRequestAgainFrom (YYYY-MM-DD), "
              "the day they may ask it again."),
        examples=["Passenger membership (approved)", "Passenger membership (pending)", "Rejected passenger's memberships",
                  "Passenger membership now lists both services"]),

    req("Set Weekly Availability", "PUT", "/api/v1/passenger/availability", "passenger_session",
        body={"days": [
            {"dayOfWeek": 1, "isRequired": True, "locations": [at(*BAHRIA, "06:55"), at(*ROOTS, "13:30")]},
            {"dayOfWeek": 2, "isRequired": True, "locations": [at(*BAHRIA, "06:55")]},
            {"dayOfWeek": 3, "isRequired": False, "locations": []},
        ]},
        desc=("Open once the owner has approved the passenger. Each day is required or not, a required day "
              "carries one to six places each with a time. Days not sent stay as they were."),
        examples=["Set weekly availability", "Availability before approval (refused)",
                  "Seven places in a day (refused)", "Places on a day that is not required (refused)"]),

    req("Get Weekly Availability", "GET", "/api/v1/passenger/availability", "passenger_session",
        desc="Always the whole week, Monday (1) to Sunday (7).", examples=["Get weekly availability"]),

    req("Passenger 2 · Set Weekly Availability", "PUT", "/api/v1/passenger/availability", "passenger2_session",
        body={"days": [{"dayOfWeek": d, "isRequired": True, "locations": [at(*DHA, "07:20")]} for d in (1, 2, 3, 4, 5)]},
        examples=["Passenger 2 weekly availability"]),

    req("Leave The Service", "DELETE", "/api/v1/passenger/pickdrop/leave", "passenger2_session",
        query=[q("service_id", "{{service_id}}")],
        desc=("Withdraws a waiting request, or leaves: the passenger is taken off every active shift of that "
              "one service and the owner is told. service_id is required now that a passenger may belong to "
              "several services, the others they hold are untouched."),
        examples=["Passenger leaves the service", "Leave without a service id (refused)",
                  "Passenger leaves S2 only, named by service_id"]),
]}

# today in Pakistan time, and three clock times a few minutes ahead, for a shift that
# runs today so its trip can be started and driven
TODAY_TIMES = [
    "const now = new Date(Date.now() + 5 * 3600 * 1000);",
    "const pad = n => String(n).padStart(2, '0');",
    "const ahead = m => { const t = new Date(now.getTime() + m * 60000); return pad(t.getUTCHours()) + ':' + pad(t.getUTCMinutes()); };",
    "pm.environment.set('today', now.toISOString().slice(0, 10));",
    "pm.environment.set('today_dow', String(((now.getUTCDay() + 6) % 7) + 1));",
    "pm.environment.set('trip_t1', ahead(5));",
    "pm.environment.set('trip_t2', ahead(10));",
    "pm.environment.set('trip_t3', ahead(20));",
]

# -------------------------------------------------------- 5 shifts owner ----
shift_body = {
    "driverId": "{{owner_id}}", "vehicleId": "{{vehicle_id}}",
    "daysOfWeek": [1, 2, 3, 4, 5, 6, 7], "startDate": "{{start_date}}", "endDate": "{{end_date}}",
    "locations": [at(*BAHRIA, "07:00"), at(*DHA, "07:25"), at(*ROOTS, "08:00")],
    "passengers": [{"passengerId": "{{passenger1_id}}", "locationSequence": 1},
                   {"passengerId": "{{passenger2_id}}", "locationSequence": 2}],
}

shifts_owner = {"name": "5 · Shifts · Owner", "item": [
    req("Create Shift", "POST", "/api/v1/shift", "owner_session", body=shift_body,
        tests=save("shift_id", "r.data.shiftId") + ['pm.environment.set("shift_code", r.data.openUrl.split("/").pop());'],
        desc=("One recurring shift, named after its vehicle's number (send term: true for a long running term shift, "
              "which needs an end date, see folder 17): the days it runs, from startDate until endDate (empty runs until changed), "
              "and a route of 2 to 20 places reached one after another. The trip lasts from the first place's "
              "time to the last. Each passenger waits at the place with their locationSequence.\n\n"
              "Only the owner creates shifts. The driver is the owner or an approved driver, the vehicle an "
              "approved vehicle with seats, the passengers approved passengers who fit in it. None of them may be "
              "on another shift whose trips overlap on a date both run, in any service, and the driver and "
              "vehicle may not be on a carpool ride during a trip. Touching times do not overlap."),
        examples=["Create shift", "Shift in the past (refused)", "Shift starting more than 90 days out (refused)", "More passengers than seats (refused)",
                  "Shift that never runs (refused)", "Shift from a place straight to the same place (refused)",
                  "Passenger outside the service (refused)", "Member driver builds a shift (refused)",
                  "Vehicles only member put behind the wheel (refused)"]),

    req("Clash · Same Driver", "POST", "/api/v1/shift", "owner_session",
        body=dict(shift_body, vehicleId="{{vehicle3_id}}", passengers=[],
                  locations=[at(*DHA, "07:30"), at(*ROOTS, "08:30")]),
        desc="MEANT TO FAIL: the owner is already driving the morning run at that time.",
        examples=["Driver on an overlapping shift (refused)"]),

    req("Clash · Same Vehicle", "POST", "/api/v1/shift", "owner_session",
        body=dict(shift_body, driverId="{{driver2_id}}", passengers=[],
                  locations=[at(*DHA, "07:30"), at(*ROOTS, "08:30")]),
        desc="MEANT TO FAIL: the vehicle is on the morning run at that time.",
        examples=["Vehicle on an overlapping shift (refused)"]),

    req("Clash · Same Passenger", "POST", "/api/v1/shift", "owner_session",
        body=dict(shift_body, driverId="{{driver2_id}}", vehicleId="{{vehicle2_id}}",
                  locations=[at(*DHA, "07:30"), at(*ROOTS, "08:30")],
                  passengers=[{"passengerId": "{{passenger1_id}}", "locationSequence": 1}]),
        desc="MEANT TO FAIL: another driver and vehicle, but the passenger is on the morning run.",
        examples=["Passenger on an overlapping shift (refused)"]),

    req("Clash · A Carpool Ride", "POST", "/api/v1/shift", "owner_session",
        body=dict(shift_body, vehicleId="{{vehicle3_id}}", passengers=[],
                  daysOfWeek=[datetime.fromisoformat(RIDE_DATE).isoweekday()],
                  startDate="{{ride_date}}", endDate="{{ride_date}}",
                  locations=[at(*BAHRIA, "12:10"), at(*ROOTS, "12:40")]),
        desc="MEANT TO FAIL: the owner drives a carpool ride at that hour (create it in folder 8 first).",
        examples=["Shift on top of a ride (refused)"]),

    req("Create Touching Shift", "POST", "/api/v1/shift", "owner_session",
        body=dict(shift_body, driverId="{{driver2_id}}", vehicleId="{{vehicle2_id}}",
                  locations=[at(*ROOTS, "08:00"), at(*MARKAZ, "08:30")],
                  passengers=[{"passengerId": "{{passenger1_id}}", "locationSequence": 1}]),
        tests=save("shift_c_id", "r.data.shiftId"),
        desc="Starts the minute the morning run ends. Touching trips do not overlap, so the same passenger fits.",
        examples=["Create touching shift (member driver)"]),

    req("Create Today's Shift", "POST", "/api/v1/shift", "owner_session",
        body={"driverId": "{{driver2_id}}", "vehicleId": "{{vehicle2_id}}", "daysOfWeek": ["{{num:today_dow}}"],
              "startDate": "{{today}}", "endDate": "{{today}}",
              "locations": [{"location": "Gulberg Greens", "lat": 33.6180, "lng": 73.1560, "time": "{{trip_t1}}"},
                            {"location": "Blue Area", "lat": 33.7100, "lng": 73.0600, "time": "{{trip_t2}}"},
                            {"location": "Roots School F-8", "lat": 33.7101, "lng": 73.0441, "time": "{{trip_t3}}"}],
              "passengers": [{"passengerId": "{{passenger1_id}}", "locationSequence": 1}]},
        prerequest=TODAY_TIMES,
        tests=save("shift_today_id", "r.data.shiftId"),
        desc=("A shift that runs once, today, starting a few minutes from now, so its trip can be driven with "
              "Start Trip and Mark Stop Reached in the driver folder. The pre-request script fills today, "
              "today_dow and trip_t1 to trip_t3 from the clock in Pakistan time."),
        examples=["Create today's shift", "Create today's second shift"]),

    req("Shifts On A Vehicles Only Member's Vehicles", "POST", "/api/v1/shift", "owner_session",
        body=dict(shift_body, driverId="{{driver2_id}}", vehicleId="{{vehicle6_id}}", passengers=[],
                  locations=[at(*DHA, "10:00"), at(*ROOTS, "10:30")]),
        desc=("A member who joined with vehicles only never drives, so their vehicles go on shifts with the "
              "owner or another driver behind the wheel. Two of their vehicles can be on two shifts at the "
              "same time, each with its own driver. The vehicle's owner is told, sees those shifts under "
              "/shift/mine and can read them."),
        examples=["Shift on the member's van, owner driving", "Shift on the member's car at the same time, second driver"]),

    req("Shift Detail", "GET", "/api/v1/shift/detail", "owner_session",
        query=[q("shift_id", "{{shift_id}}")],
        desc=("For the owner and the driver of the shift: route, passengers with their stops and numbers, seats, "
              "and the newest page of announcements with announcementPages for the rest."),
        examples=["Shift detail (owner)", "Shift detail carries its announcements", "Shift detail after the vehicle grew",
                  "Shift detail after the vehicle was renamed", "Shift after a passenger left", "Read a deleted shift (refused)"]),

    req("Make An Announcement", "POST", "/api/v1/shift/announcement", "owner_session",
        body={"shiftId": "{{shift_id}}", "message": "No service on Friday, the school is closed"},
        desc=("The owner of the service or the driver of the shift tells everybody on it something, up to 500 "
              "characters. Every passenger on the shift is pushed it, travelling that day or not, and the other "
              "one of the two who run it: the driver when the owner speaks, the owner when the driver does, "
              "nobody extra when they are one person. It is kept and shown with the shift. recipients counts "
              "who was told."),
        examples=["Owner makes an announcement", "Announcement with no message (refused)",
                  "Announcement with markup (refused)"]),

    req("Service Shifts", "GET", "/api/v1/shift", "owner_session",
        query=[q("page", "1"), q("status", "", True), q("day_of_week", "", True), q("search", "", True),
               q("start_time", "06:30", True), q("end_time", "08:05", True)],
        desc=("status is active (default), completed or all. day_of_week keeps the shifts running that day. "
              "search matches the vehicle number (which is the shift's name) or any place on the route. "
              "start_time and end_time work like the ride search: trips starting at or after start_time and "
              "over by end_time, either can be sent alone."),
        examples=["Service shifts", "Service shifts for a day", "Service shifts in a time window",
                  "Service shifts by vehicle number", "Search with a bare % (matches nothing)"]),

    req("Edit Shift", "PATCH", "/api/v1/shift", "owner_session",
        body={"shiftId": "{{shift_id}}",
              "locations": [at(*BAHRIA, "06:55"), at(*DHA, "07:20"), at(*ROOTS, "07:55")]},
        desc=("Send only what changes: driverId, vehicleId (the shift is renamed after the new vehicle), "
              "daysOfWeek, startDate, endDate (empty makes it open ended) or locations (replaces the route). "
              "Every edit runs the same checks as creating, trips not yet started are rewritten, and the "
              "driver, the passengers and the owner of the vehicle are told.\n\n"
              "A new route keeps every passenger at their place, not their stop number: add or reorder stops "
              "and each passenger follows their place. A route that no longer visits a place somebody boards "
              "at is refused, naming it, so the owner moves them first."),
        examples=["Edit the route", "Drop the stop a passenger boards at (refused)", "Add a stop before the others",
                  "Move a shift onto another (refused)", "Member driver edits a shift (refused)"]),

    req("Change Passengers (bulk)", "PUT", "/api/v1/shift/passengers", "owner_session",
        body={"shiftId": "{{shift_id}}", "add": [{"passengerId": "{{passenger2_id}}", "locationSequence": 2}],
              "move": [{"passengerId": "{{passenger1_id}}", "locationSequence": 3}], "remove": []},
        desc=("Adds, moves and removes in one transaction, judged against the seats once every change lands. "
              "A removed passenger's row is kept as history, adding them again starts a new one."),
        examples=["Add and move passengers", "Remove a passenger", "Add a passenger already on the shift (refused)",
                  "Add a passenger outside the service (refused)"]),

    req("Trips By Day", "GET", "/api/v1/shift/service/trips", "owner_session",
        query=[q("page", "1"), q("date", "{{today}}", True), q("status", "", True), q("shift_id", "{{shift_id}}", True),
               q("service_id", "", True)],
        desc=("The trips of the owner's service, one per day each shift runs, with present and absent counts and "
              "how far each has got. date gives one day, in the order the trips run; a day further than the week "
              "the scheduler has written is written when asked for, up to 90 days ahead. status is scheduled (not "
              "started yet), in_transit, completed, missed (nobody started it) or all, the default. Without a date "
              "the list stops a week ahead, newest first, or soonest first for scheduled and in_transit. nextStop "
              "is where the driver heads: the next stop somebody travels from, or the last stop. Without service_id "
              "it is the owner's active service, or the last one they ran once it is disabled; service_id names any "
              "service they owned."),
        examples=["Owner's trips of today", "Owner's completed trips of today", "Owner's trips of a day beyond the week",
                  "Trips of a shift", "Trips of the service", "Trips after disabling the service",
                  "Another driver reads its trips by id (refused)"]),

    req("Shift History", "GET", "/api/v1/shift/history", "owner_session", query=[q("page", "1"), q("service_id", "", True)],
        desc=("Every shift the service ran, deleted ones included with deletedAt. Without service_id it is the "
              "owner's active service, or the last one they ran once it is disabled; service_id names any "
              "service they owned (see pastServices on My Service)."),
        examples=["Shift history", "Shift history after disabling the service", "Another driver reads its history by id (refused)"]),

    req("Passenger History", "GET", "/api/v1/shift/passengers/history", "owner_session",
        query=[q("page", "1"), q("passenger_id", "{{passenger2_id}}", True), q("service_id", "", True)],
        desc=("Each stint of a passenger on a shift: when they joined the service, when they were added and removed, how often they travelled. "
              "service_id works as on Shift History."),
        examples=["Passenger history (owner)"]),

    req("Search Shift Requests", "GET", "/api/v1/shift/requests", "owner_session",
        query=[q("page", "1"), q("search", "", True), q("day_of_week", "", True),
               q("start_time", "", True), q("end_time", "", True)],
        desc=("Passengers' requirements, open ones and the ones addressed to this service. search matches any "
              "requested place, start_time and end_time work like the ride search."),
        examples=["Search shift requests (owner)", "Search shift requests by place", "Search shift requests in a time window"]),

    req("Delete Shift", "DELETE", "/api/v1/shift", "owner_session",
        query=[q("shift_id", "{{shift_c_id}}")],
        desc=("Archived to del_shifts, deleted, and the driver and passengers are told. Its trips stay as travel history. "
              "A shift with a trip under way is refused until that trip ends."),
        examples=["Delete the touching shift", "Delete shift", "Delete today's shift",
                  "Delete the shift on the member's van", "Delete the shift on the member's car",
                  "Delete a shift while its trip is under way (refused)"]),
]}

# ------------------------------------------------------- 6 shifts driver ----
shifts_driver = {"name": "6 · Shifts · Driver", "item": [
    req("My Shifts", "GET", "/api/v1/shift/mine", "driver2_session",
        query=[q("page", "1"), q("status", "", True), q("day_of_week", "", True), q("search", "", True),
               q("start_time", "", True), q("end_time", "", True)],
        desc="The shifts the caller drives and the shifts their vehicles are on, with the same filters as the service's shifts.",
        examples=["My shifts (member driver)", "My shifts (owner driving)", "My shifts (vehicles only member)"]),

    req("Shift I Drive", "GET", "/api/v1/shift/detail", "driver2_session",
        query=[q("shift_id", "{{shift_c_id}}")],
        desc="Readable by the owner, the shift's driver and the owner of its vehicle.",
        examples=["Driver reads the shift they drive", "Vehicle owner reads a shift their vehicle is on",
                  "Driver reads a shift they do not drive (refused)"]),

    req("Make An Announcement", "POST", "/api/v1/shift/announcement", "driver2_session",
        body={"shiftId": "{{shift_c_id}}", "message": "I will be five minutes late tomorrow"},
        desc=("The driver of the shift tells its passengers something; the owner is told as well. Only the owner "
              "and the driver of a shift announce on it."),
        examples=["Driver makes an announcement", "A driver announces on a shift they do not drive (refused)"]),

    req("Announcements Of A Shift", "GET", "/api/v1/shift/announcements", "driver2_session",
        query=[q("shift_id", "{{shift_c_id}}"), q("page", "1")],
        desc="Newest first, for the owner, the driver and the owner of the vehicle. Shift Detail carries the first page.",
        examples=["Driver reads the announcements of the shift they drive", "Announcements of a shift you do not run (refused)"]),

    req("Start Trip", "POST", "/api/v1/shift/trip/start", "driver2_session",
        body={"shiftId": "{{shift_today_id}}"},
        desc=("Starts the shift's trip that is due: from an hour before its start time until it is closed two "
              "hours after its end. Only the driver of that trip, and a driver, a vehicle and a shift are on one "
              "trip at a time. Everybody travelling is pushed that it started, the passengers of the first stop "
              "somebody travels from that the driver is coming to them next, and the owner. Once started nobody "
              "can mark themselves absent from it and edits of the shift leave it alone. Returns the trip as Trip "
              "Detail shows it.\n\nA trip nobody starts is closed as missed two hours after its end, and one "
              "started but never brought to its last stop is completed for its driver (autoCompleted); the owner "
              "is told either way."),
        examples=["Start today's trip", "Start today's second trip", "Start the same trip again (refused)",
                  "Start a second trip while on one (refused)", "Start a trip that is not due yet (refused)",
                  "Start a trip you do not drive (refused)", "Start a completed trip again (refused)"]),

    req("Mark Stop Reached", "POST", "/api/v1/shift/trip/reached", "driver2_session",
        body={"shiftId": "{{shift_today_id}}", "sequence": 1},
        desc=("Marks the stop with this sequence reached on the trip under way. Stops go in the order of the route: "
              "a stop nobody travels from that day can be gone past and is kept as skipped, a stop somebody waits "
              "at has to be reached first. Its passengers are pushed that the driver is there, the passengers of "
              "the next stop somebody travels from that the driver is coming to them next. The last stop "
              "completes the trip and the owner is told. Returns the trip as Trip Detail shows it."),
        examples=["Reach the first stop", "Go past a stop nobody travels from", "Reach the last stop",
                  "Skip a stop somebody travels from (refused)", "Mark a stop already passed (refused)",
                  "Mark a stop that is not on the route (refused)", "Mark a stop before the trip started (refused)",
                  "Mark a stop of a completed trip (refused)"]),

    req("Share Location", "POST", "/api/v1/shift/trip/location", "driver2_session",
        body={"lat": 33.6844, "lon": 73.0479, "speed": 16.2, "bearing": 90, "accuracy": 8},
        desc=("Where the driver is, sent by their phone every few seconds while their trip is under way. No shift id: "
              "it is the trip the caller is driving. Takes a form (application/x-www-form-urlencoded, what the "
              "Traccar client SDK sends) or JSON: lat and lon required; speed in knots, bearing, accuracy in metres "
              "and timestamp in seconds since 1970 optional. A point older than the last one is dropped. Only the "
              "latest point is kept. 409 means there is nothing to share it for (no trip under way, or it is 30 "
              "minutes past its end time, counted from a late start): stop sending. Followers are also sent each point over the websocket /ws/chat (see folder 18 for signing in) as trip.location, with this same data, and trip.ended once the last stop is marked."),
        examples=["Driver shares their location", "Share location before the trip started (refused)",
                  "Share location after the trip ended (refused)", "Share a location with no coordinates (refused)"]),

    req("Trip Location", "GET", "/api/v1/shift/trip/location", "driver2_session",
        query=[q("shift_id", "{{shift_today_id}}"), q("date", "{{today}}")],
        desc=("Where the driver of a trip was last, for the owner, the driver of that day and the owner of the "
              "vehicle. sharing is true while the trip is being followed, until sharingUntil; location is null "
              "until a point has arrived, and speedKmh in it is km/h. Followers are also sent each point over the websocket /ws/chat (see folder 18 for signing in) as trip.location, with this same data, and trip.ended once the last stop is marked."),
        examples=["Where the trip is (owner)", "Where a completed trip is"]),

    req("Mark Passengers Absent", "PATCH", "/api/v1/shift/trip/attendance", "driver2_session",
        body={"shiftId": "{{shift_today_id}}", "date": "{{today}}", "passengerIds": ["{{passenger1_id}}"], "status": "absent"},
        desc=("The driver of one trip marks passengers absent, or present again (status absent or present), up to "
              "100 at a time. Before the trip starts, any day up to 90 days ahead, or while it is under way: a no "
              "show at their stop is marked absent, and a stop whose passengers are all absent can then be gone "
              "past. Under way, nobody is marked present again at a stop already skipped. A completed or missed "
              "trip is history and is refused. All or nothing: anybody not on the trip refuses the whole call, "
              "naming them. Each passenger whose attendance changed is pushed (shift_absence), the owner once with "
              "their names. Marking somebody what they already are changes nothing and tells nobody. Returns the "
              "trip as Trip Detail shows it, with absent listing everybody not travelling and markedBy saying "
              "whether the passenger or the driver marked them."),
        examples=["Driver marks a no show absent", "Driver marks somebody not on the trip (refused)",
                  "Owner marks attendance on a trip they do not drive (refused)",
                  "Driver marks attendance on a completed trip (refused)"]),

    req("Trip Detail", "GET", "/api/v1/shift/trip", "driver2_session",
        query=[q("shift_id", "{{shift_today_id}}"), q("date", "{{today}}")],
        desc=("One trip stop by stop: each stop pending, reached or skipped with when, and who travels from it with "
              "their attendance, plus the shift's newest announcements. absent lists everybody not travelling that "
              "day in route order, each with markedBy: passenger when they marked themselves, driver when the "
              "driver did. trip.absentCount and presentCount count them. For the owner, the driver of that day "
              "and the owner of the vehicle."),
        examples=["Trip detail (driver)", "A coming trip with its attendance (owner)", "Owner sees who is absent on a trip",
                  "Trip detail of a trip you do not run (refused)"]),

    req("My Trips", "GET", "/api/v1/shift/trips", "driver2_session",
        query=[q("page", "1"), q("status", "in_transit", True), q("date", "", True), q("shift_id", "", True)],
        desc=("The trips the caller drives, with the same status and date filters as Trips By Day: scheduled for "
              "the ones still to come, in_transit for the one under way, completed and missed for the ones behind."),
        examples=["Driver's trips under way", "Driver's trips still to come", "Trips more than 90 days ahead (refused)"]),
]}

# ---------------------------------------------------- 7 shifts passenger ----
shifts_passenger = {"name": "7 · Shifts · Passenger", "item": [
    req("My Shifts", "GET", "/api/v1/passenger/shifts", "passenger_session",
        query=[q("page", "1"), q("status", "", True), q("day_of_week", "", True), q("search", "", True),
               q("start_time", "", True), q("end_time", "", True)],
        examples=["My shifts (passenger)"]),

    req("Shift Detail", "GET", "/api/v1/passenger/shift/detail", "passenger_session",
        query=[q("shift_id", "{{shift_id}}")],
        desc=("myStop is the caller's own stop, other passengers are shown without their numbers. announcements is "
              "the newest page of what the owner and the driver said, announcementPages counts the rest."),
        examples=["Passenger reads shift detail", "Passenger shift detail carries its announcements",
                  "Passenger reads a shift they are not on (refused)"]),

    req("Shift Announcements", "GET", "/api/v1/passenger/shift/announcements", "passenger_session",
        query=[q("shift_id", "{{shift_c_id}}"), q("page", "1")],
        desc="What the owner and the driver told the shift, newest first, with who said it (authorRole owner or driver).",
        examples=["Passenger reads the shift's announcements", "Announcements of a shift you are not on (refused)"]),

    req("My Trips", "GET", "/api/v1/passenger/shift/trips", "passenger_session",
        query=[q("page", "1"), q("status", "scheduled", True), q("date", "", True), q("shift_id", "", True)],
        desc=("The trips the caller is on: scheduled for the ones still to come, in_transit for the one under way, "
              "completed and missed for the ones behind, all by default. Each carries myStop, myAttendance and "
              "myRating, and where the driver has got: reachedStop and nextStop. It is the passenger's travel "
              "history too, it outlives leaving a service and the shift being deleted."),
        examples=["Passenger's trips under way", "Passenger's trips still to come", "Passenger's completed trips",
                  "Completed trips after the shift was deleted", "Trips with an unknown status (refused)"]),

    req("Trip Detail", "GET", "/api/v1/passenger/shift/trip", "passenger_session",
        query=[q("shift_id", "{{shift_today_id}}"), q("date", "{{today}}")],
        desc=("One trip stop by stop, as Trip Detail in the driver folder, with the other passengers shown by name "
              "only and isMe on the caller's own entry. A trip still to come shows who will be absent."),
        examples=["Trip detail (passenger)", "A coming trip with its attendance (other passenger)",
                  "Trip detail of a trip you are not on (refused)"]),

    req("Trip Location", "GET", "/api/v1/passenger/shift/trip/location", "passenger_session",
        query=[q("shift_id", "{{shift_today_id}}"), q("date", "{{today}}")],
        desc=("Where the driver is, for a passenger of the trip, as Trip Location in the driver folder. Followers are also sent each point over the websocket /ws/chat (see folder 18 for signing in) as trip.location, with this same data, and trip.ended once the last stop is marked."),
        examples=["Where the trip is (passenger)", "Where a trip you are not on is (refused)"]),

    req("Mark Absent", "PATCH", "/api/v1/passenger/shift/attendance", "passenger_session",
        body={"shiftId": "{{shift_id}}", "date": "{{start_date}}", "status": "absent"},
        desc=("status absent or present, for a date the shift runs that has not started, at most 90 days ahead. "
              "The driver of that trip and the owner are told, the other passengers can see it. The driver can "
              "also mark a passenger absent (Mark Passengers Absent in the driver folder), and the passenger can "
              "still say they travel after all until the trip starts."),
        examples=["Mark absent", "Mark absent again", "Mark absent on a day the shift does not run (refused)",
                  "Mark absent on a shift you are not on (refused)", "Mark absent after the trip started (refused)",
                  "Mark absent 120 days ahead (refused)"]),

    req("Rate Shift Trip Driver", "POST", "/api/v1/passenger/shift/rating", "passenger_session",
        body={"shiftId": "{{shift_id}}", "date": "{{trip_date}}", "rating": 4, "comment": "Always on time"},
        desc=("Rates the driver who drove one day of a shift, 1 to 5 stars with an optional comment of up to 300 "
              "characters. The trip must have started and the caller must have travelled on it, a passenger who "
              "marked themselves absent cannot rate it. It is the driver of that day who is rated, whoever the "
              "shift's driver is now, and a trip is rated once. The rating moves the driver's average, the same "
              "one shown on their profile, and the driver reads it in My Ratings. Set the collection variable "
              "trip_date to a date the shift has already run.\n\n"
              "My Trips carries myRating for each trip, 0 while it is unrated, so the app knows which "
              "trips to offer a rating for."),
        examples=["Rate the driver of a shift trip", "Rate the same shift trip twice (refused)",
                  "Rate a shift trip you were absent from (refused)", "Rate a shift trip that has not started (refused)"]),

    req("Create Shift Request", "POST", "/api/v1/passenger/shift/request", "passenger3_session",
        body={"serviceId": "", "daysOfWeek": [1, 2, 3, 4, 5], "contactNumber": "+923001234567",
              "note": "A seat for my daughter", "locations": [at(*G11, "07:30"), at(*BLUE, "08:15")]},
        tests=save("shift_request_id", "r.data.requestId") + ['pm.environment.set("shift_request_code", r.data.openUrl.split("/").pop());'],
        desc=("serviceId is optional, a request addressed to one service is shown only to its owner, member or not. "
              "A passenger keeps at most five requests open."),
        examples=["Create shift request", "Create shift request for one service", "Shift request with one place (refused)",
                  "A sixth open shift request (refused)", "Shift request from a place to itself (refused)"]),

    req("My Shift Requests", "GET", "/api/v1/passenger/shift/requests", "passenger3_session",
        query=[q("page", "1"), q("search", "", True), q("day_of_week", "", True),
               q("start_time", "07:00", True), q("end_time", "09:00", True)],
        examples=["My shift requests", "My shift requests in a time window"]),

    req("Delete Shift Request", "DELETE", "/api/v1/passenger/shift/request", "passenger3_session",
        query=[q("request_id", "{{shift_request_id}}")], examples=["Delete shift request"]),

    req("Notifications", "GET", "/api/v1/user/notifications", "passenger_session",
        desc=("Notifications belong to the account, not to a role, so a person who drives and rides "
              "reads all of theirs here whichever app they are in."),
        examples=["Passenger notifications"]),
]}

# ---------------------------------------------------------- 8 ride share ----
ride_body = {
    "startDatetime": "{{ride_date}} 12:00:00", "estimatedEndDatetime": "{{ride_date}} 13:00:00",
    "numberOfSeats": 3, "startLocation": "Location A", "endLocation": "Location B",
    "routePoints": ["LocationA1", "LocationA2"], "fare": 20.5, "routeDetails": "Via Highway 1",
    "vehicleId": "{{vehicle_id}}", "makeTemplate": True, "isRecurring": False,
    "frequency": 1, "period": 1, "daysOfWeek": [1],
}

rideshare = {"name": "8 · Ride Share", "item": [
    req("Rate Ride Driver", "POST", "/api/v1/passenger/ride/rating", "passenger_session",
        body={"rideId": "{{ride_id}}", "rating": 4, "comment": "Smooth ride"},
        desc=("Rates the driver of a ride the caller booked a seat on, 1 to 5 stars with an optional comment of up "
              "to 300 characters. Seats are booked by phone number, so the booking is matched to the number on the "
              "caller's account. The ride must have started, and a ride is rated once. The rating moves the "
              "driver's average and is read in My Ratings. Shift trips are rated with Rate Shift Trip Driver.\n\n"
              "The older public POST /driver/rate is still there for the apps that use it."),
        examples=["Rate the driver of a ride", "Rate the same ride twice (refused)", "Rate a ride with 6 stars (refused)",
                  "Rate a ride that has not started (refused)", "Rate a ride you did not book (refused)"]),

    req("My Ratings", "GET", "/api/v1/driver/ratings", "owner_session", query=[q("page", "1")],
        desc=("The driver's average and number of votes, and the reviews it is made of, newest first: rating, "
              "comment, and what the trip was, a ride's route or a shift's name, with its date and source ride or "
              "shift. Who rated is never shown. The average also counts votes from before reviews were kept, so "
              "votes can be higher than the reviews listed."),
        examples=["Driver reads their ratings"]),

    req("Driver Follows Places", "PUT", "/api/v1/driver/notification/settings", "owner_session",
        body={"enabled": True, "places": ["Location A", "Location B"]},
        desc=("The places this driver follows. While enabled, every passenger ride request that starts or ends at "
              "one of them is pushed to the driver with the request's openUrl.\n\n"
              "They are only in that audience while their account is active, their DRIVER role is active, and "
              "they are signed in: logging out clears the device token, so a phone nobody is signed in on goes "
              "quiet. The places themselves are remembered, so signing back in with an fcm picks the alerts up "
              "again. Switching the driver role off, or giving it up, takes the setting away with the role.\n\n"
              "A device token belongs to one account at a time: signing in takes it off whoever held it before, "
              "so a phone that changes hands never carries the previous owner's alerts.\n\n"
              "Places are matched case blind: trimmed, inner spaces collapsed and lower "
              "cased, blanks and repeats dropped, and they come back in that form. At most 10, each up to 50 "
              "characters. What is sent replaces what was saved before. Place alerts are never stored, so they "
              "never show up in Driver Notifications.\n\n"
              "Push data: type, title, body, openUrl, action OPEN_URL and requestId. Android receives a data only, "
              "high priority message so the app draws the notification with its open button, iOS an alert in "
              "the OPEN_URL category."),
        examples=["Save driver notification settings", "Driver notification settings with more than 10 places (refused)",
                  "Driver notification settings with a place too long (refused)"]),
    req("Driver's Followed Places", "GET", "/api/v1/driver/notification/settings", "owner_session",
        desc="A driver who never saved any gets enabled false and no places.",
        examples=["Get driver notification settings", "Driver notification settings before saving"]),
    req("Driver Weekly Tips Switch", "PUT", "/api/v1/driver/notification/weekly-tips", "owner_session",
        body={"enabled": False},
        desc=("Turns the weekly nudge off or on. The nudge tells a driver who has posted no ride for a week, and has "
              "none coming up, that posting rides on SathSawari brings more passengers and saves money. It is on "
              "for every driver until they turn it off, goes to a driver at most once a week, and only to an active "
              "driver who is signed in. Turning it off affects only this nudge: the notices that a driver's own "
              "recurring ride is ending (the day before, and on the day if no new ride was posted) always arrive.\n\n"
              "Push type: driver_weekly_tip, kept in Driver Notifications. The ending notice is ride_series_ending "
              "with rideId, the last ride of the series."),
        examples=[]),
    req("Driver Weekly Tips Setting", "GET", "/api/v1/driver/notification/weekly-tips", "owner_session",
        desc="enabled is true unless the driver turned the weekly nudge off.",
        examples=[]),
    req("Passenger Device Follows Places", "PUT", "/api/v1/passenger/notification/settings", "open_token",
        body={"deviceId": "flow-device", "fcm": "<device fcm token>", "enabled": True,
              "places": ["LocationA1", "Location B"]},
        desc=("Passengers follow places from their device, no account needed: deviceId and fcm are required, and "
              "saving again with a new fcm moves the setting to it. While enabled, every ride whose start "
              "location, end location or one of its route points is one of the places is pushed to the fcm with "
              "the ride's openUrl, a recurring series once. Matching, limits and the push data are the same as "
              "for a driver, with rideId instead of requestId."),
        examples=["Passenger device notification settings", "Passenger device settings without an fcm (refused)",
                  "Passenger device settings without a device id (refused)"]),
    req("Passenger Device's Followed Places", "GET", "/api/v1/passenger/notification/settings", "open_token",
        query=[q("device_id", "flow-device")],
        desc="A device that never saved any gets enabled false and no places.",
        examples=["Get passenger device notification settings", "Passenger device settings never saved"]),

    req("Create Ride", "POST", "/api/v1/ride/create", "owner_session", body=ride_body,
        tests=save("ride_id", "r.data.id"),
        desc=("A ride goes on the driver's own vehicle and never offers more seats than it has. A vehicle whose "
              "seats were never recorded keeps working as before until they are. The driver cannot be on "
              "another ride at the same time on any vehicle, the vehicle cannot carry another ride, and "
              "neither can be on a shift trip. A recurring series is checked date by date, against "
              "everything already booked and against its own rides, before anything is written, and one "
              "clashing date refuses the whole series and names that date. Touching times do not overlap. "
              "The start and end location cannot be the same place, compared case blind. Passenger devices "
              "following a place the ride takes in are pushed its openUrl."),
        examples=["Create carpool ride", "Ride from a place to itself (refused)",
                  "Ride with more seats than the vehicle (refused)",
                  "Ride on another driver's vehicle (refused)", "Ride on top of a shift trip (refused)",
                  "Ride with markup in a place (refused)", "Ride with a route point over 50 characters (refused)",
                  "Overlapping ride on the same vehicle (refused)",
                  "Same driver on another vehicle at the same time (refused)", "Ride right after another ride",
                  "Recurring series landing on a ride (refused)", "The refused series left nothing behind",
                  "Recurring series landing on a shift trip (refused)",
                  "Recurring series that runs into itself (refused)", "Create a recurring ride series",
                  "Vehicle owner's ride on top of their vehicle's shift (refused)"]),

    req("Update Ride", "PATCH", "/api/v1/driver/ride/update", "owner_session",
        query=[q("ride_id", "{{ride_id}}")], body={"numberOfSeats": 2},
        desc=("Only the driver of the ride. Send only what changes. TIME AND PLACES: startDatetime, "
              "estimatedEndDatetime (YYYY-MM-DD HH:MM:SS, Pakistan time), startLocation, endLocation, routePoints "
              "(replaces the list), routeDetails. They can be changed until 30 minutes before the ride starts, "
              "after that the ride is refused as too late (its seats can still be changed). The same rules as "
              "creating apply: nothing in the past, at most 30 days ahead, the end after the start, two different "
              "places, and no clash with another ride of the driver or the vehicle. A closed ride cannot be "
              "changed. Riders holding a seat who have an account are pushed ride_updated with rideId; the answer "
              "is a plain success, read the ride again for the new values. SEATS AND STATUS: "
              "Seats stay between the seats already booked and the vehicle's seats. "
              "status inactive cancels the ride through the cancellation guards and archives it. status active "
              "only matters for a ride the worker closed: one that has ended stays closed, and one still ahead "
              "must not clash with anything the driver or vehicle took on meanwhile. An empty status changes nothing."),
        examples=["Update ride seats", "Ride · move the time", "Ride · change the places and route",
                  "Ride · refused, same place both ends", "Ride · refused, a start in the past",
                  "Ride · moving onto another ride is a clash", "Ride · inside 30 minutes it cannot be changed",
                  "Update ride above the vehicle (refused)", "Update somebody else's ride (refused)",
                  "Empty status leaves the ride alone", "Cancel a ride"]),

    req("Driver Rides", "GET", "/api/v1/driver/rides", "owner_session",
        query=[q("page", "1"), q("status", "all")], examples=["Driver rides"]),
    req("Get One Ride", "GET", "/api/v1/ride", "owner_session", query=[q("ride_id", "{{ride_id}}")],
        tests=save("ride_code", "r.data.ride.code"),
        desc=("Takes the open token or a signed in session. code, the booking code a passenger needs to book, is "
              "only in the response when the caller is the ride's own driver signed in with their session; for "
              "anybody else, the open token included, the field is left out. A ride that is gone, closed, or "
              "whose driver cannot drive right now (suspended or switched driving off) is not found."),
        examples=["The driver reads their own ride", "Get one ride", "Another driver reads the ride",
                  "The driver reads the code out to a caller",
                  "A passenger reads the ride", "Get a ride series", "The ride is still active",
                  "Read a ride that does not exist (refused)", "A ride whose driver stopped driving is not found"]),
    req("Filtered Rides", "GET", "/api/v1/ride/filtered", "open_token",
        query=[q("page", "1"), q("search", "LocationA1"),
               q("start_time", "{{ride_date}} 00:00:00"), q("estimated_end_time", "{{ride_date}} 23:59:59")],
        desc=("Without start_time and estimated_end_time the search covers the next seven days only. Takes the open "
              "token or a signed in session, and never carries a ride's booking code."),
        examples=["Filtered rides"]),
    req("Ride Templates", "GET", "/api/v1/ride/templates", "owner_session",
        tests=save_from_list("ride_template_id", "r.data", "rideId", "ride_id", "id"),
        examples=["Ride templates"]),
    req("Delete Ride Template", "DELETE", "/api/v1/ride/template", "owner_session",
        query=[q("ride_template_id", "{{ride_template_id}}")],
        desc="Deletes one of your own templates. Another driver's template id is not found.",
        examples=["Delete ride template", "Another driver deletes the template (refused)"]),
    req("Passenger Ride Request", "POST", "/api/v1/passenger/ride/request", "open_token",
        body={"startDatetime": "{{ride_date}} 15:30:00", "estimatedEndDatetime": "{{ride_date}} 17:00:00",
              "numberOfSeats": 2, "startLocation": "Location A", "endLocation": "Location B",
              "routeDetails": "via gt road", "contactNumber": "+923301221121"},
        tests=save("ride_request_id", "r.data.requestId"),
        examples=["Passenger ride request", "Ride request for a time already passed (refused)", "Ride request with markup (refused)"]),
    req("Get A Posted Ride Request", "GET", "/api/v1/ride/request", "open_token",
        query=[q("request_id", "{{ride_request_id}}")],
        desc="request_id accepts the id or the short code from the openUrl above.",
        examples=["Get a posted ride request"]),
    req("Get Ride Requests", "GET", "/api/v1/driver/ride/requests", "owner_session",
        query=[q("page", "1")], examples=["Get ride requests"]),
    req("Get Announcements", "GET", "/api/v1/announcements", "open_token", examples=["Get announcements"]),
    req("Driver Notifications", "GET", "/api/v1/user/notifications", "owner_session",
        examples=["Driver notifications"]),

    req("Driver Books A Seat For A Phone Caller", "POST", "/api/v1/driver/seat/book", "owner_session",
        body={"rideId": "{{ride_id}}", "name": "Phone Caller", "mobileNumber": "+923001112233",
              "code": "{{ride_code}}", "seats": 1, "isBook": True},
        desc=("The older way to fill a ride board post: someone calls the driver directly, and the driver enters "
              "the booking on their behalf. code is the ride's own code, read off Get One Ride. Send isBook "
              "false with the same body to release the seat again. seats must be positive — zero or negative "
              "is refused."),
        tests=save("driver_booking_id", "r.data.bookingId"),
        examples=["Driver books a seat for a phone caller", "Book a seat with a negative seat count (refused)"]),
    req("Driver's Bookings On A Ride", "GET", "/api/v1/driver/bookings", "owner_session",
        query=[q("ride_id", "{{ride_id}}")],
        desc="Only the driver of the ride sees its bookings; for anybody else the ride is not found.",
        examples=["Driver's bookings on the ride", "Another driver reads the ride's bookings (refused)"]),
    req("Reserve (Confirm) A Booking", "GET", "/api/v1/driver/booking/reserve", "owner_session",
        query=[q("booking_id", "{{driver_booking_id}}")], examples=["Reserve (confirm) a booking"]),
    req("Passenger Books A Seat Directly", "POST", "/api/v1/passenger/seat/book", "open_token",
        body={"rideId": "{{ride_id}}", "name": "Direct Rider", "mobileNumber": "+923001112244",
              "seats": 1, "code": "{{ride_code}}"},
        desc=("The open-board equivalent: a rider with the ride's code books straight from the app, no phone "
              "call needed. seats must be positive — zero or negative is refused. One booking per number per "
              "ride: unbook it to change the seats.\n\n"
              "A ride takes 10 wrong codes an hour, counted per ride whoever sends them. A wrong code is refused "
              "like a full ride, so the refusal never says whether the code was right. After the tenth, every "
              "booking with a code is refused with 429 until the hour from the first wrong code is up, the right "
              "code included, and the driver is pushed ride_code_locked once. The driver can still book riders "
              "themselves (Driver Books A Seat). A right code, a full ride or a repeat booking never counts. Both "
              "limits are auth.rideCode.maxFailedAttempts and lockoutSeconds in the configuration."),
        examples=["Passenger books a seat directly", "Passenger books a seat with a negative seat count (refused)",
                  "The same number books the ride again (refused)",
                  "Book a seat on a ride whose driver stopped driving (refused)",
                  "A wrong code is refused like any other refusal",
                  "A rider with the right code still books after nine wrong ones",
                  "The right code while booking is paused (refused)"]),
    req("Passenger Cancels A Seat", "DELETE", "/api/v1/passenger/seat/book", "open_token",
        body={"bookingId": "{{driver_booking_id}}", "mobileNumber": "+923001112244"},
        desc=("A rider gives a booking back with its id and the number it was made with. The seats are free to "
              "book again and the ride's driver is pushed seat_cancelled. A booking that is not theirs is not found.")),
    req("Driver Cancels A Seat", "DELETE", "/api/v1/driver/seat/book", "owner_session",
        query=[q("booking_id", "{{driver_booking_id}}")],
        desc=("A driver cancels a booking on one of their own rides. The seats are freed and the rider is pushed "
              "seat_cancelled when they have an account (a rider who booked by number alone has no app).")),
    req("Rate The Driver", "POST", "/api/v1/driver/rate", "open_token",
        body={"driverId": "{{owner_id}}", "rideId": "{{ride_id}}", "mobileNumber": "+923001112244", "rating": 5},
        desc="Left after a ride. Public because the rider who is rating may not hold a driver session.",
        examples=["Rate the driver"]),

    req("Cancel Ride Series", "DELETE", "/api/v1/ride/series", "owner_session",
        query=[q("ride_id", "{{ride_id}}")],
        desc=("Cancels every ride of the series the given ride belongs to, the parent and all its repeats. Rides "
              "with bookings or starting within the cancellation window are skipped with the reason. Kept last "
              "in this folder because it cancels the ride the requests above use."),
        examples=["Cancel the ride series"]),
]}

# ------------------------------------------------ 9 account lifecycle ----
# a throwaway driver and passenger, kept separate from the accounts every other
# folder depends on, so deleting them here never breaks a request that runs later
lifecycle = {"name": "9 · Account Lifecycle & Support", "item": [
    req("Lifecycle Driver · Register", "POST", "/api/v1/user/register/driver", "open_token",
        body={"deviceId": "lc", "mobile": "+923400000008", "name": "Lifecycle Driver",
              "password": "Golang@12122", "gender": "male"},
        desc="A disposable account used only to demonstrate the self-service calls below.",
        examples=["Lifecycle driver · Register"]),
    req("Unverified Account · Wrong Password (refused)", "POST", "/api/v1/user/login", "open_token",
        body={"deviceId": "lc", "mobile": "+923400000008", "password": "Not@thePassword1"},
        desc=("Signing in to an account still waiting on its code re-sends the code, but only once the password "
              "is right; a wrong one is refused like any other and nothing is texted."),
        examples=["Unverified account, wrong password (refused)"]),
    req("Resend OTP", "POST", "/api/v1/otp/resend", "open_token",
        query=[q("mobile_number", "+923400000008"), q("otp_operation", "ACTIVATE_ROLE_DRIVER")],
        desc=("Issues a fresh code whenever something still waits on one: a role being activated, a forgotten "
              "password or pin, or a password or pin change being confirmed. It works after the last code "
              "expired or was guessed at too often. With nothing waiting, or for a number nobody has, it is "
              "refused with the same message."),
        tests=save("lifecycle_otp", "r.data.tempOTP"), examples=["Resend OTP"]),
    req("Lifecycle Driver · Verify OTP", "POST", "/api/v1/otp/verify", "open_token",
        body={"mobile": "+923400000008", "otp": "{{lifecycle_otp}}", "operation": "ACTIVATE_ROLE_DRIVER"},
        examples=["Lifecycle driver · Verify OTP"]),
    req("Lifecycle Driver · Login", "POST", "/api/v1/user/login", "open_token",
        body={"deviceId": "lc", "mobile": "+923400000008", "password": "Golang@12122"},
        tests=save("lifecycle_driver_session", "r.data.sessionId"), examples=["Lifecycle driver · Login"]),
    req("Resend Once Nothing Is Waiting (refused)", "POST", "/api/v1/otp/resend", "open_token",
        query=[q("mobile_number", "+923400000008"), q("otp_operation", "ACTIVATE_ROLE_DRIVER")],
        examples=["Resend once nothing is waiting (refused)"]),
    req("Forgot Password · A Number Nobody Has", "GET", "/api/v1/user/password/forgot", "open_token",
        query=[q("mobile_number", "+923499999999")],
        desc="The same answer as for a registered number, so it cannot be used to find out who is registered. Nothing is sent.",
        examples=["Forgot password for a number nobody has"]),
    req("Lifecycle Driver · Set Pin", "POST", "/api/v1/driver/pin", "lifecycle_driver_session",
        body={"pin": "151515"}, headers={"Content-Type": "application/json"}, examples=["Lifecycle driver · Set pin"]),

    req("Driver · Change Password, Wrong Current One", "POST", "/api/v1/user/password/reset",
        "lifecycle_driver_session",
        body={"oldPassword": "not the real password", "newPassword": "Golang@12124"},
        desc="Authenticated, needs the current password. This one is wrong, so no OTP is even sent.",
        examples=["Driver · Change password, wrong current one (refused)"]),
    req("Driver · Change Password", "POST", "/api/v1/user/password/reset", "lifecycle_driver_session",
        body={"oldPassword": "Golang@12122", "newPassword": "Golang@12124"},
        desc="Correct current password: sends a confirmation OTP. The password is still the old one until it's verified.",
        tests=save("lifecycle_reset_otp", "r.data.tempOTP"), examples=["Driver · Change password"]),
    req("Driver · Confirm The Password Change", "POST", "/api/v1/otp/verify", "open_token",
        body={"mobile": "+923400000008", "otp": "{{lifecycle_reset_otp}}", "operation": "UPDATE_PASSWORD"},
        desc=("No password in the body this time — the new one was already cached by Change Password above. "
              "The new password signs the account out, whoever held its session, so sign in again below."),
        examples=["Driver · Confirm the password change"]),
    req("Lifecycle Driver · Sign In After The Password Change", "POST", "/api/v1/user/login", "open_token",
        body={"deviceId": "lc", "mobile": "+923400000008", "password": "Golang@12124"},
        tests=save("lifecycle_driver_session", "r.data.sessionId"),
        examples=["Driver · Sign in after the password change"]),

    req("Driver · Forgot Pin", "GET", "/api/v1/driver/pin/forgot", "open_token",
        query=[q("mobile_number", "+923400000008")],
        tests=save("lifecycle_reset_otp", "r.data.tempOTP"), examples=["Driver · Forgot pin"]),
    req("Driver · Confirm The New Pin", "POST", "/api/v1/otp/verify", "open_token",
        body={"mobile": "+923400000008", "otp": "{{lifecycle_reset_otp}}", "operation": "FORGOT_PIN", "pin": "161616"},
        examples=["Driver · Confirm the new pin"]),
    req("Driver · Change Pin", "POST", "/api/v1/driver/pin/reset", "lifecycle_driver_session",
        body={"oldPin": "161616", "newPin": "171717"},
        tests=save("lifecycle_reset_otp", "r.data.tempOTP"), examples=["Driver · Change pin"]),
    req("Driver · Confirm The Pin Change", "POST", "/api/v1/otp/verify", "open_token",
        body={"mobile": "+923400000008", "otp": "{{lifecycle_reset_otp}}", "operation": "UPDATE_PIN"},
        examples=["Driver · Confirm the pin change"]),

    req("Switch A Role Off Or Back On", "PATCH", "/api/v1/user/role/status", "lifecycle_driver_session",
        body={"role": "driver", "status": "inactive"},
        tests=save("lifecycle_driver_session", "r.data.sessionId"),
        desc=("Self-service, distinct from an admin suspension — send status active to switch back on. "
              "A role an admin suspended cannot be switched by its owner, here or by registering it again; only an admin can restore it. "
              "Returns the account's roles and a new sessionId listing the roles active now, so a role "
              "switched back on is usable straight away. "
              "One role at a time: somebody who drives and rides can stop driving and go on riding, and "
              "their account, their vehicles and their history stay where they are.\n\n"
              "The last thing an account can still do cannot be switched off. Signing in only hands back "
              "a token for a role you can act in, so an account with nothing active could never switch "
              "anything back on — that request is refused and the account should be deleted instead. "
              "The owner of a live Pick & Drop service cannot switch driving off; they disable the service first."),
        examples=["Driver · Switch own driving off", "Driver · Switch own driving back on",
                  "A ride whose driver stopped driving is not found",
                  "Book a seat on a ride whose driver stopped driving (refused)",
                  "Driver · Switch off the only role there is (refused)",
                  "Owner switches driving off while running the service (refused)"]),

    req("Add A Role, Keep Going On The New Session", "POST", "/api/v1/user/role", "lifecycle_driver_session",
        body={"role": "passenger"},
        tests=save("lifecycle_driver_session", "r.data.sessionId"),
        desc=("The token you are holding lists the roles you had when it was minted, so the response hands back "
              "a new sessionId that carries the new role. Use it in place of the old one; signing in again "
              "is not needed."),
        examples=["Lifecycle driver · Also take up riding"]),

    req("Lifecycle Passenger · Register", "POST", "/api/v1/user/register/passenger", "open_token",
        body={"deviceId": "lcp", "mobile": "+923400000009", "name": "Lifecycle Passenger",
              "gender": "female", "password": "Golang@12122"},
        tests=save("lifecycle_passenger_otp", "r.data.tempOTP"),
        desc=("Names are trimmed and their spaces collapsed first, so a name made only of spaces is refused. "
              "Names never carry < or >, and only Pakistani (+92) numbers can open an account.\n\n"
              "While a code is out for a number, only the password that began the registration may begin it "
              "again, for 15 minutes."),
        examples=["Lifecycle passenger · Register", "Register with a name made of spaces (refused)",
                  "Register with markup in the name (refused)", "Register a number from outside Pakistan (refused)",
                  "Register again with another password while a code is out (refused)"]),
    req("Lifecycle Passenger · Verify OTP", "POST", "/api/v1/otp/verify", "open_token",
        body={"mobile": "+923400000009", "otp": "{{lifecycle_passenger_otp}}", "operation": "ACTIVATE_ROLE_PASSENGER"},
        examples=["Lifecycle passenger · Verify OTP"]),
    req("Lifecycle Passenger · Login", "POST", "/api/v1/user/login", "open_token",
        body={"deviceId": "lcp", "mobile": "+923400000009", "password": "Golang@12122"},
        tests=save("lifecycle_passenger_session", "r.data.sessionId"), examples=["Lifecycle passenger · Login"]),
    req("Passenger · Change Password", "POST", "/api/v1/user/password/reset", "lifecycle_passenger_session",
        body={"oldPassword": "Golang@12122", "newPassword": "Golang@12123"},
        desc="Two-step like the driver's: a confirmation OTP first, nothing changes until it's verified.",
        tests=save("lifecycle_passenger_reset_otp", "r.data.tempOTP"), examples=["Passenger · Change password"]),
    req("Passenger · Confirm The Password Change", "POST", "/api/v1/otp/verify", "open_token",
        body={"mobile": "+923400000009", "otp": "{{lifecycle_passenger_reset_otp}}",
              "operation": "UPDATE_PASSWORD"},
        examples=["Passenger · Confirm the password change"]),
    req("Lifecycle Passenger · Sign In After The Password Change", "POST", "/api/v1/user/login", "open_token",
        body={"deviceId": "lcp", "mobile": "+923400000009", "password": "Golang@12123"},
        tests=save("lifecycle_passenger_session", "r.data.sessionId"),
        examples=["Passenger · Sign in after the password change"]),
    req("Passenger · Forgot Password", "GET", "/api/v1/user/password/forgot", "open_token",
        query=[q("mobile_number", "+923400000009")],
        desc=("Always 200 whether or not the number is registered. Sends a confirmation OTP — nothing changes yet. "
              "Shown on the passenger because a number is sent at most five codes an hour."),
        tests=save("lifecycle_passenger_reset_otp", "r.data.tempOTP"), examples=["Passenger · Forgot password"]),
    req("Passenger · Confirm The New Password", "POST", "/api/v1/otp/verify", "open_token",
        body={"mobile": "+923400000009", "otp": "{{lifecycle_passenger_reset_otp}}",
              "operation": "FORGOT_PASSWORD", "password": "Golang@12125"},
        desc="The new password travels with this call. Like a change, it signs the account out everywhere.",
        examples=["Passenger · Confirm the new password", "Passenger · The session from before the reset (refused)"]),
    req("Lifecycle Passenger · Sign In With The New Password", "POST", "/api/v1/user/login", "open_token",
        body={"deviceId": "lcp", "mobile": "+923400000009", "password": "Golang@12125"},
        tests=save("lifecycle_passenger_session", "r.data.sessionId"),
        examples=["Passenger · Sign in with the new password"]),
    req("Passenger · Give Up Riding", "DELETE", "/api/v1/passenger/delete", "lifecycle_passenger_session",
        desc=("Gives up the passenger role and everything that hung off it. The account itself only goes "
              "when this was the last role it held, so somebody who also drives keeps it."),
        examples=["Passenger · Give up riding"]),
    req("Driver · Give Up Driving", "DELETE", "/api/v1/driver/delete", "lifecycle_driver_session",
        body={"pin": "171717"}, headers={"Content-Type": "application/json"},
        desc=("Gives up the driver role with its vehicles, rides and Pick & Drop ties. Like the passenger "
              "one, it leaves the person behind it alone unless this was their last role. Refused while a ride "
              "still to come has seats booked (the riders are unbooked or the ride finishes first)."),
        examples=["Driver · Give up driving", "Driver · Give up driving while a rider holds a seat (refused)"]),

    req("Get In Touch", "POST", "/api/v1/approach", "open_token",
        body={"name": "Interested Fleet Owner", "number": "+923001234599", "email": "owner@example.com",
              "message": "We run 12 vans in Lahore, interested in Pick & Drop", "type": "contact"},
        desc="Public contact form, unrelated to any account — type is contact or complain.",
        examples=["Get in touch"]),
]}

# ----------------------------------------------- 10 parent and sub accounts ----
SUB = "X-Sub-Account"
sub_accounts = {"name": "10 · Parent & Sub Accounts", "description": (
    "A passenger can turn on the parent account type and make up to ten managed sub accounts, for a child "
    "for instance. A sub account has no number and no password and is never signed into. The parent signs "
    "in as themselves and names the sub account in the X-Sub-Account header, and every passenger request "
    "sent with it (Pick & Drop, availability, shifts, attendance, history, ratings, shift requests and "
    "notifications) is carried out as that sub account. The owner of a service sees the sub account by its "
    "own name, reachable on its parent's number. The sub account management calls below ignore the header, "
    "they are always the parent's own."), "item": [
    *passenger_account("Parent", "Pari Parent", "female", "+923421000001", "parent-app",
                       "parent_session", "parent_id", "parent_otp"),

    req("Turn The Parent Account Type On", "PUT", "/api/v1/passenger/account-type", "parent_session",
        body={"accountType": "parent"},
        desc=("accountType is standard or parent. parent allows maxSubAccounts (10) sub accounts, and more types "
              "that can have sub accounts can be added later without changing this call. Turning it back to "
              "standard is refused while any sub account is left."),
        examples=["Turn the parent account type on", "Unknown account type (refused)",
                  "A sub account type cannot be chosen (refused)",
                  "Turn the parent type off with sub accounts (refused)"]),

    req("Create A Sub Account", "POST", "/api/v1/passenger/sub-account", "parent_session",
        body={"name": "Waqar", "gender": "male"},
        desc=("Names must be 3 to 128 characters and different from the parent's other sub accounts, ignoring "
              "case and extra spaces. A standard account is refused, and so is an eleventh sub account."),
        tests=save("waqar_id", "r.data.id"),
        examples=["Create sub account Waqar", "Make a sub account on a standard account (refused)",
                  "Same name again (refused)", "Invalid gender (refused)", "Name too short (refused)",
                  "An eleventh sub account (refused)"]),

    req("Create Another Sub Account", "POST", "/api/v1/passenger/sub-account", "parent_session",
        body={"name": "Zainab", "gender": "female"},
        tests=save("zainab_id", "r.data.id"), examples=["Create sub account Zainab"]),

    req("List Sub Accounts", "GET", "/api/v1/passenger/sub-accounts", "parent_session",
        desc="The caller's sub accounts, oldest first, with the account type and the limit it allows.",
        examples=["List the sub accounts", "Sub accounts of a standard account"]),

    req("Rename A Sub Account", "PATCH", "/api/v1/passenger/sub-account", "parent_session",
        body={"subAccountId": "{{waqar_id}}", "name": "Waqar Ahmed", "gender": "male"},
        examples=["Rename a sub account", "Rename to a sibling's name (refused)",
                  "Another parent's sub account is not found"]),

    req("Request To Join As A Sub Account", "POST", "/api/v1/passenger/pickdrop/request", "parent_session",
        body={"serviceId": "{{service_id}}"}, headers={SUB: "{{waqar_id}}"},
        desc=("The same call a passenger makes, sent with the X-Sub-Account header so the request is made by "
              "the sub account. Another sub account of the same parent can join the very same service, each "
              "with its own name. Naming a sub account that is not the caller's, or a caller that is not a "
              "parent, is refused with 403."),
        examples=["Sub account Waqar asks to join the service", "Sub account Zainab asks to join the same service",
                  "Waqar asks again (refused)", "Naming somebody else's sub account (refused)",
                  "Naming an id that does not exist (refused)", "A standard passenger names a sub account (refused)"]),

    req("Sub Account Memberships", "GET", "/api/v1/passenger/pickdrop", "parent_session",
        headers={SUB: "{{waqar_id}}"}, examples=["Waqar's memberships"]),

    req("Sub Account Shifts", "GET", "/api/v1/passenger/shifts", "parent_session",
        query=[q("page", "1")], headers={SUB: "{{zainab_id}}"}, examples=["Zainab's shifts"]),

    req("Sub Account Marks Absent", "PATCH", "/api/v1/passenger/shift/attendance", "parent_session",
        body={"shiftId": "{{shift_id}}", "date": "{{start_date}}", "status": "absent"},
        headers={SUB: "{{zainab_id}}"},
        desc="Attendance belongs to the sub account, the parent has nothing to mark on a shift only a sub account rides.",
        examples=["Zainab marks herself absent", "The parent has nothing to mark on that shift"]),

    req("Sub Account Notifications", "GET", "/api/v1/user/notifications", "parent_session",
        query=[q("page", "1")], headers={SUB: "{{waqar_id}}"},
        desc=("What is sent to a sub account is stored under it, so naming it lists its notifications. The push "
              "itself reaches the parent's phone, with the sub account's name in front of the title."),
        examples=["Waqar's notifications", "Naming somebody else's sub account on notifications (refused)"]),

    req("Delete A Sub Account", "DELETE", "/api/v1/passenger/sub-account", "parent_session",
        query=[q("sub_account_id", "{{zainab_id}}")],
        desc=("Takes the sub account off every active shift with its seat given back, ends its Pick & Drop "
              "memberships and archives its availability and shift requests. Giving up riding as the parent "
              "does the same for all of them."),
        examples=["Delete Zainab", "Delete somebody else's sub account (refused)",
                  "A deleted sub account can no longer be named"]),
]}

# ------------------------------------------------ 11 fees and driver payments ----
# this month and the next in Pakistan time, set by the first request of the folder
MONTHS = [
    "const now = new Date(Date.now() + 5 * 3600 * 1000);",
    "const next = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1));",
    "pm.environment.set('this_month', now.toISOString().slice(0, 7));",
    "pm.environment.set('next_month', next.toISOString().slice(0, 7));",
    "pm.environment.set('an_hour_ago', new Date(now.getTime() - 3600 * 1000).toISOString().slice(0, 16).replace('T', ' '));",
]
def record_first(path, session, body_js, var):
    """A pre-request script that records a fresh payment and keeps its id in var, so a
    withdraw request has something of its own to take back."""
    return [
        "pm.sendRequest({",
        f"    url: pm.variables.get('base-url') + '{path}',",
        "    method: 'POST',",
        f"    header: {{'Content-Type': 'application/json', 'Authorization': 'Bearer ' + pm.environment.get('{session}')}},",
        f"    body: {{mode: 'raw', raw: JSON.stringify({body_js})}}",
        "}, (err, res) => {",
        f"    if (!err && res.json().data) pm.environment.set('{var}', res.json().data.paymentId);",
        "});",
    ]


fees = {"name": "11 · Fees & Driver Payments", "description": (
    "Money changes hands outside the app; the app only keeps track of it.\n\n"
    "PASSENGER FEES. The owner sets each passenger's monthly fee, in force from a month on until it is set again "
    "from a later month, so changing it never rewrites a month before. A passenger, or a parent for a sub "
    "account with the X-Sub-Account header, says what they paid toward a month: amount in whole rupees, when "
    "it was paid as YYYY-MM-DD HH:MM in Pakistan time (now when left out, never in the future) and an optional "
    "note of up to 200 characters. A payment is never changed afterwards, paying in parts is one payment per "
    "part. It is claimed until the owner confirms it, or disputes it when the money never came; a disputed "
    "payment can still be confirmed later, a confirmed one is final. Until the owner answers it the passenger "
    "can withdraw it; a withdrawn payment counts nowhere and can no longer be decided. The owner can also write down cash handed "
    "to them, confirmed from the start, and remind everybody still owing a month, once a day.\n\n"
    "A passenger owes for every month they belonged to the service at any point, and can pay one month ahead "
    "while a member. A month is paid once what was paid (not disputed, confirmed or not) reaches the fee, "
    "partial below it, pending when nothing was paid; with no fee set, any payment makes it paid.\n\n"
    "DRIVER PAYMENTS. The owner writes down what they paid a driver of their service, on any date, belonging to "
    "no month. The driver says whether it reached them: not received can still turn into received, received is "
    "final. Until the driver answers, the owner can withdraw the payment; it then counts nowhere and can no "
    "longer be acknowledged. Both sides are pushed (type pickdrop_fee or pickdrop_driver_payment in the data)."), "item": [
    req("Set Monthly Fees", "PUT", "/api/v1/pickdrop/fees", "owner_session",
        body={"fromMonth": "{{this_month}}", "fees": [{"passengerId": "{{passenger1_id}}", "amount": 5000},
                                                       {"passengerId": "{{passenger2_id}}", "amount": 4000}]},
        prerequest=MONTHS,
        desc=("Up to 100 passengers at once, all or none. fromMonth (YYYY-MM) defaults to this month; setting a fee "
              "again from the same month replaces it, an amount of 0 takes it away from that month on. Each "
              "passenger has to be, or have been, a passenger of the service. The pre-request script sets "
              "this_month, next_month and an_hour_ago for the rest of the folder."),
        examples=["Set monthly fees", "Change a fee from next month", "Set a fee for somebody who never joined (refused)",
                  "Set a fee twice in one call (refused)", "A member driver sets fees (refused)"]),

    req("Passenger Says They Paid", "POST", "/api/v1/passenger/pickdrop/fee/payment", "passenger_session",
        body={"serviceId": "{{service_id}}", "month": "{{this_month}}", "amount": 3000, "paidAt": "{{an_hour_ago}}",
              "note": "Bank transfer, reference 4471"},
        tests=save("fee_payment_id", "r.data.paymentId"),
        desc=("Tells the owner a payment toward a month was made outside the app. It starts claimed and can never be "
              "changed; pay in parts by sending one per part. paidAt and note are optional. Refused for a month the "
              "passenger did not belong to the service, more than one month ahead, a closed service, or a paidAt in "
              "the future. The owner is pushed."),
        examples=["Passenger pays part of the month", "Passenger pays the rest", "Pay ahead for next month",
                  "Pay the other service the passenger belongs to", "Pay for a month before joining (refused)",
                  "Pay two months ahead (refused)", "Pay with a date in the future (refused)",
                  "A note over 200 characters (refused)", "Pay nothing (refused)",
                  "Pay a month written the wrong way (refused)", "Pay a service never joined (refused)",
                  "Pay a service that has closed since (refused)"]),

    req("Withdraw My Payment", "DELETE", "/api/v1/passenger/pickdrop/fee/payment", "passenger_session",
        query=[q("payment_id", "{{fee_payment_to_withdraw}}")],
        prerequest=record_first("/api/v1/passenger/pickdrop/fee/payment", "passenger_session",
                                "{serviceId: pm.environment.get('service_id'), month: pm.environment.get('this_month'), "
                                "amount: 700, note: 'Wrong amount'}", "fee_payment_to_withdraw"),
        desc=("Takes back a payment the passenger said they made, while it is still claimed: once the owner "
              "confirms or disputes it, it stays. It then counts in no list or sum, the owner is pushed, and "
              "confirming it is refused. A "
              "parent withdraws a sub account's payment with the X-Sub-Account header. The pre-request script "
              "first records a payment of 700 to withdraw."),
        examples=["Passenger withdraws the payment", "Withdraw a disputed payment (refused)",
                  "Withdraw a payment twice (refused)", "Withdraw a confirmed payment (refused)",
                  "Withdraw somebody else's payment (refused)", "Withdraw a payment with no id (refused)"]),

    req("Parent Pays For A Sub Account", "POST", "/api/v1/passenger/pickdrop/fee/payment", "parent_session",
        body={"serviceId": "{{service_id}}", "month": "{{this_month}}", "amount": 3500,
              "note": "Waqar, paid in cash to the driver"},
        headers={"X-Sub-Account": "{{waqar_id}}"},
        desc=("The same call with the X-Sub-Account header: the payment is the sub account's, and recorderName shows "
              "the parent wrote it down."),
        examples=["Waqar's fee paid by his parent"]),

    req("My Fees", "GET", "/api/v1/passenger/pickdrop/fees", "passenger_session",
        query=[q("service_id", "{{service_id}}"), q("page", "1")],
        desc=("Every month the passenger belonged to the service up to this one, and every month paid toward (next "
              "month included), newest first, each with the fee in force, paid / confirmed / unconfirmed / "
              "disputed / outstanding, its status and its payments. The summary adds up every month. Readable for a "
              "service the passenger has left or that has closed."),
        examples=["Passenger's fees", "Passenger's fees before any fee is set", "Passenger's fees after the change", "Waqar's fees",
                  "The parent's own fees do not include Waqar's", "Fees of a service never joined (refused)"]),

    req("Fees Of A Month", "GET", "/api/v1/pickdrop/fees", "owner_session",
        query=[q("month", "{{this_month}}"), q("status", "pending", disabled=True), q("search", "ayes", disabled=True),
               q("service_id", "{{service_id}}", disabled=True), q("page", "1")],
        desc=("The owner's list of a month (this month when left out): everybody who belonged to the service at any "
              "point of it and anybody who paid toward it, by name, each with their payments. Each row's status is "
              "paid, partial (part of a set fee paid), pending (a fee is set and nothing is paid yet) or no_fee (no "
              "fee is set for the month and nothing was paid, so nothing is owed). Only partial and pending ever have "
              "something outstanding. The status filter takes those four, unconfirmed (claims still waiting on the "
              "owner) or all; search matches the name. "
              "The summary counts the whole month whatever the filter. A passenger deleted since keeps their name "
              "with isDeleted true. service_id reads a service the owner ran before."),
        examples=["Owner's list of the month", "Owner's month before any fee is set", "Owner lists passengers with no fee set",
                  "Owner lists who still owes", "Owner lists claims waiting on them",
                  "Owner looks a passenger up by name", "Owner's list after the dispute", "Third owner's list of the month",
                  "Unknown standing (refused)", "A member driver reads the owner's fees (refused)"]),

    req("Confirm Or Dispute Payments", "PATCH", "/api/v1/pickdrop/fee/payments", "owner_session",
        body={"decisions": [{"paymentId": "{{fee_payment_id}}", "action": "confirm"}]},
        desc=("Up to 100 at once, each in its own transaction, so one that cannot be applied comes back in skipped "
              "with the reason and the rest still apply. action is confirm or dispute, note is optional and is sent "
              "to the passenger. A claim can go either way, a disputed payment can still be confirmed, a confirmed "
              "one is final."),
        examples=["Owner confirms one payment and disputes the other", "Dispute a confirmed payment (skipped)",
                  "Confirm a disputed payment once the money turns up", "Confirm a withdrawn payment (skipped)",
                  "Decide another service's payment (skipped)",
                  "An owner whose service has closed decides payments (refused)"]),

    req("Record A Passenger's Payment", "POST", "/api/v1/pickdrop/fee/payment", "owner_session",
        body={"passengerId": "{{passenger2_id}}", "month": "{{this_month}}", "amount": 1500, "note": "Cash at pickup"},
        desc="Cash handed to the owner, written down by the owner and confirmed from the start. The passenger is pushed.",
        examples=["Owner records cash handed to them", "Owner records for somebody who never joined (refused)"]),

    req("One Passenger's Months", "GET", "/api/v1/pickdrop/fees/passenger", "owner_session",
        query=[q("passenger_id", "{{passenger2_id}}"), q("service_id", "{{service_id}}", disabled=True), q("page", "1")],
        desc="What the passenger sees in My Fees, for the owner.",
        examples=["Owner reads one passenger's months"]),

    req("Remind Who Still Owes", "POST", "/api/v1/pickdrop/fees/remind", "owner_session",
        body={"month": "{{this_month}}"},
        desc=("Pushes every passenger still owing all or part of the month (this month or one before it), with the "
              "amount left when a fee is set. Once a day per month."),
        examples=["Remind who still owes", "Remind again straight away (refused)", "Remind about next month (refused)"]),

    req("Pay A Driver", "POST", "/api/v1/pickdrop/driver/payment", "owner_session",
        body={"driverId": "{{driver2_id}}", "amount": 25000, "paidAt": "{{an_hour_ago}}", "note": "October salary"},
        tests=save("driver_payment_id", "r.data.paymentId"),
        desc=("The owner writes down a payment to a driver who is, or was, a driver of their service. paidAt and "
              "note are optional, as for fees. The driver is pushed."),
        examples=["Owner pays a driver", "Owner pays an advance", "Owner pays themselves (refused)",
                  "Owner pays a driver who never drove for them (refused)",
                  "A member driver records a driver payment (refused)", "A passenger records a driver payment (refused)"]),

    req("Withdraw A Driver Payment", "DELETE", "/api/v1/pickdrop/driver/payment", "owner_session",
        query=[q("payment_id", "{{driver_payment_to_withdraw}}")],
        prerequest=record_first("/api/v1/pickdrop/driver/payment", "owner_session",
                                "{driverId: pm.environment.get('driver2_id'), amount: 1234, note: 'Wrong driver'}",
                                "driver_payment_to_withdraw"),
        desc=("The owner takes back a payment they recorded, while the driver has not answered it (pending): "
              "once the driver says received or not_received, it stays. It then counts in no list or sum, the "
              "driver is pushed, and acknowledging it is refused. The pre-request script first records a payment of "
              "1234 to withdraw."),
        examples=["Owner withdraws the payment", "Withdraw a driver payment twice (refused)",
                  "Withdraw a payment the driver received (refused)",
                  "Withdraw a payment the driver marked not received (refused)",
                  "Another owner withdraws the payment (refused)", "The driver withdraws the payment (refused)"]),

    req("Driver Payments Of The Service", "GET", "/api/v1/pickdrop/driver/payments", "owner_session",
        query=[q("driver_id", "{{driver2_id}}", disabled=True), q("status", "not_received", disabled=True),
               q("start_date", "{{today}}", disabled=True), q("end_date", "{{today}}", disabled=True),
               q("service_id", "{{service_id}}", disabled=True), q("page", "1")],
        desc=("Newest first. status is pending, received, not_received or all; start_date and end_date (both "
              "included) narrow it to the days paid on. The summary adds up everything the filter leaves."),
        examples=["Owner's driver payments", "Owner's driver payments not received",
                  "Owner's payments to one driver over some days", "Dates the wrong way round (refused)"]),

    req("My Payments As A Driver", "GET", "/api/v1/pickdrop/payments/mine", "driver2_session",
        query=[q("status", "pending", disabled=True), q("page", "1")],
        desc="Every payment the driver was given, by every owner they drove for, with the service's name.",
        examples=["Driver's payments", "Driver's payments after the withdrawals"]),

    req("Acknowledge A Payment", "PATCH", "/api/v1/pickdrop/payment/acknowledge", "driver2_session",
        body={"paymentId": "{{driver_payment_id}}", "acknowledgement": "received", "note": "Got it, thanks"},
        desc=("acknowledgement is received or not_received, note is optional. The owner is pushed. Not received can "
              "still turn into received; received is final, and saying the same thing twice is refused."),
        examples=["Driver says the payment arrived", "Driver says the advance never came",
                  "The advance turns up after all", "Say received twice (refused)", "Say not received twice (refused)",
                  "Acknowledge somebody else's payment (refused)", "Acknowledge a withdrawn payment (refused)",
                  "Unknown acknowledgement (refused)"]),
]}

dashboards = {"name": "12 · Dashboards", "description": (
    "One call per dashboard tab, everything worked out in Pakistan time. Each figure is the same one the matching "
    "list endpoint adds up, so the tab can link through to it.\n\n"
    "DRIVER. Any driver: the rides they offer (the one under way or the next, upcoming seats, bookings waiting to "
    "be reserved, this month's completed and cancelled rides, seats sold and estimated fares, which are fare times "
    "seats booked since fares are paid outside the app), the Pick & Drop trips they drive (today, the trip under "
    "way or the next, whether it can be started now), payments owners made to them, and their rating with the "
    "latest reviews.\n\n"
    "OWNER. The owner of an active Pick & Drop service: members and free seats, waiting requests by kind, today's "
    "trips (who is on the road now, trips late to start, passengers travelling and absent), the next trip, the "
    "last 7 days, this month's fees as the Fees screen adds them up, this month's payments to drivers, and the "
    "30 day rating of the service's trips.\n\n"
    "Both carry attention: only the things waiting on the reader, each with a type to route on, a count, an "
    "amount when money is involved, a message to show as it is, and actions. The next ride, the next trip, each "
    "trip on the road and each late trip carry actions too.\n\n"
    "ACTIONS. Each is a ready request {kind, label, method, path, body}: send method and path (the query is "
    "already in it) with body as JSON, exactly as given. kind request: confirm with the reader, then send. kind "
    "list: GET it and show the list, acting on each item with that list's own calls. kind form: open a form "
    "that sends to it, body holds what is already known (add the rest, like an announcement's message). The "
    "requests with 'from the dashboard' in their example names were sent exactly this way."), "item": [
    req("Driver Dashboard", "GET", "/api/v1/driver/dashboard", "owner_session",
        desc=("The driver's tab. attention types: no_vehicle, trip_to_start, bookings_to_confirm, "
              "payments_to_acknowledge. rides.nextRide is the ride under way (inProgress true) or the next one; "
              "shifts.nextTrip the trip under way or the next one, canStart from an hour before it is due. "
              "rating.average is empty until the first rating."),
        examples=["Driver dashboard (ride share)", "Driver dashboard (shift driver)", "Driver dashboard (no vehicle)",
                  "Driver dashboard after reserving", "Driver dashboard as a passenger (refused)"]),

    req("Pending Bookings", "GET", "/api/v1/driver/bookings/pending", "owner_session",
        query=[q("page", "1")],
        tests=save("pending_booking_id", "r.data.bookings.length ? r.data.bookings[0].bookingId : undefined"),
        desc=("Every booking on the driver's active rides not reserved yet, the ride that starts soonest first, "
              "with the ride it is on. What the dashboard's Review bookings opens."),
        examples=["Pending bookings"]),

    req("Reserve Bookings", "PATCH", "/api/v1/driver/bookings/reserve", "owner_session",
        body={"bookingIds": ["{{pending_booking_id}}"]},
        desc=("Reserves 1 to 100 bookings at once by bookingId, what the dashboard's Reserve all sends. A booking "
              "already reserved, or not on one of the driver's active rides, comes back in skipped with the reason "
              "and the rest are still reserved."),
        examples=["Reserve all from the dashboard", "Reserve bookings again (skipped)",
                  "Another driver reserves the bookings (skipped)", "Reserve no bookings (refused)",
                  "Reserve the same booking twice in one call (refused)"]),

    req("Tell Passengers From The Dashboard", "POST", "/api/v1/shift/announcement", "driver2_session",
        body={"shiftId": "{{shift_id}}", "message": "Running five minutes late tomorrow"},
        desc=("A form action as the app sends it: the dashboard gives {shiftId}, the driver adds message. Any "
              "action is sent the same way, method, path and body as given."),
        examples=["Tell passengers from the dashboard"]),

    req("Owner Dashboard", "GET", "/api/v1/pickdrop/dashboard", "owner_session",
        desc=("The owner's tab for their active service. attention types, most urgent first: trips_not_started, "
              "join_requests, fee_claims, fees_outstanding, payments_not_received, missed_trips. today.onTheRoad "
              "lists the trips under way with how far each has got; nextTrip is the next trip still to start, "
              "today or later. lastDays.completionRate is the share of the last 7 days' trips completed."),
        examples=["Owner dashboard", "Owner dashboard (claims waiting)",
                  "Owner dashboard for a driver who owns no service (refused)"]),

    req("Open A List From The Dashboard", "GET", "/api/v1/pickdrop/fees", "owner_session",
        query=[q("month", "{{this_month}}"), q("status", "unconfirmed"), q("page", "1")],
        desc=("A list action as the app sends it, here the owner's Confirm or dispute: GET the path as given and "
              "show the list, then act on each item with that screen's own calls (PATCH /pickdrop/fee/payments "
              "here)."),
        examples=["Owner opens the claims from the dashboard", "Owner opens the payments not received from the dashboard"]),
]}

sharing = {"name": "14 · Share Links", "description": (
    "Anything a user can pass on has a link, and the link is the openUrl the API gives out. Opening it needs no "
    "sign in: it sends the browser on to the app (302), which then reads the thing with the reader's own login. "
    "These requests are not under /api/v1.\n\n"
    "RIDES AND RIDE REQUESTS. /r/{code} and /rq/{code}, temporary: they stop opening once the ride is over or "
    "cancelled.\n\n"
    "SHIFTS AND SHIFT REQUESTS. /s/{code} opens ?page=shift&shift_id=, /sr/{code} opens ?page=shiftrequests&"
    "request_id=. Temporary like a ride's: a shift's link stops once the shift is deleted or has ended, a "
    "request's once the passenger takes it back or leaves. openUrl comes on the create response and on every "
    "shift summary (while the shift is active) and shift request.\n\n"
    "PICK & DROP ADVERTISEMENTS. /ad/{code} opens ?page=advertisement&advertisement_id=. Persistent like a service link. openUrl comes on the create response, the owner's list and the public advertisement search.\n\n"
    "PICK & DROP SERVICES. /p/{code} opens ?page=pickdrop&service_id=. PERSISTENT: the code belongs to the service "
    "for good, is kept in the database, and survives a restart or a wiped cache. It opens the service for as long "
    "as its owner offers it and sends to ?page=expired while the service is disabled. openUrl comes on the "
    "enable response, on GET /pickdrop and on the passenger and driver service searches.\n\n"
    "Every request here takes the last segment of an openUrl. The create requests of folders 2, 5 and 6 save it "
    "into service_code, shift_code and shift_request_code. An unknown or finished code redirects to ?page=expired."
), "item": [
    req("Open A Shift Link", "GET", "/s/{{shift_code}}", "owner_session",
        desc="302 to ?page=shift&shift_id=<id> while the shift is active, to ?page=expired after it is deleted or ended.",
        examples=["Share · open a shift link", "Share · a code nobody owns"]),
    req("Open A Shift Request Link", "GET", "/sr/{{shift_request_code}}", "passenger3_session",
        desc="302 to ?page=shiftrequests&request_id=<id> while the request stands, to ?page=expired once it is taken back.",
        examples=["Share · open a shift request link", "Share · a taken back request link stops opening"]),
    req("Open A Pick & Drop Service Link", "GET", "/p/{{service_code}}", "owner_session",
        desc=("302 to ?page=pickdrop&service_id=<id>. The link never changes for a service and works for as long "
              "as the owner offers it; a disabled service redirects to ?page=expired."),
        examples=["Share · open a service link"]),
    req("Open An Advertisement Link", "GET", "/ad/{{advertisement_code}}", "owner_session",
        desc=("302 to ?page=advertisement&advertisement_id=<id>. PERSISTENT: the code is the advertisement's own, "
              "kept in the database; it opens while the advertisement exists and its service is offered, and "
              "redirects to ?page=expired after the owner deletes it or disables the service. Saved by Create "
              "Advertisement into advertisement_code.")),
]}

CONSOLE_PERMS = (
    "ROLES. Every admin holds exactly one fixed role, which is what the console shows and hides by. A request the "
    "role is not allowed answers 403 'Your admin role is not allowed to do this'. The role is read on every "
    "request, so changing it takes effect at once and the admin is signed out to see the new menus.\n\n"
    "  super_admin  everything, and the only role that sees the audit log and manages admins\n"
    "  operations   overview, users (view + suspend + delete), verifications, rides and shifts, broadcasts, "
    "complaints (view)\n"
    "  support      overview, users (view), rides, broadcasts (view + send), complaints (view + manage)\n"
    "  finance      overview, users (view), rides, settings (view + edit)\n\n"
    "PERMISSIONS. overview.view, users.view, users.manage, verifications.manage, rides.view, broadcast.view, "
    "broadcast.send, complaints.view, complaints.manage, settings.view, settings.manage, admins.manage, audit.view. "
    "GET /admin/me and the login response carry the admin's role and its permission list.")

console = {"name": "15 · Admin Console: Roles, Audit, Complaints, Settings", "description": (
    "What turns the admin console from one all powerful login into a team tool.\n\n" + CONSOLE_PERMS +
    "\n\nAUDIT. Every admin action is written down after it succeeds (who, what, which record, the detail, the "
    "address) and never changed: logins, suspending or deleting a driver or passenger, deciding a verification, "
    "broadcasts and announcements, everything in this folder. The trail outlives an admin who is deleted.\n\n"
    "Run it with the super admin (admin_session) and the passenger of folder 3 (passenger_session)."), "item": [
    req("Who Am I", "GET", "/api/v1/admin/me", "admin_session",
        tests=save("admin_id", "r.data.admin.id"),
        desc=("The signed in admin as {admin: {id, name, username, mobile, role, status, permissions, lastLoginAt}}. "
              "Any admin may read it. permissions is the real list for the role, never a wildcard."),
        examples=["Console · me"]),

    req("Create An Admin", "POST", "/api/v1/admin/admin", "admin_session",
        body={"username": "support.sara", "name": "Sara Support", "password": "Str0ng@Passw0rd", "role": "support", "mobile": "+923001234567"},
        tests=save("new_admin_id", "r.data.id"),
        desc=("Needs admins.manage. role is super_admin, operations, support or finance. The password needs upper "
              "and lower case letters, a digit and a special character; the username is 5 to 50 characters, "
              "unique whatever the case. mobile is optional and unique; a taken username or mobile is a 409."),
        examples=["Console · create admin", "Admin · create admin (with mobile)", "Console · weak password refused", "Console · unknown role refused"]),

    req("List Admins", "GET", "/api/v1/admin/admins", "admin_session",
        query=[q("page", "1"), q("search", "", True), q("role", "", True), q("status", "", True)],
        desc="Needs admins.manage. search matches name or username; role and status filter.",
        examples=["Console · list admins", "Console · support is refused the admin list"]),

    req("Change An Admin's Role Or Status", "PATCH", "/api/v1/admin/admin", "admin_session",
        query=[q("admin_id", "{{new_admin_id}}")], body={"role": "operations"},
        desc=("Needs admins.manage. Send any of name, role, status (active or inactive); only what is sent changes. "
              "Changing the role or suspending signs the admin out. Nobody may change their own role or status: "
              "ask another super admin."),
        examples=["Console · change an admin role", "Console · cannot change own role"]),

    req("Reset An Admin's Password", "POST", "/api/v1/admin/password/reset", "admin_session",
        query=[q("admin_id", "{{new_admin_id}}")], body={"newPassword": "An0ther@Passw0rd"},
        desc="Needs admins.manage. Sets a new password and signs that admin out everywhere.",
        examples=["Console · reset an admin password", "Admin · reset password (generated)"]),

    req("Change My Password", "POST", "/api/v1/admin/password", "admin_session",
        body={"currentPassword": "{{admin_password}}", "newPassword": "{{new_admin_password}}"},
        desc=("Any admin, for their own account; the current password is required. Other sessions are signed out, "
              "this one stays. Set new_admin_password in your environment first. After changing it, update "
              "admin_password to match."),
        examples=["Console · change own password", "Console · wrong current password refused"]),

    req("Delete An Admin", "DELETE", "/api/v1/admin/admin", "admin_session",
        query=[q("admin_id", "{{new_admin_id}}")],
        desc=("Needs admins.manage. Takes the console role away and signs them out; the account itself goes only if "
              "that was all it was. Their audit trail stays. Nobody deletes themselves."),
        examples=["Console · delete an admin", "Console · cannot delete self"]),

    req("Audit Log", "GET", "/api/v1/admin/audit", "admin_session",
        query=[q("page", "1"), q("admin_id", "", True), q("action", "complaint.", True), q("target_type", "", True),
               q("target_id", "", True), q("from", "", True), q("to", "", True)],
        desc=("Needs audit.view, super admin only. Newest first. action is a prefix: driver. finds every driver "
              "action, admin.login only logins. from and to are YYYY-MM-DD and include the whole of both days. "
              "Actions: admin.login, admin.create, admin.update, admin.delete, admin.password.change, "
              "admin.password.reset, driver.status, driver.delete, passenger.status, passenger.delete, "
              "verification.approve, verification.reject, verification.revoke, broadcast.send, broadcast.cancel, "
              "announcement.create, announcement.update, announcement.delete, complaint.update, complaint.note, "
              "complaint.reply, settings.update."),
        examples=["Console · audit log", "Console · support is refused the audit log"]),

    req("User · File A Complaint", "POST", "/api/v1/user/complaint", "passenger_session",
        body={"category": "ride", "subject": "Driver was late", "message": "The driver arrived 40 minutes late."},
        tests=save("complaint_id", "r.data.id"),
        desc=("Any signed in driver or passenger. category is ride, payment, driver, passenger, safety, app or "
              "other; rideId (optional) says which ride. Five complaints may wait for an answer at a time."),
        examples=["Console · file a complaint", "Console · sixth open complaint refused"]),

    req("User · My Complaints", "GET", "/api/v1/user/complaints", "passenger_session",
        query=[q("page", "1")], examples=["Console · user lists own complaints"]),

    req("User · Complaint Thread", "GET", "/api/v1/user/complaint", "passenger_session",
        query=[q("complaint_id", "{{complaint_id}}")],
        desc="Only the user's own complaint. Their messages and the admins' replies; internal notes are never shown.",
        examples=["Console · user reads own complaint"]),

    req("User · Follow Up", "POST", "/api/v1/user/complaint/message", "passenger_session",
        query=[q("complaint_id", "{{complaint_id}}")], body={"body": "Still not fixed"},
        desc="Adds a message. A resolved complaint is reopened.",
        examples=["Console · user follows up"]),

    req("List Complaints", "GET", "/api/v1/admin/complaints", "admin_session",
        query=[q("page", "1"), q("status", "open"), q("category", "", True), q("assigned", "", True),
               q("search", "", True)],
        desc=("Needs complaints.view. status is open, in_progress, resolved or all; assigned is me, none or an "
              "admin id; search matches subject, message, name or mobile."),
        examples=["Console · list complaints"]),

    req("Complaint Detail", "GET", "/api/v1/admin/complaint", "admin_session",
        query=[q("complaint_id", "{{complaint_id}}")],
        desc="The complaint and its whole thread: user messages, replies and internal notes (kind note).",
        examples=["Console · complaint detail"]),

    req("Assign Or Change Status", "PATCH", "/api/v1/admin/complaint", "admin_session",
        query=[q("complaint_id", "{{complaint_id}}")], body={"assignedTo": "{{admin_id}}", "status": "in_progress"},
        desc=("Needs complaints.manage. Send assignedTo (an active admin's id, \"\" to unassign) and/or status. "
              "resolved stamps resolvedAt. admin_id is your own id from Who Am I."),
        examples=["Console · assign a complaint", "Console · resolve a complaint"]),

    req("Add An Internal Note", "POST", "/api/v1/admin/complaint/note", "admin_session",
        query=[q("complaint_id", "{{complaint_id}}")], body={"body": "Called the driver"},
        desc="Needs complaints.manage. Seen by admins only.", examples=["Console · internal note"]),

    req("Reply To The User", "POST", "/api/v1/admin/complaint/reply", "admin_session",
        query=[q("complaint_id", "{{complaint_id}}")], body={"body": "We have spoken to the driver"},
        desc=("Needs complaints.manage. The user sees it in their thread and is pushed complaint_reply with "
              "complaintId. A reply on an open complaint moves it to in_progress and assigns it to the replier."),
        examples=["Console · reply to the user"]),

    req("Get Settings", "GET", "/api/v1/admin/settings", "admin_session",
        desc=("Needs settings.view. settings holds every value (the default where none was set) and definitions "
              "says each key's kind and limits so a form can build itself: farePerKm, baseFare, commissionPercent, "
              "serviceAreas (list), otpExpirySeconds, otpMaxAttempts, minAppVersion, latestAppVersion, "
              "maintenanceMode, maintenanceMessage. Pricing and the OTP rules are stored here for the console "
              "and reports; the apps read only what Public App Config returns."),
        examples=["Console · settings"]),

    req("Save Settings", "PUT", "/api/v1/admin/settings", "admin_session",
        body={"settings": {"farePerKm": 42.5, "commissionPercent": 12, "serviceAreas": ["Lahore", "Islamabad"]}},
        desc=("Needs settings.manage. Send only the keys to change; every one is checked against its limits and "
              "the whole request is refused if any is wrong. The audit line keeps each old and new value. "
              "Answers with all settings."),
        examples=["Console · save settings", "Console · invalid setting refused"]),

    req("Public App Config", "GET", "/api/v1/app/config", "open_token",
        desc=("What the apps read on launch: maintenanceMode, maintenanceMessage, minAppVersion, latestAppVersion "
              "and serviceAreas. Pricing and commission are never sent."),
        examples=["Console · app config"]),

    req("Broadcast History", "GET", "/api/v1/admin/broadcasts", "admin_session",
        query=[q("page", "1"), q("kind", "", True)],
        tests=[
            "const r = pm.response.json();",
            "const a = (r.data.messages || []).find(m => m.kind === 'announcement' && !m.sent);",
            "const b = (r.data.messages || []).find(m => m.kind === 'notification' && !m.sent);",
            "if (a) { pm.environment.set('announcement_id', a.id); }",
            "if (b) { pm.environment.set('broadcast_id', b.id); }",
        ],
        desc=("Needs broadcast.view. Push broadcasts (kind notification) and announcements together, newest first, "
              "with who sent each and whether it has gone out (sent false while scheduled). kind filters. It saves "
              "the first unsent announcement and broadcast for the requests below."),
        examples=["Console · broadcast history"]),

    req("Edit An Announcement", "PATCH", "/api/v1/admin/announcement", "admin_session",
        query=[q("announcement_id", "{{announcement_id}}")], body={"title": "Eid holiday hours", "message": "Updated text"},
        desc="Needs broadcast.send. Any of title, message, link, type, scheduleAt; only what is sent changes.",
        examples=["Console · edit an announcement"]),

    req("Delete An Announcement", "DELETE", "/api/v1/admin/announcement", "admin_session",
        query=[q("announcement_id", "{{announcement_id}}")],
        desc="Needs broadcast.send. Gone from the public board at once.",
        examples=["Console · delete an announcement"]),

    req("Cancel A Broadcast", "DELETE", "/api/v1/admin/broadcast", "admin_session",
        query=[q("broadcast_id", "{{broadcast_id}}")],
        desc=("Needs broadcast.send. Only a push that has not gone out can be cancelled; one already sent is in "
              "people's notification lists and cannot be taken back."),
        examples=["Console · cancel a scheduled broadcast", "Console · a sent broadcast cannot be taken back"]),
]}

profile = {"name": "16 · Profile, Pictures, Ride Edits", "description": (
    "PICTURES. Stored on the server's media folder and served at /media/<kind>/<random name> with long caching; "
    "the API gives the full address (profilePicture, picture), use it as given. Uploads are multipart/form-data "
    "with the file in the field picture. JPEG, PNG or WebP only, at most 5 MB and 8000 pixels, judged by the "
    "file's content and not its name or declared type. Replacing a picture deletes the old file, and a refused "
    "upload leaves the current picture alone.\n\n"
    "BASIC INFO. PATCH /user/info changes the name and gender, only what is sent. The mobile number is not in "
    "it: it changes in two steps, POST /user/mobile with the password sends a code to the NEW number, and "
    "POST /otp/verify with operation UPDATE_MOBILE and that number confirms it. Nothing changes until then. "
    "The account, its roles, rides and session stay; bookings made earlier by the old number keep that number.\n\n"
    "RIDE EDITS are on Update Ride in folder 8."), "item": [
    req("Upload Or Replace Profile Picture", "POST", "/api/v1/user/picture", "passenger_session",
        form={"picture": None},
        desc=("Any signed in user. Choose a file for the picture field. Answers with profilePicture, the address. "
              "The same address is in profilePicture on GET /user/info."),
        examples=["Profile · upload a picture", "Profile · a non image is refused"]),

    req("My Profile (with picture)", "GET", "/api/v1/user/info", "passenger_session",
        desc="profilePicture is empty when there is none.", examples=["Profile · info carries the picture"]),

    req("Remove Profile Picture", "DELETE", "/api/v1/user/picture", "passenger_session",
        desc="Deletes the picture and its file.", examples=["Profile · remove the picture"]),

    req("Edit Basic Info", "PATCH", "/api/v1/user/info", "passenger_session",
        body={"name": "Ayesha Khan", "gender": "female"},
        desc=("name (2 to 50 characters, no < or >) and gender (male or female), either or both. Answers with the "
              "whole profile. Mobile and status cannot be sent here, they are ignored."),
        examples=["Profile · change name and gender", "Profile · refused, a bad gender"]),

    req("Change Mobile · Ask For A Code", "POST", "/api/v1/user/mobile", "passenger_session",
        body={"newMobileNumber": "+923400000099", "password": "Golang@12122"},
        tests=save("mobile_otp", "r.data.tempOTP"),
        desc=("Needs the account password. A Pakistani number nobody has an account on, not the current one. "
              "The code goes to the new number (tempOTP in the answer only where the server allows it); asking "
              "again sends a fresh one, within the usual otp limits. A sub account cannot change: it uses its "
              "parent's number."),
        examples=["Mobile · ask for the change", "Mobile · wrong password is refused", "Mobile · a taken number is refused"]),

    req("Change Mobile · Confirm", "POST", "/api/v1/otp/verify", "open_token",
        body={"mobile": "+923400000099", "otp": "{{mobile_otp}}", "operation": "UPDATE_MOBILE"},
        desc=("mobile is the NEW number. The number is checked again, so one registered since is refused. After "
              "this the user signs in with the new number; the current session stays valid."),
        examples=["Mobile · confirm with the code", "Mobile · a wrong code is refused"]),

    req("Register Vehicle With A Picture", "POST", "/api/v1/vehicle/register", "owner_session",
        form={"vehicleNumber": "PD-0009Z", "vehicleInfo": "White Corolla", "numberOfSeats": "4", "hasAC": "true",
              "hasHeating": "false", "pin": "121212", "picture": None},
        desc=("The car is photographed in the app and sent with its details in one request. A bad picture, a wrong "
              "pin or a taken plate refuses the whole registration and nothing is kept. picture in the answer is "
              "the address."),
        examples=["Vehicle · register with a picture"]),

    req("Vehicle List (with picture)", "GET", "/api/v1/vehicle/", "owner_session",
        desc="Each vehicle has picture, empty when it has none.", examples=["Vehicle · list carries the picture"]),

    req("Replace A Vehicle's Picture", "POST", "/api/v1/vehicle/picture", "owner_session",
        query=[q("vehicle_id", "{{vehicle_id}}")], form={"pin": "121212", "picture": None},
        desc=("The vehicle's own driver only, with their pin in the form like every vehicle change. Adds a picture "
              "to a car that has none, or replaces and deletes the old one."),
        examples=["Vehicle · replace the picture", "Vehicle · picture with a wrong pin is refused"]),
]}

verification = {"name": "13 · Verified Badge", "description": (
    "A driver asks to be verified, an admin answers, and the driver carries a badge while at least one approved "
    "request stands. Today an admin approves by hand; the request already has a kind (identity) and a documents "
    "list (empty), so checking documents later (kyc) adds a kind and fills the list without moving any endpoint.\n\n"
    "REQUEST STATUS. pending (waiting for an admin), approved, rejected (with the admin's reason), withdrawn "
    "(taken back by the driver before an answer), revoked (an approved badge taken away, with a reason).\n\n"
    "WHERE THE BADGE SHOWS. verified on GET /driver/info, GET /user/info (driver.verified) and the console's "
    "GET /admin/drivers, and driverVerified on every ride a rider reads (GET /ride, /ride/filtered, "
    "/driver/rides). driverVerified is left out of a ride when the driver is not verified.\n\n"
    "The driver is pushed verification_decision when an admin approves, rejects or revokes."), "item": [
    req("Driver · Verification Status", "GET", "/api/v1/driver/verification", "owner_session",
        desc=("Whether the driver is verified, when, whether they may apply now (canApply), and the latest request "
              "they made whatever became of it (request, absent if they never asked)."),
        examples=["Verification · status before applying", "Verification · status after a rejection",
                  "Verification · status once verified", "Verification · status after a revoke"]),

    req("Driver · Apply For Verification", "POST", "/api/v1/driver/verification", "owner_session",
        body={"message": "Please verify me"},
        tests=save("verification_request_id", "r.data.request.id"),
        desc=("Asks for the verified badge. The body is optional: kind defaults to identity and message is at most "
              "300 characters. Refused while a request waits, and for somebody already verified."),
        examples=["Verification · apply", "Verification · apply again while one waits (refused)",
                  "Verification · an unknown kind (refused)", "Verification · a passenger cannot ask (refused)",
                  "Verification · apply while verified (refused)"]),

    req("Driver · Withdraw Verification Request", "DELETE", "/api/v1/driver/verification", "owner_session",
        query=[q("request_id", "{{verification_request_id}}")],
        desc=("Takes back a request nobody has answered yet. Answers with where the driver stands now."),
        examples=["Verification · withdraw", "Verification · withdraw twice (refused)",
                  "Verification · withdraw somebody else's request (refused)"]),

    req("Admin · Verification Requests", "GET", "/api/v1/admin/verifications", "admin_session",
        query=[q("status", "pending"), q("kind", "identity", disabled=True), q("page", "1")],
        desc=("The requests of drivers, newest first. status is pending (the default), approved, rejected, "
              "withdrawn, revoked or all; kind is optional. Each row carries who is asking, their rating, whether "
              "they are verified now, and documents (empty until kyc)."),
        examples=["Verification · admin lists the waiting requests", "Verification · admin lists approved requests",
                  "Verification · list with an unknown status (refused)",
                  "Verification · a driver cannot reach the console list (refused)"]),

    req("Admin · Decide A Verification Request", "PATCH", "/api/v1/admin/verification", "admin_session",
        query=[q("request_id", "{{verification_request_id}}")],
        body={"action": "approve"},
        desc=("action is approve or reject on a waiting request, revoke on an approved one. Rejecting and revoking "
              "need a note (at most 300 characters) which the driver is shown. An answered request cannot be "
              "answered again. Approving and revoking switch the badge; the driver is pushed either way."),
        examples=["Verification · approve", "Verification · reject", "Verification · revoke",
                  "Verification · approve again", "Verification · reject without a reason (refused)",
                  "Verification · revoke without a reason (refused)", "Verification · an unknown action (refused)",
                  "Verification · answer a rejected request again (refused)",
                  "Verification · approve a withdrawn request (refused)", "Verification · revoke twice (refused)"]),

    req("Where The Badge Shows", "GET", "/api/v1/driver/info", "owner_session",
        desc="verified is true while the driver holds the badge. The same flag is on GET /user/info under driver.",
        examples=["Verification · the badge on the driver's info", "Verification · the badge on the account",
                  "Verification · the badge on the console's drivers"]),
]}

term_shifts = {"name": "17 · Term Shifts, Seat Requests & Browsing", "description": (
    "THE PASSENGER SEES THE SERVICE'S SHIFTS. GET /passenger/pickdrop/shifts lists every shift of the services the "
    "passenger belongs to, the ones they ride and the ones they do not. Each carries myStatus (on_shift, "
    "request_pending or empty) and canRequestSeat. The driver's mobile and the other riders are shown only to "
    "somebody riding. GET /passenger/shift/detail opens any shift of their service, not only their own.\n\n"
    "THE OWNER MAY CHANGE A SHIFT THAT HAS STARTED. Driver, vehicle, route, days and passengers can all be edited "
    "(folder 5) while the shift runs. Trips already started keep what they froze, trips still ahead follow the edit, "
    "and the driver, the riders and the owner of the vehicle are pushed what changed.\n\n"
    "TERM SHIFTS. A shift created with term: true is the long running kind, monthly or whatever the dates make it. "
    "It always has an end date (at most 366 days from today). Seven days before it ends the owner is pushed "
    "shift_ending, once per end date, and PATCH /shift/extend moves the end later, which tells everybody on it and "
    "arms the warning again for the new date. term=true or term=false narrows every shift list.\n\n"
    "SEAT REQUESTS. A member of the service asks for a seat on a term shift at one of its stops. The owner approves "
    "or rejects in bulk. An approval puts the passenger on the shift the way the owner's own add does, so clashes "
    "and the vehicle's seats still apply; one that cannot be given is skipped with the reason and the request keeps "
    "waiting. A passenger withdraws until it is decided. Requests are cancelled when the shift is deleted or ends, "
    "or the passenger leaves the service.\n\n"
    "Run it with owner_session, passenger_session (Ayesha) and passenger2_session (Bilal)."), "item": [
    req("Create A Term Shift", "POST", "/api/v1/shift", "owner_session",
        body={"driverId": "{{driver2_id}}", "vehicleId": "{{vehicle2_id}}", "daysOfWeek": [1, 2, 3, 4, 5, 6, 7],
              "startDate": "{{start_date}}", "endDate": "{{end_date}}", "term": True,
              "locations": [at(*G11, "21:00"), at(*BLUE, "21:45")], "passengers": []},
        tests=save("term_shift_id", "r.data.shiftId"),
        desc="Same body as Create Shift plus term: true, which requires endDate. Past a year, or without an end date, it is refused.",
        examples=["Create a term shift", "Term shift without an end date (refused)", "Term shift past a year (refused)"]),

    req("Create A Shift With Its Return Shift", "POST", "/api/v1/shift", "owner_session",
        body={"driverId": "{{driver2_id}}", "vehicleId": "{{vehicle2_id}}", "daysOfWeek": [1, 2, 3],
              "startDate": "{{start_date}}", "endDate": "",
              "locations": [at(*G11, "22:00"), at(*BLUE, "22:45")], "passengers": [],
              "returnShift": {"locations": [at(*BLUE, "23:00"), at(*G11, "23:45")]}},
        tests=save("return_shift", "r.data.returnShiftId"),
        desc=("Same body as Create Shift plus returnShift: {locations}. The way back is a linked shift of its own with the "
              "shift's driver, vehicle, days, dates and kind (term or not), only its route is yours; the response carries "
              "returnShiftId and returnOpenUrl. Everybody on the shift rides back at the stop mirroring theirs, so while "
              "the shift carries passengers the return route needs the same number of stops. The two are built in one "
              "transaction: a way back that clashes (even with the shift itself) refuses both. After that the return is "
              "edited, ended and deleted like any other shift (folder 5), and its detail shows returnOfShiftId. "
              "Deleting the outbound shift leaves the return standing."),
        examples=["Create a shift with its return shift", "Return shift that overlaps the shift (refused)"]),

    req("Open A Return Shift", "GET", "/api/v1/shift/detail", "owner_session",
        query=[q("shift_id", "{{return_shift}}")],
        desc="shift.returnOfShiftId names the shift this one is the way back for; it is empty on any other shift.",
        examples=["Open the return shift"]),

    req("Term Shifts Only", "GET", "/api/v1/shift", "owner_session",
        query=[q("term", "true"), q("page", "1")],
        desc="term=true keeps term shifts, term=false the others. Works on every shift list.",
        examples=["Term shifts only"]),

    req("Shifts Of My Services", "GET", "/api/v1/passenger/pickdrop/shifts", "passenger_session",
        query=[q("page", "1"), q("service_id", "{{service_id}}", True), q("term", "true", True), q("status", "", True),
               q("day_of_week", "", True), q("search", "", True), q("start_time", "", True), q("end_time", "", True)],
        desc=("Every shift of the services the passenger belongs to. service_id narrows to one (a service they are not in "
              "is refused). myStatus and canRequestSeat say where they stand."),
        examples=["Passenger lists the shifts of their services", "Passenger lists one service's term shifts",
                  "Outsider lists a service's shifts (refused)"]),

    req("Open A Shift Of My Service", "GET", "/api/v1/passenger/shift/detail", "passenger_session",
        query=[q("shift_id", "{{term_shift_id}}")],
        desc="A member may open a shift they are not on: route, seats and driver, not who rides it nor the riders' announcements.",
        examples=["Passenger opens a shift they are not on", "Outsider opens a service's shift (refused)"]),

    req("Ask For A Seat", "POST", "/api/v1/passenger/shift/join", "passenger_session",
        body={"shiftId": "{{term_shift_id}}", "locationSequence": 1, "note": "near the market"},
        tests=save("shift_join_id", "r.data.requestId"),
        desc=("Only on a term shift of a service the passenger belongs to, at one of its stops, while it has a free seat. "
              "One waiting request per shift. The owner is pushed shift_join_request."),
        examples=["Ask for a seat on a term shift", "Ask for a seat on a term shift (second passenger)",
                  "Ask for a seat on a shift that is not a term shift (refused)",
                  "Ask for a stop the route does not have (refused)", "Outsider asks for a seat (refused)",
                  "Ask twice (refused)"]),

    req("My Seat Requests", "GET", "/api/v1/passenger/shift/joins", "passenger_session",
        query=[q("page", "1"), q("status", "", True)],
        desc="status is pending, approved, rejected, withdrawn, cancelled or all (default).",
        examples=["My seat requests"]),

    req("Withdraw A Seat Request", "DELETE", "/api/v1/passenger/shift/join", "passenger2_session",
        query=[q("request_id", "{{shift_join_id}}")],
        desc="Until it is decided. After that it is refused.",
        examples=["Withdraw a seat request", "Withdraw it again (refused)"]),

    req("Seat Requests (Owner)", "GET", "/api/v1/shift/joins", "owner_session",
        query=[q("page", "1"), q("status", "", True), q("shift_id", "{{term_shift_id}}", True)],
        desc="The waiting ones by default, oldest first, with who asked, which stop and how many seats are left.",
        examples=["Owner lists the seat requests"]),

    req("Decide Seat Requests", "PATCH", "/api/v1/shift/joins", "owner_session",
        body={"decisions": [{"requestId": "{{shift_join_id}}", "approve": True},
                            {"requestId": "{{shift_join_id}}", "approve": False, "reason": "no room at that stop"}]},
        desc=("Up to 80 in one call, each in its own transaction. approve true puts the passenger on the shift and tells "
              "them and the driver; false pushes shift_join_decision with the reason. A request that cannot be decided "
              "(already decided, shift full, a clash) comes back in skipped with why."),
        examples=["Owner approves a seat request", "Owner rejects a seat request", "Term shift with its new rider"]),

    req("Extend A Term Shift", "PATCH", "/api/v1/shift/extend", "owner_session",
        body={"shiftId": "{{term_shift_id}}", "endDate": "{{end_date}}"},
        desc=("Only the owner, only a term shift that is still active, only to a later date than it has (at most 366 days "
              "from today). Runs the clash checks over the longer run. Everybody on the shift is pushed."),
        examples=["Extend a term shift", "Extend a shift that is not a term shift (refused)", "Extend to an earlier date (refused)"]),

    req("Hand Over A Trip Under Way", "PATCH", "/api/v1/shift", "owner_session",
        body={"shiftId": "{{shift_today_id}}", "driverId": "{{owner_id}}"},
        desc=("The car broke down, a replacement is sent, or the driver cannot go on: replace driverId and/or vehicleId "
              "while the trip is in_transit. The trip is handed over as it stands: the same route, the stops already "
              "reached, the same riders. From then on only the new driver can mark its stops. Pushes: the new driver "
              "'Take Over A Trip', the old driver that the trip is no longer theirs, each rider on the trip 'Your Trip "
              "Has A New Driver' with the driver and vehicle. A replacement who is on another trip under way "
              "(driver or vehicle) is refused. A trip that is due but not started goes to the replacement as well."),
        examples=["Hand a trip under way to another driver", "The old driver marks a stop of the handed over trip (refused)",
                  "Hand it back to the first driver"]),

    req("Change A Running Shift", "PATCH", "/api/v1/shift", "owner_session",
        body={"shiftId": "{{term_shift_id}}", "driverId": "{{owner_id}}"},
        desc="Driver, vehicle, route, days and passengers stay editable after a shift has started. Everybody involved is told.",
        examples=["Change a running shift's driver"]),
]}

# ------------------------------------------------------ 18 chat and polls ----
CHAT = "/api/v1/chat"
SOCKET_NOTE = (
    "Live delivery is a websocket at /ws/chat (wss://<host>/ws/chat in production; postman cannot hold it in a "
    "collection). Send {\"type\":\"auth\",\"token\":\"<sessionId>\"} within 10 seconds and wait for "
    "{\"type\":\"ready\"}. Events: chat.message.new, chat.message.deleted, chat.poll.updated (myOptionId is empty "
    "in it, keep your own), chat.group.updated. Send {\"type\":\"ping\"} to check it. Frame types beginning call. "
    "are reserved for calls. After reconnecting, catch up with Messages ?after=<last seq>.\n\n"
    "A parent acts as a sub account on any of these requests with the X-Sub-Account header.")


def chat_post(name, path, token, body, examples, desc, save_var=None, expr=None, method="POST"):
    return req(name, method, CHAT + path, token, body=body, desc=desc, examples=examples,
               tests=save(save_var, expr) if save_var else None)


def chat_get(name, path, token, query, examples, desc, method="GET"):
    return req(name, method, CHAT + path, token, query=query, desc=desc, examples=examples)


GROUP_Q = [q("group_id", "{{chat_group_id}}")]

chat = {"name": "18 · Chat Groups & Polls", "description": SOCKET_NOTE, "item": [
    chat_post("Create Group", "/group", "owner_session",
              {"name": "Morning Van", "description": "F-8 school run", "memberIds": []},
              ["chat group create", "chat group create by passenger refused", "chat group create outsider refused"],
              "Owner only. memberIds are approved drivers or passengers of the service.", "chat_group_id", "r.data.groupId"),
    chat_get("My Groups", "/groups", "passenger_session", None, ["chat groups passenger"],
             "Every group of every service you own, drive for or ride with. myStatus is owner, approved, pending or "
             "none; unreadCount and lastMessage only when you are in it."),
    chat_get("Group Detail", "/group", "passenger_session", GROUP_Q, ["chat group detail"],
             "Members (numbers for the owner only) and linked shifts."),
    chat_post("Rename Group", "/group", "owner_session", {"groupId": "{{chat_group_id}}", "name": "Morning Van F-8"},
              ["chat group rename"], "Owner only.", method="PATCH"),
    chat_post("Ask To Join", "/group/join", "passenger_session", {"groupId": "{{chat_group_id}}"},
              ["chat join request", "chat join request twice refused"], "A member of the service asks to be let in.",
              "chat_request_id", "r.data.requestId"),
    chat_get("Withdraw Join Request", "/group/join", "passenger_session", GROUP_Q, ["chat join withdraw"],
             "Any time before the owner answers.", method="DELETE"),
    chat_get("Join Requests", "/group/requests", "owner_session", GROUP_Q, ["chat join requests"], "Owner only."),
    chat_post("Decide Join Requests", "/group/requests", "owner_session",
              {"groupId": "{{chat_group_id}}", "decisions": [{"requestId": "{{chat_request_id}}", "approve": True}]},
              ["chat join decide"], "Owner only. Each request is applied on its own.", method="PATCH"),
    chat_get("People Who Can Be Added", "/group/candidates", "owner_session", GROUP_Q, ["chat candidates"], "Owner only."),
    chat_post("Add Members", "/group/members", "owner_session",
              {"groupId": "{{chat_group_id}}", "userIds": ["{{passenger2_id}}"]}, ["chat add members"], "Owner only."),
    chat_get("Remove Member", "/group/member", "owner_session", GROUP_Q + [q("user_id", "{{passenger2_id}}")],
             ["chat remove member"], "Owner only.", method="DELETE"),
    chat_get("Leave Group", "/group/leave", "passenger_session", GROUP_Q, ["chat leave group"],
             "Leaving the Pick & Drop service also ends access to its groups.", method="DELETE"),
    chat_post("Send Message", "/message", "owner_session",
              {"groupId": "{{chat_group_id}}", "text": "Who needs the van tomorrow?", "clientMessageId": "c-1"},
              ["chat send message"], "Up to 2000 characters. Send the same clientMessageId again after a lost reply "
              "and nothing is posted twice.", "chat_message_id", "r.data.id"),
    chat_get("Messages", "/messages", "passenger_session",
             GROUP_Q + [q("before", "", True), q("after", "", True), q("limit", "50", True)],
             ["chat messages", "chat messages with polls and trip", "chat messages not member refused"],
             "Oldest first, the newest page by default. before=<seq> scrolls back, after=<seq> catches up. polls holds "
             "the polls of the page. kind is text, poll or system. lastReadSeq and firstUnreadSeq are the caller's read "
             "position as it stood before this call (firstUnreadSeq 0 = nothing unread): draw an 'unread messages' line "
             "above the message with that seq. Opening reads nothing, Mark Read does."),
    chat_post("Mark Read", "/read", "passenger_session", {"groupId": "{{chat_group_id}}", "seq": 1},
              ["chat mark read"], "Send the seq of the newest message shown, once the person has seen the unread messages. "
              "It moves lastReadSeq and the line is gone the next time."),
    chat_get("Delete Message", "/message", "owner_session", [q("message_id", "{{chat_message_id}}")],
             ["chat delete message"], "Only its sender, the owner included.", method="DELETE"),
    chat_post("Create Poll", "/poll", "owner_session",
              {"groupId": "{{chat_group_id}}", "question": "Where will you board?", "vehicleId": "{{vehicle_id}}",
               "driverId": "", "closesAt": "", "saveAsTemplate": "Morning stops",
               "options": [{"text": "Bahria Phase 4", "time": "03:00", "lat": 33.51, "lng": 73.09},
                           {"text": "DHA Phase 2", "time": "03:20", "lat": 33.53, "lng": 73.13}]},
              ["chat poll create", "chat poll create by member refused", "chat poll one option refused"],
              "Owner only. 2 to 20 options, each with its own time. driverId and closesAt (YYYY-MM-DD HH:MM) are "
              "optional. Send templateId to fill in from a saved poll.", "chat_poll_id", "r.data.id"),
    chat_post("Create Poll From Template", "/poll", "owner_session",
              {"groupId": "{{chat_group_id}}", "templateId": "{{chat_template_id}}"}, ["chat poll from template"],
              "Anything sent here overrides the template."),
    req("Poll", "GET", CHAT + "/poll", "passenger_session", query=[q("poll_id", "{{chat_poll_id}}")],
        desc="Options with their voters. Save an option id for Vote.", examples=["chat poll"],
        tests=save("chat_option_id", "r.data.options[0].id")),
    chat_post("Vote", "/poll/vote", "passenger_session", {"pollId": "{{chat_poll_id}}", "optionId": "{{chat_option_id}}"},
              ["chat poll vote", "chat poll vote as sub account", "chat poll full refused"],
              "Passengers only, one stop each, changeable while the poll is open. Takes no more voters than the "
              "vehicle has seats.", method="PUT"),
    chat_get("Retract Vote", "/poll/vote", "passenger_session", [q("poll_id", "{{chat_poll_id}}")],
             ["chat poll retract vote"], "While the poll is open.", method="DELETE"),
    chat_post("Close Poll", "/poll/close", "owner_session", {"pollId": "{{chat_poll_id}}"}, ["chat poll close"],
              "Owner only.", method="PATCH"),
    req("Create Shift From Poll", "POST", "/api/v1/shift/from-poll", "owner_session",
        body={"pollId": "{{chat_poll_id}}", "driverId": "{{owner_id}}", "daysOfWeek": [1, 2, 3, 4, 5],
              "startDate": "{{start_date}}", "endDate": "", "term": False,
              "extraStops": [{"location": "Roots School F-8", "lat": 33.71, "lng": 73.04, "time": "03:50"}],
              "excludePassengerIds": []},
        desc=("Owner only. The stops are the poll's options plus extraStops, ordered by time; every voter rides from "
              "the stop they picked. driverId is needed when the poll has none. returnShift {locations} builds the way "
              "back and needs the same number of stops. All the usual seat and clash checks apply. The poll closes, "
              "and its group hears the shift's trips."),
        examples=["shift from poll", "shift from poll with return", "shift from poll no driver refused"],
        tests=save("chat_shift_id", "r.data.shiftId")),
    chat_post("Link Shift To Group", "/group/shift", "owner_session",
              {"groupId": "{{chat_group_id}}", "shiftId": "{{chat_shift_id}}"}, ["chat link shift"],
              "Owner only. For a shift that was not built from a poll: the group then hears its trips."),
    chat_get("Unlink Shift", "/group/shift", "owner_session", GROUP_Q + [q("shift_id", "{{chat_shift_id}}")],
             ["chat unlink shift"], "Owner only.", method="DELETE"),
    chat_post("Save Template", "/poll/template", "owner_session",
              {"groupId": "{{chat_group_id}}", "name": "Morning stops", "pollId": "{{chat_poll_id}}"},
              ["chat template save"], "Owner only. From a poll, or with question, vehicleId and options spelled out."),
    req("Templates", "GET", CHAT + "/poll/templates", "owner_session", query=GROUP_Q, desc="Owner only.",
        examples=["chat templates"], tests=save("chat_template_id", "r.data.templates[0].id")),
    chat_get("Delete Template", "/poll/template", "owner_session", [q("template_id", "{{chat_template_id}}")],
             ["chat template delete"], "Owner only.", method="DELETE"),
    chat_get("Delete Group", "/group", "owner_session", GROUP_Q, ["chat group delete"],
             "Owner only. Shifts built from its polls stay.", method="DELETE"),
]}

# the order the folder runs in from top to bottom: nothing is used before it exists,
# and everything that takes something away comes last
_chat = {item["name"]: item for item in chat["item"]}
chat["item"] = [_chat[name] if name in _chat else dict(_chat[name.replace(" Again", "")], name=name) for name in [
    "Create Group", "My Groups", "Ask To Join", "Withdraw Join Request", "Ask To Join Again", "Join Requests",
    "Decide Join Requests", "Group Detail", "Rename Group", "People Who Can Be Added", "Add Members",
    "Send Message", "Messages", "Mark Read", "Delete Message",
    "Create Poll", "Poll", "Vote", "Retract Vote", "Vote Again", "Save Template", "Templates",
    "Create Poll From Template", "Close Poll", "Create Shift From Poll", "Unlink Shift", "Link Shift To Group",
    "Delete Template", "Remove Member", "Leave Group", "Delete Group"]]

# ------------------------------------------------------ 19 ride chat ----
RIDE_GROUP_Q = [q("group_id", "{{ride_chat_group_id}}")]

ride_chat = {"name": "19 · Ride Chat (Carpool)", "description": (
    "The chat of one carpool ride: its driver and whoever holds a seat on it. It is made when the first seat is booked "
    "(so either side can write before the other has opened it), and it ends with the ride. Book a seat in the Passenger folder first, with the number of the signed in "
    "passenger.\n\n"
    "Reading, writing and marking read are the same calls as a group's (folder 18: Messages, Send Message, Mark Read, "
    "Delete Message), with the group id from here, and new messages arrive on the same /ws/chat socket as "
    "chat.message.new. What a ride chat does not have: polls, templates, joining, leaving, adding people, renaming. "
    "Everybody, the driver too, can only delete their own messages.\n\n"
    "Ending: when the ride's end time passes (the worker closes it) or the driver cancels it, the whole conversation "
    "moves to the del_chat_groups, del_chat_messages and del_chat_reads tables, nothing of it can be read through the "
    "api any more, and everybody who was in it is sent {\"type\":\"chat.group.ended\",\"data\":{\"groupId\":..,"
    "\"rideId\":..}} on the socket: drop it from the list. A rider who cancels their seat loses the chat at once. "
    "Shift chats are different, they are long term and are never archived."), "item": [
    req("Open Ride Chat", "GET", CHAT + "/ride", "owner_session", query=[q("ride_id", "{{ride_id}}")],
        desc=("Opens the chat of a ride, making it if this is the first time, for its driver or a rider holding a seat. "
              "kind is ride, name is the route, members lists the driver first, and numbers are shown to the driver "
              "only. Refused for anybody else, for a ride nobody has booked, and for a ride that is over. A signed in "
              "caller with no seat who is not the driver gets errorCode NOT_BOOKED: ask the driver with Ask The Driver "
              "Before Booking instead."),
        examples=["Open the chat of a ride (driver)", "Open the chat of a ride (rider)",
                  "Ride chat before any booking (refused)", "Open the chat of a ride (outsider, refused)",
                  "Open the ride chat without a seat (refused)"],
        tests=save("ride_chat_group_id", "r.data.group.id")),
    req("My Ride Chats", "GET", CHAT + "/rides", "passenger_session",
        desc=("Every open ride you drive or hold a seat on that somebody has booked, busiest first, each with "
              "unreadCount and lastMessage. A chat exists from the first booking, so a rider finds messages the driver "
              "wrote before they ever opened it, as unreadCount, lastReadSeq and firstUnreadSeq."),
        examples=["List ride chats"]),
    req("Open Ride Chat As Sub Account", "GET", CHAT + "/ride", "passenger_session", query=[q("ride_id", "{{ride_id}}")],
        headers={"X-Sub-Account": "{{zainab_id}}"},
        desc=("A parent acting as a child reads the chats of rides the parent's number booked under the child's name. "
              "Book the seat with the child's exact name; a child with no seat under its name is refused."),
        examples=["Open the chat of a ride (sub account)"]),
    chat_post("Send Message To Ride Chat", "/message", "passenger_session",
              {"groupId": "{{ride_chat_group_id}}", "text": "Good morning, where do we meet?", "clientMessageId": "ride-1"},
              ["Send a message to a ride chat"], "Same as Send Message in folder 18."),
    chat_get("Read Ride Chat", "/messages", "owner_session", RIDE_GROUP_Q, ["Read a ride chat"],
             "Same as Messages in folder 18. ?after=<last seq> catches up."),
    chat_get("Delete Own Message", "/message", "passenger_session", [q("message_id", "{{chat_message_id}}")],
             ["Rider deletes their own message", "Driver deletes a rider's message (refused)"],
             "Everybody, the driver too, can only delete their own messages in a ride chat.", method="DELETE"),
    chat_post("Ask The Driver Before Booking", "/ride/inquiry", "parent_session", {"rideId": "{{ride_id}}"},
              ["Ask the driver about a ride", "Ask the driver again (same chat)", "Ask about your own ride (refused)",
               "Ask about a ride that does not exist (refused)", "Ask the driver after booking a seat (refused)",
               "Ask about a ride that has started (refused)", "Ask again after being blocked (refused)"],
              ("A passenger who has NOT booked a seat opens a private chat with the ride's driver (kind ride_inquiry). Send it "
               "from a session that holds no seat on the ride. Asking again returns the same chat. The answer is the shape of "
               "Open Ride Chat: group (name is the other person's, plus passengerId, passengerName, driverName) and members. "
               "The two of them are the only members; text only, no polls, templates, joining, leaving or renaming. Read, write "
               "and mark read with the ordinary /chat/messages, /chat/message and /chat/read by groupId, and it is listed in "
               "My Ride Chats for both. It closes with the ride like a ride chat. Booking a seat keeps it and posts the system "
               "message \"Seat booked\"; the ride chat itself is separate and opens as before.\n\n"
               "Refusals are 400 with the usual message plus errorCode: RIDE_NOT_FOUND, RIDE_CLOSED (started, over or "
               "cancelled), OWN_RIDE, ALREADY_BOOKED (open the ride chat instead), BLOCKED (the driver blocked this passenger on "
               "this ride) and RATE_LIMITED (more than 10 new inquiry chats in 24 hours, archived ones count). Open Ride Chat "
               "answers NOT_BOOKED for a signed in caller with no seat who is not the driver. Push for a new message carries "
               "groupId, messageId, rideId, kind ride_inquiry and senderName; the socket event is chat.message.new."),
              save_var="ride_inquiry_group_id", expr="r.data.group.id"),
    chat_post("Block Passenger In Inquiry Chat", "/ride/inquiry/block", "owner_session",
              {"groupId": "{{ride_inquiry_group_id}}"},
              ["Block the passenger in an inquiry chat", "Send a message after being blocked (refused)"],
              ("Driver only. Stops any more messages in this one chat (sending is refused with errorCode BLOCKED, reading stays) "
               "and stops the passenger opening another inquiry for the same ride. It is for that ride only and does not "
               "touch booking. Asking twice is fine. Both people get chat.group.updated on the socket.")),
    chat_get("Inquiry Chats In The List", "/rides", "owner_session", [],
             ["List ride chats with an inquiry (driver)", "List ride chats with an inquiry (passenger)"],
             "My Ride Chats also returns the inquiry chats the caller belongs to, with kind ride_inquiry."),
]}


# ---------------------------------------------- 20 admin portal API ----
portal = {"name": "20 · Admin Portal API", "description": (
    "What the Flutter admin portal is built on: detail pages, actions, reports and finance, KYC documents.\n\n"
    "Every list takes page, limit (default 20, at most 100) and search, and answers its rows with totalPages, "
    "totalCount, page and limit. Keys are camelCase, times ISO-8601. Errors are {code, message, data: null} with a "
    "real status: 400 bad input, 401 invalid or expired session, 403 missing permission, 404 not found, "
    "409 conflict, 422 cannot be done in the current state. Every write is audited.\n\n"
    "NEW PERMISSIONS (each role keeps what it had): finance.view, reports.view, pickdrop.view, shifts.view, "
    "vehicles.view. super_admin has all; operations: reports, pickdrop, shifts, vehicles; support: pickdrop, "
    "shifts, vehicles; finance: finance, reports, pickdrop, shifts, vehicles. GET /admin/roles lists them.\n\n"
    "Run it with admin_session (the super admin)."), "item": [
    req("Logout", "POST", "/api/v1/admin/logout", "admin_session",
        desc="Ends this session. The same session answers 401 afterwards. Any admin.", examples=["Admin · logout"]),

    req("Roles And Permissions", "GET", "/api/v1/admin/roles", "admin_session",
        desc="The four fixed roles and the permissions each one grants. Any admin.", examples=["Admin · roles"]),

    req("Driver Detail", "GET", "/api/v1/admin/driver", "admin_session", query=[q("driver_id", "{{portal_driver_id}}")],
        desc=("Needs users.view. The driver, their vehicles, rating (average, votes, recent), verification status "
              "and activity counts. 404 for an unknown driver."),
        examples=["Admin · driver detail"]),

    req("Edit A Driver", "PATCH", "/api/v1/admin/driver", "admin_session", query=[q("driver_id", "{{portal_driver_id}}")],
        body={"driverName": "Ali Khan", "driverMobile": "+923001112233", "vehicleId": "{{portal_vehicle_id}}",
              "vehicleNumber": "LEA-1234", "vehicleInfo": "Corolla 2020"},
        desc=("Needs users.manage. Send only what changes. The vehicle fields change the vehicle named by vehicleId, or "
              "the driver's only vehicle when it is left out. A mobile or vehicle number that is taken is a 409; an "
              "empty body is a 400."),
        examples=["Admin · edit driver"]),

    req("Set Vehicle Status", "PATCH", "/api/v1/admin/vehicle/status", "admin_session", query=[q("vehicle_id", "{{portal_vehicle_id}}")],
        body={"status": "blocked", "note": "documents expired"},
        desc=("Needs users.manage. status is active, inactive, blocked or restricted. Anything but active keeps the "
              "vehicle off new rides and shifts, and the driver cannot switch it back on. Rides already offered are "
              "left alone; cancel them with Cancel A Ride."),
        examples=["Admin · vehicle status"]),

    req("Ride Detail", "GET", "/api/v1/admin/ride", "admin_session", query=[q("ride_id", "{{portal_ride_id}}")],
        desc="Needs rides.view. Active, completed and cancelled rides, with the bookings. 404 for an unknown ride.",
        examples=["Admin · ride detail"]),

    req("Cancel A Ride", "PATCH", "/api/v1/admin/ride/cancel", "admin_session", query=[q("ride_id", "{{portal_ride_id}}")],
        body={"reason": "driver unavailable"},
        desc=("Needs users.manage. reason is required. The ride is archived as cancelled, its bookings are removed, "
              "the booked riders and the driver get a ride_cancelled push and the ride chat is archived. Cancelling "
              "again is refused."),
        examples=["Admin · cancel ride"]),

    req("Ride Requests", "GET", "/api/v1/admin/ride/requests", "admin_session",
        query=[q("page", "1"), q("limit", "20", True), q("search", "", True)],
        desc="Needs rides.view. What passengers asked for that no driver has offered yet.", examples=["Admin · ride requests"]),

    req("Bookings", "GET", "/api/v1/admin/bookings", "admin_session",
        query=[q("ride_id", "{{portal_ride_id}}", True), q("page", "1"), q("limit", "20", True)],
        desc="Needs rides.view. Seat bookings, for one ride when ride_id is given.", examples=["Admin · bookings"]),

    req("Handle A Get-In-Touch Message", "PATCH", "/api/v1/admin/approach", "admin_session", query=[q("approch_id", "{{approch_id}}")],
        body={"handled": True, "note": "called back"},
        desc="Needs complaints.manage. handled true or false; the admin and time are recorded.",
        examples=["Admin · mark get-in-touch handled"]),

    req("Convert A Get-In-Touch Message To A Complaint", "POST", "/api/v1/admin/approach/convert", "admin_session",
        query=[q("approch_id", "{{approch_id}}")],
        desc=("Needs complaints.manage. Opens a complaint for the user whose mobile number matches the message; "
              "422 when nobody has that number. The complaint id is stored on the message."),
        examples=["Admin · convert get-in-touch to complaint"]),

    req("Reports", "GET", "/api/v1/admin/reports", "admin_session",
        query=[q("from", "", True), q("to", "", True), q("group_by", "day", True), q("format", "json", True)],
        desc=("Needs reports.view. Per day (or week or month with group_by) rides, trips, completed trips, signups by "
              "role, fees by status and driver payments, bucketed by the Pakistan business day. Default is the last 30 "
              "days, at most 366. format=csv answers a text/csv download instead."),
        examples=["Admin · reports"]),

    req("Fee Payments", "GET", "/api/v1/admin/fees", "admin_session",
        query=[q("page", "1"), q("limit", "20", True), q("status", "", True), q("search", "", True)],
        desc="Needs finance.view. Passenger monthly fees across every service.", examples=["Admin · fees"]),

    req("Driver Payments", "GET", "/api/v1/admin/driver/payments", "admin_session",
        query=[q("page", "1"), q("limit", "20", True), q("status", "", True), q("search", "", True)],
        desc="Needs finance.view. Owner to driver payments across every service.", examples=["Admin · driver payments"]),

    req("Passenger Detail", "GET", "/api/v1/admin/passenger", "admin_session", query=[q("passenger_id", "{{passenger1_id}}")],
        desc="Needs users.view. The profile plus rides, bookings, memberships and complaints counts.",
        examples=["Admin · passenger detail"]),

    req("Reviews", "GET", "/api/v1/admin/reviews", "admin_session",
        query=[q("driver_id", "", True), q("hidden", "", True), q("page", "1"), q("limit", "20", True)],
        tests=save("review_id", "r.data.reviews[0].id"),
        desc="Needs users.view. Passenger ratings of drivers.", examples=["Admin · reviews"]),

    req("Hide Or Show A Review", "PATCH", "/api/v1/admin/review", "admin_session", query=[q("review_id", "{{review_id}}")],
        body={"hidden": True},
        desc=("Needs users.manage. A hidden review leaves the driver's public review list but still counts in "
              "their average."),
        examples=["Admin · hide review"]),

    req("User View", "GET", "/api/v1/admin/user", "admin_session", query=[q("user_id", "{{portal_driver_id}}")],
        desc="Needs users.view. One account with every role it holds, whichever role it signed up as.",
        examples=["Admin · combined user view"]),

    req("Verification Document Link", "GET", "/api/v1/admin/verification/document", "admin_session",
        query=[q("id", "{{document_id}}")],
        desc=("Needs verifications.manage. Answers a signed url valid for five minutes. Documents are private: never "
              "under /media, never in a list, only through this link."),
        examples=["Admin · verification document link"]),

    req("Open A Document Link", "GET", "/api/v1/document", "open_token",
        query=[q("doc", "{{document_id}}"), q("exp", ""), q("sig", "")],
        desc="Public, protected by the signature. Use the url from the call above as it is. A wrong or old signature is refused.",
        examples=[]),

    req("Upload A Verification Document", "POST", "/api/v1/driver/verification/document", "owner_session",
        query=[q("request_id", "{{verification_request_id}}")], form={"label": "CNIC front", "document": None},
        desc=("The driver attaches an identity document to their open verification request: multipart with document "
              "(JPEG, PNG or WebP, at most 5 MB) and label. At most 5 per request. The console sees "
              "documents: [{id, label, uploadedAt}] on the request."),
        examples=["Driver · upload verification document"]),

    req("Verification Requests With Documents", "GET", "/api/v1/admin/verifications", "admin_session",
        query=[q("status", "pending", True), q("page", "1")],
        tests=save("document_id", "r.data.verifications[0].documents[0].id"),
        desc="Needs verifications.manage. Each request lists its documents.", examples=["Admin · verifications with documents"]),

    req("Broadcast To Everyone, A Service Or Chosen Users", "POST", "/api/v1/admin/broadcast", "admin_session",
        body={"userType": "all", "title": "Hello", "message": "Portal test", "notificationType": "information"},
        desc=("Needs broadcast.send. userType is driver, passenger, all, or service:<serviceId> (the service's "
              "members); or leave it out and send userIds: [..] for chosen accounts. An unknown service is a 404."),
        examples=["Admin · broadcast to all", "Admin · broadcast to users"]),
]}


# ------------------------------------------------------ 21 agents ----
AG = "/api/v1/admin/agent"
agents = {"name": "21 · Agents", "description": (
    "Agents bring drivers and passengers to the platform and are paid for it.\n\n"
    "ACCOUNTS. An admin makes the account (POST /admin/agent, multipart, with both sides of the ID card), nobody can "
    "register as an agent. Each agent gets a code (AG + 8 letters and digits, never their id) and a link "
    "https://sathsawari.com/a/<code>, which opens the web page with ?page=signup&referral=<code>. The agent then "
    "signs in with the ordinary POST /user/login (send role: agent to narrow the token) and uses the /agent routes. "
    "A number that already has an account gets the agent role added to it and keeps its own password.\n\n"
    "REFERRALS. Sign up sends referralCode in the body of POST /user/register/<role> (the sign up screen can check it "
    "with GET /referral?code=). An unknown code refuses the registration. A person keeps the first agent they were "
    "given, and only a NEW account can be referred. The referral is pending until the number is proved with the otp, "
    "and only then counts, pays the registration bonus and sends the agent a push (agent_referral) and a stored notification.\n\n"
    "BONUSES. Rates are per role (driver, passenger): registrationBonus once when the number is proved, activityBonus each "
    "time the person posts a ride (driver) or books a seat (passenger), for periodDays after they registered and at most "
    "activityCap times (0 is no cap). PUT /admin/agent/rates with no agentId sets what everybody gets, with agentId it gives "
    "that agent a rate of their own for that role; DELETE returns them to the default. The amount in force when something "
    "happens is what is written, changing a rate never rewrites earnings. A blocked agent earns nothing, though people "
    "who sign up through their code are still recorded as theirs. POST /admin/agent/bonus adds a one off bonus.\n\n"
    "MONEY. Whole rupees. due = earned - paid. POST /admin/agent/payment marks money as paid, never more than is due "
    "(409). A payment made by mistake is voided, never edited. The agent reads their own totals on /agent/me and "
    "/agent/payments.\n\n"
    "BLOCKING. PATCH /admin/agent/status {status: inactive} switches the agent role off: every /agent route and login "
    "is refused at once and their session ends.\n\n"
    "SUPPORT. One conversation per agent. The admin inbox has read and unread, GET thread marks the agent's messages read "
    "(peek=true does not), and PATCH read can mark one unread again.\n\n"
    "ID CARD. Private files, only ever opened with a 5 minute signed link. /user/id-card is open to any signed in account "
    "but only says available: true for the roles in constants.IDCard_Roles, agents for now.\n\n"
    "Run it with admin_session, then the agent's own session (agent_session)."), "item": [
    req("Create Agent", "POST", AG, "admin_session",
        form={"name": "Agent Alpha", "mobile": "+923700000001", "address": "House 4, Street 9, Lahore", "gender": "", "password": "", "idFront": None, "idBack": None},
        tests=save("agent_id", "r.data.id") + save("agent_code", "r.data.code") + save("agent_password", "r.data.temporaryPassword"),
        desc=("Needs agents.manage. name, mobile (Pakistani), address, and the files idFront and idBack are required; gender "
              "and password are optional, a password is generated and returned once as temporaryPassword when it is left out."),
        examples=["Admin · create agent (password generated)", "Admin · create agent (own password)"]),
    req("Agent · Login", "POST", "/api/v1/user/login", "open_token",
        body={"deviceId": "agent-phone", "mobile": "+923700000001", "password": "{{agent_password}}", "role": "agent", "fcm": "<device fcm token>"},
        tests=save("agent_session", "r.data.sessionId"), desc="The ordinary login. Send fcm so referral pushes arrive.", examples=[]),
    req("Agents", "GET", "/api/v1/admin/agents", "admin_session", query=[q("search", "", True), q("status", "", True), q("page", "1"), q("limit", "20", True)],
        desc="Needs agents.view. Each row carries referred, registered, earned, paid, due and unreadSupport.", examples=["Admin · agents"]),
    req("Agent Detail", "GET", AG, "admin_session", query=[q("agent_id", "{{agent_id}}")],
        desc="Needs agents.view. Adds drivers and passengers brought, hasIdCard and the effective rates.", examples=["Admin · one agent"]),
    req("Edit Agent", "PATCH", AG, "admin_session", query=[q("agent_id", "{{agent_id}}")], body={"name": "Agent Alpha Two", "address": "New address 77"},
        desc="Needs agents.manage. name and/or address.", examples=["Admin · edit an agent"]),
    req("Block Or Restore Agent", "PATCH", AG + "/status", "admin_session", query=[q("agent_id", "{{agent_id}}")], body={"status": "inactive"},
        desc="Needs agents.manage. inactive blocks, active restores. A blocked agent is refused on every route and their session ends.",
        examples=["Admin · block an agent", "Admin · unblock an agent", "Agent · a blocked agent is refused"]),
    req("Open An ID Card Side", "GET", AG + "/id-card", "admin_session", query=[q("agent_id", "{{agent_id}}"), q("side", "front")],
        desc="Needs agents.manage. Answers with a signed url that opens for five minutes. Audited.", examples=["Admin · open an ID card side"]),
    req("Replace ID Card Sides", "PUT", AG + "/id-card", "admin_session", query=[q("agent_id", "{{agent_id}}")], form={"idFront": None, "idBack": None},
        desc="Needs agents.manage. Either or both sides.", examples=["Admin · replace one side of an ID card"]),
    req("Rates", "GET", AG + "/rates", "admin_session", query=[q("agent_id", "{{agent_id}}", True)],
        desc="Needs agents.view. For each role: default, custom (null unless this agent has one) and effective.",
        examples=["Admin · rates"]),
    req("Set Rate", "PUT", AG + "/rates", "admin_session",
        body={"role": "driver", "registrationBonus": 100, "activityBonus": 20, "periodDays": 30, "activityCap": 2},
        desc=("Needs agents.pay. Leave agentId out for the rate everybody gets, add it for one agent's own. An activity "
              "bonus needs a period of at least one day. Amounts are whole rupees."),
        examples=["Admin · set the rates everybody gets", "Admin · give one agent a rate of their own"]),
    req("Remove An Agent's Own Rate", "DELETE", AG + "/rates", "admin_session", query=[q("agent_id", "{{agent_id}}"), q("role", "driver")],
        desc="Needs agents.pay. The agent gets the default again. 404 when they had none.", examples=["Admin · remove an agent's own rate"]),
    req("Referrals", "GET", AG + "/referrals", "admin_session",
        query=[q("agent_id", "", True), q("role", "", True), q("status", "", True), q("search", "", True), q("page", "1")],
        desc="Needs agents.view. Who each agent brought, with the person's name and number and the agent's code.",
        examples=["Admin · every referral", "Admin · one agent's drivers"]),
    req("Which Agent Brought Somebody", "GET", "/api/v1/admin/user", "admin_session", query=[q("user_id", "{{agent_id}}")],
        desc="The same call as the user view; referredBy appears when an agent brought the person.", examples=["Admin · one person, with the agent who brought them"]),
    req("Earnings", "GET", AG + "/earnings", "admin_session", query=[q("agent_id", "{{agent_id}}"), q("kind", "", True), q("page", "1")],
        desc="Needs agents.view. With the agent's earned, paid and due.", examples=[]),
    req("Grant A Bonus", "POST", AG + "/bonus", "admin_session", body={"agentId": "{{agent_id}}", "amount": 500, "note": "festival bonus"},
        desc="Needs agents.pay. A one off amount added to what the agent is owed. A note is required. The agent is pushed.", examples=["Admin · grant a bonus to one agent"]),
    req("Payments", "GET", AG + "/payments", "admin_session", query=[q("agent_id", "{{agent_id}}"), q("page", "1")],
        desc="Needs agents.view. Voided payments are listed with status voided and count for nothing.", examples=["Admin · an agent's payments"]),
    req("Record A Payment", "POST", AG + "/payment", "admin_session", body={"agentId": "{{agent_id}}", "amount": 100, "note": "first instalment", "paidOn": "2026-12-01"},
        tests=save("agent_payment_id", "r.data.paymentId"),
        desc="Needs agents.pay. More than is due is a 409. paidOn is optional, today by default. The agent is pushed.",
        examples=["Admin · record a payment to an agent", "Admin · paying more than is due is refused"]),
    req("Void A Payment", "DELETE", AG + "/payment", "admin_session", query=[q("payment_id", "{{agent_payment_id}}")],
        desc="Needs agents.pay. Cancels a payment recorded by mistake, what is due goes back up. Twice is a 409.", examples=["Admin · void a payment"]),
    req("Support Inbox", "GET", AG + "/support", "admin_session", query=[q("status", "unread", True), q("search", "", True), q("page", "1")],
        desc="Needs agents.support. Conversations with unread first, and unreadTotal for a badge.", examples=["Admin · support inbox"]),
    req("Open A Conversation", "GET", AG + "/support/thread", "admin_session", query=[q("agent_id", "{{agent_id}}"), q("peek", "false", True), q("page", "1")],
        desc="Needs agents.support. Marks the agent's messages read unless peek=true. Each page is oldest first, page 1 is the newest.", examples=["Admin · open a conversation"]),
    req("Reply To An Agent", "POST", AG + "/support/reply", "admin_session", body={"agentId": "{{agent_id}}", "message": "Next Friday."},
        desc="Needs agents.support. Also marks what the agent wrote read. The agent is pushed.", examples=["Admin · reply to an agent"]),
    req("Mark Conversation Read Or Unread", "PATCH", AG + "/support/read", "admin_session", body={"agentId": "{{agent_id}}", "read": False},
        desc="Needs agents.support. read: false marks the agent's newest message unread so it is found again.", examples=["Admin · mark a conversation unread"]),
    req("Check A Referral Code", "GET", "/api/v1/referral", "open_token", query=[q("code", "{{agent_code}}")],
        desc="Open. For the sign up screen: valid and the agent's name. Not case sensitive. 404 for a code nobody has.",
        examples=["Referral · check a code", "Referral · an unknown code is refused"]),
    req("Register With A Referral Code", "POST", "/api/v1/user/register/passenger", "open_token",
        body={"deviceId": "d1", "mobile": "+923700000011", "name": "Pat Passenger", "gender": "male", "password": "Golang@12122", "referralCode": "{{agent_code}}"},
        desc="Same as every registration with referralCode added. Only a new account is referred; an unknown code is a 400 and nothing is created.",
        examples=["User · register with a referral code", "User · register with a code nobody has"]),
    req("Agent · Me", "GET", "/api/v1/agent/me", "agent_session",
        desc="The agent's home: code, referralLink, counts (referred, registered, pending, drivers, passengers), earned, paid, due, their effective rates and unreadSupport.",
        examples=["Agent · me"]),
    req("Agent · People I Brought", "GET", "/api/v1/agent/referrals", "agent_session", query=[q("role", "", True), q("status", "", True), q("page", "1"), q("limit", "20", True)],
        desc="Name, a masked number, role, status (pending until the otp), what was earned from them.", examples=["Agent · the people I brought"]),
    req("Agent · Earnings", "GET", "/api/v1/agent/earnings", "agent_session", query=[q("kind", "", True), q("page", "1")],
        desc="Entry by entry: registration, activity or manual.", examples=["Agent · earnings", "Agent · earnings of one kind"]),
    req("Agent · Payments And What Is Due", "GET", "/api/v1/agent/payments", "agent_session", query=[q("page", "1")],
        desc="paid, due and the payments, a voided one carries status voided.", examples=["Agent · my payments and what is due"]),
    req("Agent · Support Conversation", "GET", "/api/v1/agent/support", "agent_session", query=[q("page", "1")],
        desc="Opening it marks support's replies read. read on the agent's own messages says support opened them.", examples=["Agent · the conversation"]),
    req("Agent · Write To Support", "POST", "/api/v1/agent/support", "agent_session", body={"message": "When is my next payment?"},
        desc="At most 1000 characters, 30 an hour.", examples=["Agent · write to support", "Agent · markup in a message is refused"]),
    req("ID Card Status", "GET", "/api/v1/user/id-card", "agent_session",
        desc="available is false for roles that may not keep one yet; hasCard says whether one is on record. The pictures are never sent.",
        examples=["User · id card status"]),
    req("Replace My ID Card Sides", "POST", "/api/v1/user/id-card", "agent_session", form={"front": None, "back": None},
        desc="Either or both sides. The first card needs both. 403 for a role that may not keep one.",
        examples=["User · agent replaces a side of their ID card", "User · ID cards are not open to this account"]),
]}

website = {"name": "22 · Website", "item": [
    req("Available Rides Feed", "GET", "/available-rides", "open_token", query=[q("page", "1")],
        desc="Behind the website's Available Rides page. Public, no token needed. Gives no booking code, phone number or account id."),
    req("Services Feed", "GET", "/available-services", "open_token", query=[q("page", "1")],
        desc="Behind the website's Find a Service page: the public advertisements. No token needed."),
    req("Shared Ride", "GET", "/shared-ride", "open_token", query=[q("key", "{{ride_id}}")],
        desc="One ride opened from a shared link, by ride id or the last part of its openUrl. No token needed. 404 when there is no such ride."),
    req("Contact Us", "POST", "/contact-message", "open_token",
        body={"name": "Ali Khan", "email": "ali@example.com", "number": "03001234567", "message": "I would like to know more."},
        desc="The website's contact form. No token needed. Answers {\"sent\": true}, saved as a contact approach. One message an hour from an address and from a number, then 429."),
]}

collection = {
    "info": {
        "_postman_id": "b7c41f02-5e6a-4d38-9c11-3a7f0e2b4d91",
        "name": "SathSawari API",
        "description": (
            "Pick & Drop services, their recurring shifts, and the ride share rules they share, in the order "
            "you would actually exercise them.\n\n"
            "Pick & Drop and shifts are two different things: a driver enables a Pick & Drop service and "
            "becomes its only owner, and the owner builds shifts, the recurring trips of that service.\n\n"
            "SETUP\n"
            "1. Use the same environment as your existing Rideshare collection, it needs base-url and open_token.\n"
            "2. Run the folders top to bottom. Ids are captured into environment variables by test scripts.\n"
            "3. OTPs come back as tempOTP only when the server is not on production AND auth.returnOtpInResponse is true in its configuration, so verification chains too. In production the code is sent by SMS alone and tempOTP is empty. Asking for a code more than auth.otp.maxSendsPerWindow times, guessing it wrong auth.otp.maxVerifyAttempts times, or failing login auth.login.maxFailedAttempts times answers 429.\n"
            "4. The dates come from the collection variables start_date, end_date and ride_date, change them "
            "if they have passed. Dates are YYYY-MM-DD, times HH:MM, days of week 1 (Monday) to 7 (Sunday), "
            "all in Pakistan time.\n"
            "5. Trips are tracked on a shift that runs today: Create Today's Shift sets one up a few minutes ahead, "
            "then Start Trip and Mark Stop Reached in the driver folder drive it.\n"
            "6. Fees and driver payments set this_month, next_month and an_hour_ago in their first request.\n\n"
            "TOKENS USED\n"
            "  open_token          public endpoints\n"
            "  admin_session       admin console\n"
            "  owner_session       the driver who owns the Pick & Drop service\n"
            "  driver2_session     a driver who joins the service\n"
            "  driver3_session     a driver who joins with vehicles only\n"
            "  passenger_session   Ayesha, a passenger\n"
            "  passenger2_session  Bilal, a passenger\n"
            "  passenger3_session  Sana, a passenger who is turned away\n"
            "  parent_session      Pari, a passenger with the parent account type and her sub accounts\n\n"
            "Every request carries the real responses recorded by tools/flow_test.py, the success and every "
            "refusal that proves one of its rules. Requests whose description starts MEANT TO FAIL are there "
            "to show a rule refusing."
        ),
        "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
    },
    "item": [admin, accounts, owner, member, passenger, shifts_owner, shifts_driver, shifts_passenger, rideshare,
             lifecycle, sub_accounts, fees, dashboards, verification, sharing, console, profile, term_shifts, chat, ride_chat, portal, agents, website],
    "variable": [
        {"key": "base-url", "value": "http://localhost:8080", "type": "string"},
        {"key": "start_date", "value": START_DATE, "type": "string"},
        {"key": "end_date", "value": END_DATE, "type": "string"},
        {"key": "ride_date", "value": RIDE_DATE, "type": "string"},
        {"key": "trip_date", "value": (PKT_TODAY - timedelta(days=1)).isoformat(), "type": "string"},
        {"key": "today", "value": PKT_TODAY.isoformat(), "type": "string"},
        {"key": "this_month", "value": PKT_TODAY.strftime("%Y-%m"), "type": "string"},
    ],
}

out = os.path.join(ROOT, "SathSawari-ShiftManagement.postman_collection.json")
with open(out, "w") as f:
    json.dump(collection, f, indent=2)

n = sum(len(folder["item"]) for folder in collection["item"])
print(f"wrote {out}")
print(f"folders: {len(collection['item'])}, requests: {n}")
