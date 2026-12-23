#!/usr/bin/env python3
"""End to end tests for the agent system: accounts an admin makes, referral codes and
links, registration and activity bonuses, per agent rates, blocking, payments and what
is due, support messages, and the ID card. Run it against a scratch server.

Needs OPEN_TOKEN_FILE, QA_DB (the scratch database, read with psql), PRIVATE_DIR (the
server's private folder, to prove files are written and removed) and a super admin
(SATH_ADMIN_USER / SATH_ADMIN_PASSWORD). Every call is recorded to AGENT_RECORD for
the Postman examples.
"""
import json
import os
import struct
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request
import uuid
import zlib
from datetime import datetime, timedelta, timezone

BASE = os.environ.get("SATH_BASE", "http://localhost:5000")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
DB = os.environ.get("QA_DB", "rideshare")
PRIVATE_DIR = os.environ.get("PRIVATE_DIR", "")
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", str(int(time.time()) % 100000)).zfill(5)
PKT = timezone(timedelta(hours=5))
RECORD_PATH = os.environ.get("AGENT_RECORD", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".sath", "agent_responses.json"))

PASS, FAIL, RECORDED = [], [], []


def check(name, ok, detail=""):
    (PASS if ok else FAIL).append(name)
    print(("  ok   " if ok else "  FAIL ") + name + (("  — " + str(detail)[:400]) if not ok else ""))


def d(resp, *keys):
    cur = resp.get("data")
    for k in keys:
        if not isinstance(cur, dict):
            return None
        cur = cur.get(k)
    return cur


def scrub(body):
    if isinstance(body, dict):
        return {k: ("<secret>" if ("assword" in k or k == "pin") else scrub(v)) for k, v in body.items()}
    return body


def _send(method, path, token, data, content_type, raw=False):
    req = urllib.request.Request(API + path if path.startswith("/") else path, data=data, method=method)
    if token:
        req.add_header("Authorization", "Bearer " + token)
    if content_type:
        req.add_header("Content-Type", content_type)
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            payload, status, headers = r.read(), r.status, dict(r.headers)
    except urllib.error.HTTPError as e:
        payload, status, headers = e.read(), e.code, dict(e.headers)
    if raw:
        return status, payload, headers
    try:
        return status, json.loads(payload or b"{}")
    except Exception:
        return status, {"raw": payload.decode(errors="replace")}


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def location(url):
    """Where a link sends the browser, without following it."""
    try:
        urllib.request.build_opener(_NoRedirect).open(url, timeout=20)
        return 200, ""
    except urllib.error.HTTPError as e:
        return e.code, e.headers.get("Location", "")


def local(url):
    """A signed link names the public host, the same path on the scratch server."""
    return BASE + url[url.index("/api/v1/"):]


def record(label, method, path, request, status, response):
    if label:
        RECORDED.append({"label": label, "method": method, "path": "/api/v1" + path, "headers": {},
                         "request": request, "status": status, "response": response})


def call(method, path, token, body=None, label=None):
    data = json.dumps(body).encode() if body is not None else None
    status, resp = _send(method, path, token, data, "application/json" if data else None)
    record(label, method, path, scrub(body), status, resp)
    return status, resp


def multipart(method, path, token, fields, files, label=None):
    boundary = uuid.uuid4().hex
    parts = []
    for k, v in fields.items():
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode())
    for k, (name, content) in files.items():
        parts.append((f'--{boundary}\r\nContent-Disposition: form-data; name="{k}"; filename="{name}"\r\n'
                      f'Content-Type: application/octet-stream\r\n\r\n').encode() + content + b"\r\n")
    parts.append(f"--{boundary}--\r\n".encode())
    status, resp = _send(method, path, token, b"".join(parts), f"multipart/form-data; boundary={boundary}")
    record(label, method, path, scrub(dict(fields, **{k: f"<{n}>" for k, (n, _) in files.items()})), status, resp)
    return status, resp


def sql(q):
    out = subprocess.run(["psql", "-h", "localhost", "-U", "postgres", "-d", DB, "-tAc", q],
                         capture_output=True, text=True, env={**os.environ, "PGPASSWORD": "postgres"})
    return "ERR:" + out.stderr.strip() if out.returncode != 0 else out.stdout.strip()


def png(color=(200, 30, 30), size=4):
    raw = b"".join(b"\x00" + bytes(color) * size for _ in range(size))

    def chunk(kind, content):
        body = kind + content
        return struct.pack(">I", len(content)) + body + struct.pack(">I", zlib.crc32(body) & 0xFFFFFFFF)

    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))


def M(n):
    return f"+9237{SUF}{n:04d}"


def stamp(minutes):
    return (datetime.now(PKT) + timedelta(minutes=minutes)).strftime("%Y-%m-%d %H:%M:%S")


def register(mobile, role, name, code=None):
    body = {"deviceId": "qa", "mobile": mobile, "name": name, "gender": "male", "password": PW}
    if code is not None:
        body["referralCode"] = code
    return call("POST", f"/user/register/{role}", OPEN_TOKEN, body, label=None)


def verify(mobile, role, otp):
    return call("POST", "/otp/verify", OPEN_TOKEN, {"mobile": mobile, "otp": otp, "operation": "ACTIVATE_ROLE_" + role.upper()})


def login(mobile, password=PW, role=None):
    body = {"deviceId": "qa", "mobile": mobile, "password": password, "fcm": "fcm-" + mobile}
    if role:
        body["role"] = role
    st, r = call("POST", "/user/login", OPEN_TOKEN, body)
    return d(r, "sessionId"), d(r, "user", "id"), st


def onboard(mobile, role, name, code=None):
    st, r = register(mobile, role, name, code)
    verify(mobile, role, d(r, "tempOTP"))
    token, uid, _ = login(mobile)
    return token, uid


def file_count(folder):
    path = os.path.join(PRIVATE_DIR, folder)
    return len(os.listdir(path)) if PRIVATE_DIR and os.path.isdir(path) else 0


def main():
    # several checks count everything the agent tables hold, so each run starts from
    # empty ones. That is only ever done to a scratch database.
    if DB in ("rideshare", "rideshare_prod"):
        sys.exit("refusing to clear the agent tables of " + DB)
    sql("TRUNCATE agent_referrals, agent_earnings, agent_payments, agent_bonus_rates, agent_support_messages, agent_profiles, user_id_cards")
    sql("DELETE FROM user_roles WHERE role = 'agent'")
    sql("DELETE FROM user_fcms WHERE user_id NOT IN (SELECT user_id FROM user_roles)")
    sql("DELETE FROM users WHERE id NOT IN (SELECT user_id FROM user_roles)")

    print("== 1 · admin, and what each console role may do")
    st, r = call("POST", "/admin/login", OPEN_TOKEN, {"username": os.environ.get("SATH_ADMIN_USER", "sathsawariTesting"),
                                                       "password": os.environ.get("SATH_ADMIN_PASSWORD", "Sathsawari@admin.2026_")}, label="Admin · login (open token)")
    ADMIN = d(r, "sessionId")
    check("admin signs in", st == 200 and ADMIN, r)
    roles = {}
    for n, role in enumerate(("support", "finance", "operations"), 1):
        st, r = call("POST", "/admin/admin", ADMIN, {"username": f"ag_{role}_{SUF}", "name": f"Ag {role}", "password": "Adm1n@Pass#2026", "role": role})
        st, r = call("POST", "/admin/login", OPEN_TOKEN, {"username": f"ag_{role}_{SUF}", "password": "Adm1n@Pass#2026"})
        roles[role] = d(r, "sessionId")
    check("support, finance and operations admins exist", all(roles.values()), roles)

    print("== 2 · making agents")
    front, back = png((10, 20, 30)), png((30, 20, 10))
    base_files = {"idFront": ("front.png", front), "idBack": ("back.png", back)}
    before_cards = file_count("idcards")
    st, r = multipart("POST", "/admin/agent", ADMIN, {"name": "Agent Alpha", "mobile": M(1), "address": "House 4, Street 9, Lahore"},
                      base_files, label="Admin · create agent (password generated)")
    A_ID, A_CODE, A_PW = d(r, "id"), d(r, "code"), d(r, "temporaryPassword")
    check("create an agent, the code and a temporary password come back", st == 200 and A_ID and A_CODE and A_CODE.startswith("AG") and A_PW, (st, r))
    check("the code is not the primary key", A_CODE != A_ID)
    check("the referral link carries the code", (d(r, "referralLink") or "").endswith("/a/" + (A_CODE or "?")), r)
    check("both card sides are on disk", file_count("idcards") == before_cards + 2, file_count("idcards"))

    st, r = multipart("POST", "/admin/agent", ADMIN, {"name": "Agent Bravo", "mobile": M(2), "address": "Flat 2, Block C, Karachi", "password": PW},
                      base_files, label="Admin · create agent (own password)")
    B_ID, B_CODE = d(r, "id"), d(r, "code")
    check("create a second agent with a chosen password, nothing generated", st == 200 and B_CODE and B_CODE != A_CODE and not d(r, "temporaryPassword"), r)

    st, r = multipart("POST", "/admin/agent", ADMIN, {"name": "Agent Dup", "mobile": M(1), "address": "Somewhere 12"}, base_files)
    check("a number that is already an agent is a 409", st == 409, (st, r))
    st, r = multipart("POST", "/admin/agent", ADMIN, {"name": "No Back", "mobile": M(3), "address": "Somewhere 12"}, {"idFront": ("f.png", front)})
    check("an ID card needs both sides", st == 400, (st, r))
    n = file_count("idcards")
    st, r = multipart("POST", "/admin/agent", ADMIN, {"name": "Bad Pic", "mobile": M(3), "address": "Somewhere 12"},
                      {"idFront": ("f.png", front), "idBack": ("b.png", b"not a picture")})
    check("a card that is not a picture is refused and leaves no file", st == 400 and file_count("idcards") == n, (st, r))
    st, r = multipart("POST", "/admin/agent", ADMIN, {"name": "Short", "mobile": "+923001234567", "address": "x"}, base_files)
    check("a too short address is refused", st == 400, (st, r))
    st, r = multipart("POST", "/admin/agent", ADMIN, {"name": "Foreign", "mobile": "+14155550100", "address": "Somewhere 12"}, base_files)
    check("only Pakistani numbers", st == 400, (st, r))
    st, r = multipart("POST", "/admin/agent", roles["support"], {"name": "Nope", "mobile": M(3), "address": "Somewhere 12"}, base_files)
    check("a support admin cannot make agents", st == 403, (st, r))
    st, r = multipart("POST", "/admin/agent", OPEN_TOKEN, {"name": "Nope", "mobile": M(3), "address": "Somewhere 12"}, base_files)
    check("an open token cannot either", st in (401, 403), (st, r))

    # an existing driver becomes an agent on their own account
    EXISTING, EXISTING_ID = onboard(M(4), "driver", "Existing Driver")
    st, r = multipart("POST", "/admin/agent", ADMIN, {"name": "Whatever", "mobile": M(4), "address": "Existing Addr 1", "password": "Other@Pass1234"}, base_files)
    check("a number with an account gets the agent role added, with its own password", st == 200 and d(r, "addedToExisting") is True and d(r, "id") == EXISTING_ID, (st, r))
    tok, _, st = login(M(4))
    check("the existing password still works", st == 200 and tok)

    print("== 3 · the agent signs in")
    A, A_UID, st = login(M(1), A_PW, "agent")
    check("the agent signs in with the temporary password, as an agent", st == 200 and A and A_UID == A_ID, st)
    st, r = call("POST", "/user/register/agent", OPEN_TOKEN, {"deviceId": "qa", "mobile": M(9), "name": "Self Agent", "gender": "male", "password": PW})
    check("nobody can register as an agent", st == 400, (st, r))
    st, r = call("GET", "/agent/me", A, label="Agent · me")
    check("me carries the code, link, address, zero totals", st == 200 and d(r, "code") == A_CODE and d(r, "referred") == 0 and d(r, "due") == 0 and d(r, "address").startswith("House 4"), r)
    check("me lists the rate for both roles", len(d(r, "rates") or []) == 2, r)
    PAX0, _ = onboard(M(5), "passenger", "Plain Rider")
    st, r = call("GET", "/agent/me", PAX0)
    check("a passenger token is refused on /agent", st in (401, 403), (st, r))
    st, r = call("GET", "/agent/me", OPEN_TOKEN)
    check("so is an open token", st in (401, 403), (st, r))
    st, r = call("GET", "/user/id-card", A, label="User · id card status")
    check("the agent's ID card is on record", st == 200 and d(r, "available") is True and d(r, "hasCard") is True, r)
    st, r = call("GET", "/user/id-card", PAX0)
    check("a passenger is told ID cards are not available", st == 200 and d(r, "available") is False, r)
    st, r = multipart("POST", "/user/id-card", PAX0, {}, {"front": ("f.png", front), "back": ("b.png", back)}, label="User · ID cards are not open to this account")
    check("and cannot upload one", st == 403, (st, r))

    print("== 4 · rates")
    for body, ok in [({"role": "driver", "registrationBonus": 100, "activityBonus": 20, "periodDays": 30, "activityCap": 2}, True),
                     ({"role": "passenger", "registrationBonus": 50, "activityBonus": 10, "periodDays": 30, "activityCap": 0}, True),
                     ({"role": "driver", "registrationBonus": 100, "activityBonus": 20, "periodDays": 0}, False),
                     ({"role": "driver", "registrationBonus": -1, "activityBonus": 0, "periodDays": 0}, False),
                     ({"role": "admin", "registrationBonus": 1, "activityBonus": 0, "periodDays": 0}, False),
                     ({"role": "driver", "registrationBonus": 99999999, "activityBonus": 0, "periodDays": 0}, False)]:
        st, r = call("PUT", "/admin/agent/rates", ADMIN, body, label="Admin · set the rates everybody gets" if ok and body["role"] == "driver" else None)
        check(f"set rate {body['role']} {body['registrationBonus']}/{body['activityBonus']}: {'accepted' if ok else 'refused'}", (st == 200) == ok, (st, r))
    st, r = call("PUT", "/admin/agent/rates", roles["support"], {"role": "driver", "registrationBonus": 1, "activityBonus": 0, "periodDays": 0})
    check("a support admin cannot set rates", st == 403, (st, r))
    st, r = call("GET", "/admin/agent/rates", ADMIN, label="Admin · rates")
    rates = {x["role"]: x for x in d(r, "rates") or []}
    check("the default rates read back", rates.get("driver", {}).get("default", {}).get("registrationBonus") == 100 and rates["passenger"]["default"]["registrationBonus"] == 50, r)

    # agent B has a rate of their own for drivers
    st, r = call("PUT", "/admin/agent/rates", ADMIN, {"agentId": B_ID, "role": "driver", "registrationBonus": 300, "activityBonus": 0, "periodDays": 0, "activityCap": 0},
                 label="Admin · give one agent a rate of their own")
    check("give agent B their own driver rate", st == 200, (st, r))
    st, r = call("GET", f"/admin/agent/rates?agent_id={B_ID}", ADMIN)
    rates = {x["role"]: x for x in d(r, "rates") or []}
    check("B's driver rate is 300 and their passenger rate is the default 50",
          rates["driver"]["effective"]["registrationBonus"] == 300 and rates["driver"]["custom"] is not None
          and rates["passenger"]["effective"]["registrationBonus"] == 50 and rates["passenger"]["custom"] is None, r)
    st, r = call("PUT", "/admin/agent/rates", ADMIN, {"agentId": str(uuid.uuid4()), "role": "driver", "registrationBonus": 1, "activityBonus": 0, "periodDays": 0})
    check("a rate for an agent that does not exist is a 404", st == 404, (st, r))

    print("== 5 · the referral link and code")
    st, r = call("GET", f"/referral?code={A_CODE.lower()}", OPEN_TOKEN, label="Referral · check a code")
    check("a code is checked case insensitively and names the agent", st == 200 and d(r, "valid") is True and d(r, "agentName") == "Agent Alpha" and d(r, "code") == A_CODE, r)
    st, r = call("GET", "/referral?code=AGNOPE1234", OPEN_TOKEN, label="Referral · an unknown code is refused")
    check("an unknown code is a 404", st == 404, (st, r))
    st, where = location(f"{BASE}/a/{A_CODE}")
    check("the link sends the browser to sign up with the code", st == 302 and "page=signup" in where and "referral=" + A_CODE in where, (st, where))
    st, where = location(f"{BASE}/a/AGNOPE1234")
    check("a code nobody has goes to the expired page", st == 302 and "page=expired" in where, (st, where))

    print("== 6 · sign ups through an agent")
    st, r = call("POST", "/user/register/passenger", OPEN_TOKEN, {"deviceId": "qa", "mobile": M(10), "name": "Bad Code Rider", "gender": "male", "password": PW, "referralCode": "AGNOPE1234"}, label="User · register with a code nobody has")
    check("an unknown code refuses the registration", st == 400 and "referral" in (r.get("message") or "").lower(), (st, r))
    tok, _, st = login(M(10))
    check("and leaves no account behind", st != 200 and sql(f"SELECT COUNT(*) FROM users WHERE mobile = '{M(10)}'") == "0")

    st, r = call("POST", f"/user/register/passenger", OPEN_TOKEN,
                 {"deviceId": "qa", "mobile": M(11), "name": "Pat Passenger", "gender": "male", "password": PW, "referralCode": A_CODE.lower()},
                 label="User · register with a referral code")
    P1_OTP = d(r, "tempOTP")
    check("a passenger registers with A's code", st == 200 and P1_OTP, (st, r))
    st, r = call("GET", "/agent/referrals", A)
    check("the referral shows as pending, and earns nothing yet", d(r, "totalCount") == 1 and r["data"]["referrals"][0]["status"] == "pending", r)
    st, r = call("GET", "/agent/me", A)
    check("nothing is earned before the number is proved", d(r, "earned") == 0 and d(r, "pending") == 1, r)
    verify(M(11), "passenger", P1_OTP)
    st, r = call("GET", "/agent/me", A)
    check("proving the number counts it and pays Rs 50", d(r, "registered") == 1 and d(r, "earned") == 50 and d(r, "due") == 50 and d(r, "passengers") == 1, r)
    time.sleep(2)
    check("the agent was notified, that is the proof",
          sql(f"SELECT COUNT(*) FROM notification_requests WHERE user_id = '{A_ID}' AND notification_type = 'agent_referral'") == "1",
          sql(f"SELECT notification_type, message FROM notification_requests WHERE user_id = '{A_ID}'"))
    st, r = call("GET", "/agent/referrals?status=registered", A, label="Agent · the people I brought")
    item = (d(r, "referrals") or [{}])[0]
    check("the referral list shows the name, a masked number and what was earned",
          item.get("name") == "Pat Passenger" and "*" in item.get("mobile", "") and item.get("earned") == 50, r)
    st, r = call("GET", "/agent/earnings", A, label="Agent · earnings")
    check("one registration earning of 50", d(r, "earned") == 50 and len(d(r, "earnings") or []) == 1 and r["data"]["earnings"][0]["kind"] == "registration", r)

    D1, D1_ID = onboard(M(12), "driver", "Dan Driver", A_CODE)
    st, r = call("GET", "/agent/me", A)
    check("a driver through A earns the driver bonus of 100", d(r, "drivers") == 1 and d(r, "earned") == 150, r)
    D2, D2_ID = onboard(M(13), "driver", "Dave Driver", B_CODE)
    D3, D3_ID = onboard(M(14), "passenger", "Penny Passenger", B_CODE)
    B, _, _ = login(M(2))
    st, r = call("GET", "/agent/me", B)
    check("B earns their own 300 for a driver and the default 50 for a passenger", d(r, "earned") == 350 and d(r, "referred") == 2, r)

    st, r = register(M(11), "driver", "Pat Passenger", B_CODE)
    check("an existing account adding a role with another agent's code is not taken over",
          sql(f"SELECT agent_id FROM agent_referrals WHERE user_id = (SELECT id FROM users WHERE mobile = '{M(11)}')") == A_ID, (st, r))
    plain, plain_id = onboard(M(15), "passenger", "Nobody Sent Me")
    check("somebody nobody brought has no referral", sql(f"SELECT COUNT(*) FROM agent_referrals WHERE user_id = '{plain_id}'") == "0")

    print("== 7 · who got whom")
    st, r = call("GET", f"/admin/user?user_id={D1_ID}", ADMIN, label="Admin · one person, with the agent who brought them")
    check("the admin's user view says which agent brought a driver", d(r, "user", "referredBy", "agentCode") == A_CODE or d(r, "referredBy", "agentCode") == A_CODE, r)
    st, r = call("GET", f"/admin/user?user_id={plain_id}", ADMIN)
    check("and says nothing for somebody nobody brought", "referredBy" not in json.dumps(r), r)
    st, r = call("GET", "/admin/agent/referrals", ADMIN, label="Admin · every referral")
    check("the referral list covers every agent", d(r, "totalCount") == 4, r)
    st, r = call("GET", f"/admin/agent/referrals?agent_id={A_ID}&role=driver", ADMIN, label="Admin · one agent's drivers")
    check("filter by agent and role", d(r, "totalCount") == 1 and r["data"]["referrals"][0]["name"] == "Dan Driver" and r["data"]["referrals"][0]["agentCode"] == A_CODE, r)
    st, r = call("GET", f"/admin/agent/referrals?search=Penny", ADMIN)
    check("search by the person's name", d(r, "totalCount") == 1, r)
    st, r = call("GET", "/admin/agent/referrals?role=admin", ADMIN)
    check("a bad role filter is refused", st == 400, (st, r))

    print("== 8 · activity bonuses")
    st, r = call("POST", "/driver/pin", D1, {"pin": "303030"})
    st, r = call("POST", "/vehicle/register", D1, {"vehicleNumber": f"AGT{SUF}1", "vehicleInfo": "White Corolla", "numberOfSeats": 4, "hasAC": True, "hasHeating": False, "pin": "303030"})
    vid = d(r, "vehicleId")
    check("the driver has a vehicle", st == 200 and vid, (st, r))

    def new_ride(token, vehicle, start):
        body = {"vehicleId": vehicle, "startDatetime": stamp(start), "estimatedEndDatetime": stamp(start + 60), "numberOfSeats": 3,
                "startLocation": f"Ag Start {SUF}", "endLocation": f"Ag End {SUF}", "routePoints": [], "routeDetails": "direct",
                "fare": 300, "makeTemplate": False, "isRecurring": False, "frequency": 1}
        return call("POST", "/ride/create", token, body)

    st, r = new_ride(D1, vid, 300)
    ride1 = d(r, "id") or d(r, "rideId")
    check("the driver posts a ride", st == 200 and ride1, (st, r))
    st, r = call("GET", "/agent/earnings?kind=activity", A)
    check("the first ride earns the agent Rs 20", d(r, "earned") == 20 and len(d(r, "earnings")) == 1, r)
    st, r = new_ride(D1, vid, 600)
    st, r = new_ride(D1, vid, 900)
    st, r = call("GET", "/agent/earnings?kind=activity", A, label="Agent · earnings of one kind")
    check("the cap of 2 stops the third", d(r, "earned") == 40 and d(r, "totalCount") == 2, r)

    st, r = call("GET", f"/ride?ride_id={ride1}", D1)
    code = d(r, "code") or d(r, "ride", "code") or ""
    st, r = call("POST", "/passenger/seat/book", OPEN_TOKEN, {"rideId": ride1, "name": "Pat Passenger", "mobileNumber": M(11), "seats": 1, "code": code})
    check("the referred passenger books a seat", st == 200, (st, r))
    st, r = call("GET", "/agent/earnings?kind=activity", A)
    check("the booking earns Rs 10 for A", d(r, "earned") == 50, r)
    st, r = call("POST", "/passenger/seat/book", OPEN_TOKEN, {"rideId": ride1, "name": "Nobody Sent Me", "mobileNumber": M(15), "seats": 1, "code": code})
    check("a booking by somebody nobody brought pays nobody", st == 200 and sql("SELECT COUNT(*) FROM agent_earnings WHERE kind = 'activity'") == "3", (st, r, sql("SELECT COUNT(*) FROM agent_earnings WHERE kind = 'activity'")))

    # outside the window: the second driver's referral is older than the period
    sql(f"UPDATE agent_referrals SET registered_at = now() - interval '40 days' WHERE user_id = '{D3_ID}'")
    sql(f"INSERT INTO agent_bonus_rates (agent_id, role, registration_bonus, activity_bonus, period_days, activity_cap) VALUES ('{B_ID}', 'passenger', 50, 10, 30, 0) ON CONFLICT DO NOTHING")
    st, r = call("GET", f"/ride?ride_id={ride1}", D1)
    st, r = call("POST", "/passenger/seat/book", OPEN_TOKEN, {"rideId": ride1, "name": "Penny", "mobileNumber": M(14), "seats": 1, "code": code})
    check("a booking after the bonus period pays nothing", st == 200 and sql(f"SELECT COUNT(*) FROM agent_earnings WHERE agent_id = '{B_ID}' AND kind = 'activity'") == "0", (st, r))
    st, r = call("PUT", "/admin/agent/rates", ADMIN, {"agentId": B_ID, "role": "driver", "registrationBonus": 300, "activityBonus": 40, "periodDays": 30, "activityCap": 1})
    st, r = call("DELETE", f"/admin/agent/rates?agent_id={B_ID}&role=passenger", ADMIN, label="Admin · remove an agent's own rate")
    check("remove B's own passenger rate", st == 200, (st, r))
    st, r = call("DELETE", f"/admin/agent/rates?agent_id={B_ID}&role=passenger", ADMIN)
    check("removing it again is a 404", st == 404, (st, r))

    print("== 9 · blocking an agent")
    st, r = call("PATCH", f"/admin/agent/status?agent_id={A_ID}", ADMIN, {"status": "inactive"}, label="Admin · block an agent")
    check("block agent A", st == 200, (st, r))
    st, r = call("GET", "/agent/me", A, label="Agent · a blocked agent is refused")
    check("their old session can no longer reach anything", st in (401, 403), (st, r))
    for path in ("/agent/referrals", "/agent/earnings", "/agent/payments", "/agent/support"):
        st, r = call("GET", path, A)
        check(f"blocked: {path}", st in (401, 403), (st, r))
    st, r = call("POST", "/agent/support", A, {"message": "let me in"})
    check("blocked: cannot write to support", st in (401, 403), (st, r))
    tok, _, st = login(M(1), A_PW, "agent")
    check("and cannot sign in again", st != 200, st)
    before = sql(f"SELECT COALESCE(SUM(amount), 0) FROM agent_earnings WHERE agent_id = '{A_ID}'")
    P2, P2_ID = onboard(M(16), "passenger", "While Blocked", A_CODE)
    check("somebody who signs up through a blocked agent is still recorded as theirs",
          sql(f"SELECT agent_id FROM agent_referrals WHERE user_id = '{P2_ID}'") == A_ID)
    check("but the blocked agent earns nothing from it", sql(f"SELECT COALESCE(SUM(amount), 0) FROM agent_earnings WHERE agent_id = '{A_ID}'") == before)
    st, r = call("GET", "/admin/agents?status=inactive", ADMIN)
    check("the admin lists blocked agents", d(r, "totalCount") == 1 and r["data"]["agents"][0]["id"] == A_ID, r)
    st, r = call("PATCH", f"/admin/agent/status?agent_id={A_ID}", ADMIN, {"status": "active"}, label="Admin · unblock an agent")
    A, _, st = login(M(1), A_PW, "agent")
    st, r = call("GET", "/agent/me", A)
    check("unblocked, they sign in and see everything again", st == 200 and d(r, "earned") == 200, r)

    print("== 10 · what is due and what is paid")
    st, r = call("GET", f"/admin/agent?agent_id={A_ID}", ADMIN, label="Admin · one agent")
    earned = d(r, "earned")
    check("the detail has earned, paid, due and a split by role", earned and d(r, "due") == earned and d(r, "drivers") == 1 and d(r, "hasIdCard") is True, r)
    st, r = call("GET", "/admin/agents?search=Alpha", ADMIN, label="Admin · agents")
    check("the list shows totals per agent", d(r, "totalCount") == 1 and r["data"]["agents"][0]["due"] == earned, r)
    st, r = call("POST", "/admin/agent/payment", ADMIN, {"agentId": A_ID, "amount": earned + 1, "note": "too much"}, label="Admin · paying more than is due is refused")
    check("paying more than is due is a 409", st == 409, (st, r))
    st, r = call("POST", "/admin/agent/payment", ADMIN, {"agentId": A_ID, "amount": 0})
    check("a payment of nothing is refused", st == 400, (st, r))
    st, r = call("POST", "/admin/agent/payment", roles["support"], {"agentId": A_ID, "amount": 10})
    check("a support admin cannot pay", st == 403, (st, r))
    st, r = call("POST", "/admin/agent/payment", roles["finance"], {"agentId": A_ID, "amount": 100, "note": "first instalment", "paidOn": "2026-12-01"}, label="Admin · record a payment to an agent")
    check("a finance admin records Rs 100", st == 200 and d(r, "due") == earned - 100, (st, r))
    st, r = call("GET", "/agent/payments", A, label="Agent · my payments and what is due")
    check("the agent sees the payment, what is paid and what is due", d(r, "paid") == 100 and d(r, "due") == earned - 100 and len(d(r, "payments")) == 1, r)
    time.sleep(1)
    check("the agent was told about the payment", sql(f"SELECT COUNT(*) FROM notification_requests WHERE user_id = '{A_ID}' AND notification_type = 'agent_payment'") == "1")

    due = earned - 100
    results = []

    def pay():
        results.append(call("POST", "/admin/agent/payment", ADMIN, {"agentId": A_ID, "amount": due, "note": "race"})[0])

    threads = [threading.Thread(target=pay) for _ in range(4)]
    [t.start() for t in threads]
    [t.join() for t in threads]
    check("four payments of the whole due made together leave exactly one standing", sorted(results) == [200, 409, 409, 409], results)
    st, r = call("GET", f"/admin/agent/payments?agent_id={A_ID}", ADMIN, label="Admin · an agent's payments")
    check("the agent is fully paid, nothing is owed", d(r, "due") == 0 and d(r, "paid") == earned and d(r, "totalCount") == 2, r)
    race = [p for p in d(r, "payments") if p["note"] == "race"][0]["id"]
    st, r = call("DELETE", f"/admin/agent/payment?payment_id={race}", ADMIN, label="Admin · void a payment")
    check("voiding the mistaken payment restores what is due", st == 200, (st, r))
    st, r = call("DELETE", f"/admin/agent/payment?payment_id={race}", ADMIN)
    check("voiding it twice is a 409", st == 409, (st, r))
    st, r = call("GET", "/agent/me", A)
    check("the agent's due is back to what the void restored", d(r, "due") == due and d(r, "paid") == 100, r)
    st, r = call("POST", "/admin/agent/bonus", roles["finance"], {"agentId": A_ID, "amount": 500, "note": "festival bonus"}, label="Admin · grant a bonus to one agent")
    check("a one off bonus is granted to one agent", st == 200, (st, r))
    st, r = call("POST", "/admin/agent/bonus", ADMIN, {"agentId": A_ID, "amount": 500})
    check("a bonus needs a note", st == 400, (st, r))
    st, r = call("GET", "/agent/earnings?kind=manual", A)
    check("the agent sees it as a manual earning", d(r, "earned") == 500, r)
    st, r = call("GET", "/agent/me", A)
    check("and it is added to what is due", d(r, "due") == due + 500, r)

    print("== 11 · support")
    st, r = call("POST", "/agent/support", A, {"message": "When is my next payment?"}, label="Agent · write to support")
    check("the agent writes to support", st == 200 and d(r, "from") == "agent", (st, r))
    st, r = call("POST", "/agent/support", A, {"message": "   "})
    check("an empty message is refused", st == 400, (st, r))
    st, r = call("POST", "/agent/support", A, {"message": "x" * 1001})
    check("a very long message is refused", st == 400, (st, r))
    st, r = call("POST", "/agent/support", A, {"message": "<script>alert(1)</script>"}, label="Agent · markup in a message is refused")
    check("markup is refused", st == 400, (st, r))
    st, r = call("POST", "/agent/support", B, {"message": "Hello from B"})
    st, r = call("GET", "/admin/agent/support?status=unread", roles["support"], label="Admin · support inbox")
    check("support sees two unread conversations", d(r, "unreadTotal") == 2 and d(r, "totalCount") == 2, r)
    st, r = call("GET", "/admin/agent/support", roles["finance"])
    check("a finance admin may not read support", st == 403, (st, r))
    st, r = call("GET", f"/admin/agent/support/thread?agent_id={A_ID}&peek=true", roles["support"])
    check("peeking does not mark anything read", st == 200 and len(d(r, "messages")) == 1 and d(r, "messages")[0]["read"] is False, r)
    st, r = call("GET", "/agent/support", A)
    check("the agent sees their message as not yet read by support", r["data"]["messages"][-1]["read"] is False, r)
    st, r = call("GET", f"/admin/agent/support/thread?agent_id={A_ID}", roles["support"], label="Admin · open a conversation")
    check("opening it reads it", st == 200 and d(r, "name") == "Agent Alpha", r)
    st, r = call("GET", "/admin/agent/support?status=unread", roles["support"])
    check("one unread conversation is left", d(r, "unreadTotal") == 1 and d(r, "totalCount") == 1 and r["data"]["threads"][0]["agentId"] == B_ID, r)
    st, r = call("PATCH", "/admin/agent/support/read", roles["support"], {"agentId": A_ID, "read": False}, label="Admin · mark a conversation unread")
    st, r = call("GET", "/admin/agent/support?status=unread", roles["support"])
    check("marking it unread brings it back", d(r, "unreadTotal") == 2, r)
    st, r = call("PATCH", "/admin/agent/support/read", roles["support"], {"agentId": A_ID, "read": True})
    check("and read again", st == 200, (st, r))
    st, r = call("POST", "/admin/agent/support/reply", roles["support"], {"agentId": A_ID, "message": "Next Friday."}, label="Admin · reply to an agent")
    check("support replies", st == 200, (st, r))
    st, r = call("GET", "/agent/me", A)
    check("the agent has one unread reply", d(r, "unreadSupport") == 1, r)
    st, r = call("GET", "/agent/support", A, label="Agent · the conversation")
    msgs = d(r, "messages")
    check("the conversation reads in order, oldest first, and the first message was read", [m["from"] for m in msgs][-2:] == ["agent", "admin"] and msgs[-2]["read"] is True, r)
    st, r = call("GET", "/agent/me", A)
    check("opening it clears the unread count", d(r, "unreadSupport") == 0, r)
    check("the reply pushed to the agent", sql(f"SELECT COUNT(*) FROM notification_requests WHERE user_id = '{A_ID}' AND notification_type = 'agent_support_reply'") == "1")

    print("== 12 · the ID card")
    st, r = call("GET", f"/admin/agent/id-card?agent_id={A_ID}&side=front", ADMIN, label="Admin · open an ID card side")
    url = d(r, "url")
    check("the admin gets a signed link", st == 200 and url and "sig=" in url, (st, r))
    st, payload, headers = _send("GET", local(url), None, None, None, raw=True)
    check("the link serves the front picture, uncached", st == 200 and payload[:4] == b"\x89PNG" and "no-store" in headers.get("Cache-Control", ""), (st, headers))
    st, payload, headers = _send("GET", local(url).replace("sig=", "sig=0"), None, None, None, raw=True)
    check("a tampered link is refused", st == 403, st)
    st, r = call("GET", f"/admin/agent/id-card?agent_id={A_ID}&side=top", ADMIN)
    check("a bad side is refused", st == 400, (st, r))
    st, r = call("GET", f"/admin/agent/id-card?agent_id={A_ID}&side=front", roles["support"])
    check("only those who manage agents may open a card", st == 403, (st, r))
    st, payload, _ = _send("GET", f"{BASE}/media/idcards/", None, None, None, raw=True)
    check("the cards are not served from the public media folder", st == 404, st)
    n = file_count("idcards")
    st, r = multipart("PUT", f"/admin/agent/id-card?agent_id={A_ID}", ADMIN, {}, {"idFront": ("f.png", png((1, 1, 1)))}, label="Admin · replace one side of an ID card")
    check("replacing one side swaps just that file", st == 200 and file_count("idcards") == n, (st, r, file_count("idcards"), n))
    st, r = multipart("POST", "/user/id-card", A, {}, {"back": ("b.png", png((2, 2, 2)))}, label="User · agent replaces a side of their ID card")
    check("the agent can replace a side too", st == 200 and d(r, "hasCard") is True and file_count("idcards") == n, (st, r))
    st, r = multipart("POST", "/user/id-card", A, {}, {"back": ("b.png", b"junk")})
    check("junk is refused and leaves the card as it was", st == 400 and file_count("idcards") == n, (st, r))

    print("== 13 · the rest of the console")
    st, r = call("PATCH", f"/admin/agent?agent_id={A_ID}", ADMIN, {"name": "Agent Alpha Two", "address": "New address 77"}, label="Admin · edit an agent")
    check("edit the name and address", st == 200, (st, r))
    st, r = call("GET", f"/admin/agent?agent_id={A_ID}", ADMIN)
    check("they read back", d(r, "name") == "Agent Alpha Two" and d(r, "address") == "New address 77", r)
    st, r = call("PATCH", f"/admin/agent?agent_id={A_ID}", ADMIN, {})
    check("an empty edit is refused", st == 400, (st, r))
    st, r = call("GET", "/admin/agents?limit=0", ADMIN)
    check("a bad limit is refused", st == 400, (st, r))
    st, r = call("GET", "/admin/agent?agent_id=nope", ADMIN)
    check("a bad id is refused", st in (400, 404), (st, r))
    st, r = call("GET", f"/admin/agent?agent_id={uuid.uuid4()}", ADMIN)
    check("an unknown agent is a 404", st == 404, (st, r))
    st, r = call("GET", f"/admin/agent?agent_id={plain_id}", ADMIN)
    check("somebody who is not an agent is a 404", st == 404, (st, r))
    st, r = call("GET", "/admin/agents", roles["operations"])
    check("operations may list agents", st == 200, (st, r))
    st, r = call("GET", "/admin/agent/earnings?agent_id=" + A_ID, roles["finance"])
    check("finance may read earnings", st == 200, (st, r))
    check("every admin action was audited", int(sql("SELECT COUNT(*) FROM audit_logs WHERE action LIKE 'agent.%'") or 0) >= 12, sql("SELECT action FROM audit_logs WHERE action LIKE 'agent.%'"))
    st, r = call("GET", "/admin/me", ADMIN)
    check("the admin's permissions list the agent ones", all(p in (d(r, "admin", "permissions") or []) for p in ("agents.view", "agents.manage", "agents.pay", "agents.support")), r)

    os.makedirs(os.path.dirname(os.path.abspath(RECORD_PATH)), exist_ok=True)
    with open(RECORD_PATH, "w") as f:
        json.dump({"results": RECORDED}, f, indent=1)

    print(f"\n{len(PASS)} passed, {len(FAIL)} failed")
    for name in FAIL:
        print("  FAILED: " + name)
    sys.exit(1 if FAIL else 0)


if __name__ == "__main__":
    main()
