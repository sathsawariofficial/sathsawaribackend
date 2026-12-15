#!/usr/bin/env python3
"""Adversarial end to end tests for the one-account-many-roles identity model.

This goes after the places where "a person is one row and a role is another" can
come apart: the same number arriving twice, a role switched off under a live token,
a role given up while the other survives, a token that still names a role its holder
no longer has, and the number being freed only when the last role goes.
"""
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request

BASE = os.environ.get("SATH_BASE", "http://localhost:5107")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
PW = "Golang@12122"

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


def check(name, ok, detail=""):
    (PASS if ok else FAIL).append(name)
    print(("  ok   " if ok else "  FAIL ") + name + (("  — " + str(detail)[:220]) if not ok else ""))


def d(resp, *keys):
    cur = resp.get("data")
    for k in keys:
        if not isinstance(cur, dict):
            return None
        cur = cur.get(k)
    return cur


def register(mobile, role, name="Test Person", gender="male", password=PW):
    return call("POST", f"/user/register/{role}", OPEN_TOKEN,
                {"deviceId": "qa", "mobile": mobile, "name": name,
                 "gender": gender, "password": password})


def activate(mobile, role, otp):
    return call("POST", "/otp/verify", OPEN_TOKEN,
                {"mobile": mobile, "otp": otp, "operation": "ACTIVATE_ROLE_" + role.upper()})


def login(mobile, password=PW, role=None):
    body = {"deviceId": "qa", "mobile": mobile, "password": password}
    if role:
        body["role"] = role
    return call("POST", "/user/login", OPEN_TOKEN, body)


def onboard(mobile, role, name="Test Person", gender="male"):
    """register + verify + login, returning the token."""
    st, r = register(mobile, role, name, gender)
    otp = d(r, "tempOTP")
    activate(mobile, role, otp)
    st, r = login(mobile)
    return d(r, "sessionId"), d(r, "user", "id")


def section(title):
    print("\n" + "=" * 78 + "\n" + title + "\n" + "=" * 78)


SUF = os.environ.get("QA_SUFFIX", "7001")


def M(n):
    return f"+9231{SUF}{n:04d}"


# =============================================================================
section("A · one number is one person, arriving in either order")
# =============================================================================

# driver first, then passenger
a = M(1)
tok_a, id_a = onboard(a, "driver", "Ada Driver")
st, r = register(a, "passenger", "Ada Driver")
check("A1 driver then passenger reuses the account", d(r, "userId") == id_a, r)
check("A1 and says so", d(r, "addedToExisting") is True, r)
check("A1 and lists both roles", sorted(d(r, "roles") or []) == ["driver", "passenger"], r)

# passenger first, then driver — the reverse order must behave identically
b = M(2)
tok_b, id_b = onboard(b, "passenger", "Bob Rider", "male")
st, r = register(b, "driver", "Bob Rider")
check("A2 passenger then driver reuses the account", d(r, "userId") == id_b, r)
check("A2 and lists both roles", sorted(d(r, "roles") or []) == ["driver", "passenger"], r)

# the second role must be usable immediately, without another otp
st, r = login(b)
tok_b = d(r, "sessionId")
check("A2 both roles come back active",
      sorted([x["role"] for x in (d(r, "user", "roles") or []) if x["status"] == "active"]) == ["driver", "passenger"], r)
st, _ = call("GET", "/driver/info", tok_b)
check("A2 the new driver role works at once", st == 200, st)

# a wrong password must not let somebody attach themselves to another person
c = M(3)
onboard(c, "driver", "Carl Driver")
st, r = register(c, "passenger", "Impostor", password="Wr0ngPass!")
check("A3 wrong password cannot claim a number", st == 400, (st, r))
st, r = login(c, password="Wr0ngPass!")
check("A3 and the impostor's password does not work", st != 200, (st, r))

# =============================================================================
section("B · the same number cannot become two accounts")
# =============================================================================
e = M(5)
st1, r1 = register(e, "driver", "First")
st2, r2 = register(e, "driver", "Second")
check("B1 re-registering a pending role is allowed (restart)", st2 == 200, (st2, r2))
check("B1 and it is still one account", d(r1, "userId") == d(r2, "userId"), (r1, r2))

st, r = register(e, "driver", "Stranger", password="Str4nger!Pass")
check("B1 another password cannot begin it again while a code is out", st == 400, (st, r))

otp = d(r2, "tempOTP")
activate(e, "driver", otp)
st, r = register(e, "driver", "Third")
check("B2 re-registering an ACTIVE role is refused", st == 400, (st, r))
st, r = login(e, password="Str4nger!Pass")
check("B2 and the stranger's password never took", st != 200, (st, r))

# =============================================================================
section("C · a role can be switched off without touching the person")
# =============================================================================
f = M(6)
tok_f, id_f = onboard(f, "driver", "Dora Both")
register(f, "passenger", "Dora Both")
st, r = login(f)
tok_f = d(r, "sessionId")

st, _ = call("PATCH", "/user/role/status", tok_f, {"role": "driver", "status": "inactive"})
check("C1 switching driving off is accepted", st == 200, st)
st, _ = call("GET", "/driver/info", tok_f)
check("C1 driver apis refuse at once, on the live token", st in (401, 403), st)
st, _ = call("GET", "/passenger/availability", tok_f)
check("C1 riding is untouched", st == 200, st)
st, r = call("GET", "/user/info", tok_f)
check("C1 the person is still there", st == 200, st)

# logging in again must not hand back a role that is switched off
st, r = login(f)
active = sorted([x["role"] for x in (d(r, "user", "roles") or []) if x["status"] == "active"])
check("C2 a fresh login omits the switched off role", active == ["passenger"], r)
tok_f2 = d(r, "sessionId")
st, _ = call("GET", "/driver/info", tok_f2)
check("C2 and the fresh token cannot drive", st in (401, 403), st)

# asking to log in AS the switched off role must be refused, not silently widened
st, r = login(f, role="driver")
check("C3 login narrowed to a switched off role is refused", st != 200, (st, r))

call("PATCH", "/user/role/status", tok_f2, {"role": "driver", "status": "active"})
st, r = login(f)
check("C4 switching it back on restores it",
      sorted([x["role"] for x in (d(r, "user", "roles") or []) if x["status"] == "active"]) == ["driver", "passenger"], r)

# =============================================================================
section("D · giving up a role is not giving up the person")
# =============================================================================
g = M(7)
tok_g, id_g = onboard(g, "driver", "Eve Both")
register(g, "passenger", "Eve Both")
st, r = login(g)
tok_g = d(r, "sessionId")
call("POST", "/driver/pin", tok_g, {"pin": "191919"})

st, r = call("DELETE", "/driver/delete", tok_g, {"pin": "191919"})
check("D1 giving up driving is accepted", st == 200, (st, r))
st, r = login(g)
check("D1 the account survives it", st == 200, (st, r))
check("D1 with only the riding role left",
      [x["role"] for x in (d(r, "user", "roles") or [])] == ["passenger"], r)
tok_g = d(r, "sessionId")
st, _ = call("GET", "/passenger/availability", tok_g)
check("D1 and riding still works", st == 200, st)
st, _ = call("GET", "/driver/info", tok_g)
check("D1 while driving does not", st in (401, 403), st)

# now give up the last role: the person should go with it, and free the number
st, r = call("DELETE", "/passenger/delete", tok_g)
check("D2 giving up the last role is accepted", st == 200, (st, r))
st, r = login(g)
check("D2 the account is gone", st != 200, (st, r))
st, r = register(g, "driver", "Somebody New")
check("D2 and the number can be registered again", st == 200, (st, r))
check("D2 as a brand new person", d(r, "userId") != id_g, (r, id_g))

# =============================================================================
section("E · a token must not outlive what it claims")
# =============================================================================
h = M(8)
tok_h, id_h = onboard(h, "driver", "Frank Both")
register(h, "passenger", "Frank Both")
st, r = login(h)
tok_h = d(r, "sessionId")
call("POST", "/driver/pin", tok_h, {"pin": "181818"})

# the token still says driver, but the role is gone from under it
call("DELETE", "/driver/delete", tok_h, {"pin": "181818"})
st, r = call("GET", "/driver/info", tok_h)
check("E1 a token naming a role the holder gave up is refused", st in (401, 403), (st, r))
st, r = call("GET", "/user/info", tok_h)
check("E1 but the same token is still them", st == 200, (st, r))

# a role added after the token was minted must not be reachable on the old token
i = M(9)
tok_i, id_i = onboard(i, "driver", "Gina Later")
st, r = call("POST", "/user/role", tok_i, {"role": "passenger"})
check("E2 adding a role while signed in is accepted", st == 200, (st, r))
st, r = call("GET", "/passenger/availability", tok_i)
check("E2 the OLD token cannot use it yet", st in (401, 403), (st, r))
st, r = login(i)
st, r2 = call("GET", "/passenger/availability", d(r, "sessionId"))
check("E2 a fresh token can", st == 200, (st, r2))

# =============================================================================
section("F · admins are not self-service, and are users too")
# =============================================================================
j = M(10)
st, r = register(j, "admin", "Wannabe Admin")
check("F1 registering as an admin is refused", st == 400, (st, r))
st, r = call("POST", "/user/role", tok_i, {"role": "admin"})
check("F2 adding the admin role to yourself is refused", st == 400, (st, r))
st, r = register(j, "sysop", "Bogus Role")
check("F3 an unknown role is refused", st == 400, (st, r))

st, r = call("POST", "/admin/login", OPEN_TOKEN,
             {"username": os.environ.get("SATH_ADMIN_USER", "twssawari"),
              "password": os.environ.get("SATH_ADMIN_PASSWORD", "vR7!xK2@pQ9#Lm4$Zw8^Ty1&Nc5*Hs3%Df6!Ba")})
admin_tok = d(r, "sessionId")
check("F4 the admin signs in", st == 200 and bool(admin_tok), (st, r))
st, r = call("GET", "/user/info", admin_tok)
check("F5 an admin is a user like anybody else", st == 200, (st, r))
check("F5 with no mobile number", d(r, "user", "mobile") == "", r)
check("F5 and the admin role", [x["role"] for x in (d(r, "user", "roles") or [])] == ["admin"], r)
st, _ = call("GET", "/driver/info", admin_tok)
check("F6 an admin cannot drive", st in (401, 403), st)

# =============================================================================
section("G · an admin suspends a role, not a person")
# =============================================================================
k = M(11)
tok_k, id_k = onboard(k, "driver", "Hana Both")
register(k, "passenger", "Hana Both")
st, r = login(k)
tok_k = d(r, "sessionId")

st, r = call("PATCH", f"/admin/passenger/status?passenger_id={id_k}", admin_tok, {"status": "inactive"})
check("G1 admin suspends the passenger role", st == 200, (st, r))
st, _ = call("GET", "/passenger/availability", tok_k)
check("G1 riding stops at once", st in (401, 403), st)
st, _ = call("GET", "/driver/info", tok_k)
check("G1 driving carries on", st == 200, st)
st, r = login(k)
check("G1 and they can still sign in as a driver", st == 200, (st, r))

call("PATCH", f"/admin/passenger/status?passenger_id={id_k}", admin_tok, {"status": "active"})
st, r = call("PATCH", f"/admin/driver/status?driver_id={id_k}", admin_tok, {"status": "inactive"})
check("G2 admin suspends the driver role", st == 200, (st, r))
st, r = login(k)
st, _ = call("GET", "/passenger/availability", d(r, "sessionId"))
check("G2 riding is unaffected", st == 200, st)
call("PATCH", f"/admin/driver/status?driver_id={id_k}", admin_tok, {"status": "active"})

# suspending a role somebody does not hold should not silently succeed
m = M(12)
_, id_m = onboard(m, "driver", "Ivan DriverOnly")
st, r = call("PATCH", f"/admin/passenger/status?passenger_id={id_m}", admin_tok, {"status": "inactive"})
check("G3 suspending a role they do not hold is refused", st == 400, (st, r))

# =============================================================================
section("H · one password, one session, for the whole person")
# =============================================================================
n = M(13)
tok_n, id_n = onboard(n, "driver", "Jane Both")
register(n, "passenger", "Jane Both")
st, r = login(n)
tok_n = d(r, "sessionId")

st, r = call("POST", "/user/password/reset", tok_n,
             {"oldPassword": PW, "newPassword": "Golang@99999"})
check("H1 a password change is accepted", st == 200, (st, r))
otp = d(r, "tempOTP")
st, r = login(n, password="Golang@99999")
check("H1 and does nothing until the otp is confirmed", st != 200, (st, r))
st, r = call("POST", "/otp/verify", OPEN_TOKEN,
             {"mobile": n, "otp": otp, "operation": "UPDATE_PASSWORD"})
check("H1 confirming it works", st == 200, (st, r))
st, _ = call("GET", "/user/info", tok_n)
check("H1 and it signs out the session held before the change", st == 401, st)
st, r = login(n, password="Golang@99999")
check("H2 the new password signs them in", st == 200, (st, r))
check("H2 for BOTH roles, because a person has one password",
      sorted([x["role"] for x in (d(r, "user", "roles") or [])]) == ["driver", "passenger"], r)
tok_n = d(r, "sessionId")
st, r = login(n, password=PW)
check("H2 and the old password is dead", st != 200, (st, r))

st, r = call("GET", "/user/logout", tok_n)
check("H3 logout is accepted", st == 200, (st, r))
st, _ = call("GET", "/driver/info", tok_n)
check("H3 and ends every role at once", st in (401, 403), st)
st, _ = call("GET", "/passenger/availability", tok_n)
check("H3 including the other one", st in (401, 403), st)

# =============================================================================
section("I · a narrowed token stays narrow")
# =============================================================================
p = M(14)
tok_p, id_p = onboard(p, "driver", "Karl Both")
register(p, "passenger", "Karl Both")
st, r = login(p, role="driver")
narrow = d(r, "sessionId")
st, _ = call("GET", "/driver/info", narrow)
check("I1 a driver-narrowed token drives", st == 200, st)
st, _ = call("GET", "/passenger/availability", narrow)
check("I1 and cannot ride", st in (401, 403), st)
st, _ = call("GET", "/user/info", narrow)
check("I1 but is still them", st == 200, st)

st, r = login(p, role="passenger")
narrow2 = d(r, "sessionId")
st, _ = call("GET", "/passenger/availability", narrow2)
check("I2 a passenger-narrowed token rides", st == 200, st)
st, _ = call("GET", "/driver/info", narrow2)
check("I2 and cannot drive", st in (401, 403), st)

st, r = login(p, role="admin")
check("I3 narrowing to a role they do not hold is refused", st != 200, (st, r))

# =============================================================================
section("J · validation and rubbish input")
# =============================================================================
st, r = call("POST", "/user/login", OPEN_TOKEN, {"mobile": M(99), "password": PW})
check("J1 logging in as a number nobody has is refused", st != 200, (st, r))
st, r = call("POST", "/user/login", OPEN_TOKEN, {"mobile": "not-a-number", "password": PW})
check("J2 a malformed number is refused", st == 400, (st, r))
st, r = register(M(15), "driver", "X", password="weak")
check("J3 a weak password is refused", st == 400, (st, r))
st, r = register(M(16), "driver", "Y", gender="martian")
check("J4 a bad gender is refused", st == 400, (st, r))
st, r = call("PATCH", "/user/role/status", tok_i, {"role": "driver", "status": "banana"})
check("J5 a bad status is refused", st == 400, (st, r))
st, r = call("POST", "/user/role", tok_i, {"role": ""})
check("J6 an empty role is refused", st == 400, (st, r))
st, r = call("GET", "/user/info", "not-a-token")
check("J7 rubbish token is refused", st == 401, (st, r))
st, r = call("GET", "/user/info", OPEN_TOKEN)
check("J8 an open token is not a signed in token", st == 401, (st, r))

# =============================================================================
section("S · you cannot lock yourself out")
# =============================================================================
s1 = M(20)
tok_s, id_s = onboard(s1, "driver", "Only One Role")
st, r = call("PATCH", "/user/role/status", tok_s, {"role": "driver", "status": "inactive"})
check("S1 switching off your ONLY role is refused", st == 400, (st, r))
st, r = login(s1)
check("S1 so you can still sign in", st == 200, (st, r))
st, _ = call("GET", "/driver/info", tok_s)
check("S1 and still drive", st == 200, st)

# with a second role there is something left, so it is allowed
register(s1, "passenger", "Only One Role")
st, r = login(s1)
tok_s = d(r, "sessionId")
st, r = call("PATCH", "/user/role/status", tok_s, {"role": "driver", "status": "inactive"})
check("S2 with a second role, switching one off is allowed", st == 200, (st, r))
st, r = call("PATCH", "/user/role/status", tok_s, {"role": "passenger", "status": "inactive"})
check("S2 but switching off the last one left is refused", st == 400, (st, r))
st, r = login(s1)
check("S2 so they are never locked out", st == 200, (st, r))

# an admin CAN leave somebody with nothing, because an admin can undo it
st, r = call("POST", "/admin/login", OPEN_TOKEN,
             {"username": os.environ.get("SATH_ADMIN_USER", "twssawari"),
              "password": os.environ.get("SATH_ADMIN_PASSWORD", "vR7!xK2@pQ9#Lm4$Zw8^Ty1&Nc5*Hs3%Df6!Ba")})
adm = d(r, "sessionId")
s2 = M(21)
_, id_s2 = onboard(s2, "driver", "Suspend Me Fully")
st, r = call("PATCH", f"/admin/driver/status?driver_id={id_s2}", adm, {"status": "inactive"})
check("S3 an admin may suspend somebody's only role", st == 200, (st, r))
st, r = login(s2)
check("S3 which does stop them signing in", st != 200, (st, r))
st, r = call("PATCH", f"/admin/driver/status?driver_id={id_s2}", adm, {"status": "active"})
check("S3 and the admin can put it back", st == 200, (st, r))
st, r = login(s2)
check("S3 letting them back in", st == 200, (st, r))

# =============================================================================
section("T · a role has to be one the account can actually carry")
# =============================================================================
st, r = call("POST", "/user/role", adm, {"role": "driver"})
check("T1 an admin with no number cannot take up driving", st == 400, (st, r))
check("T1 and is told why", "mobile number" in str(r.get("message", "")).lower(), r)

# =============================================================================
section("U · a refusal explains itself")
# =============================================================================
u = M(22)
tok_u, id_u = onboard(u, "driver", "Service Owner")
call("POST", "/driver/pin", tok_u, {"pin": "232323"})
call("POST", "/vehicle/register", tok_u,
     {"vehicleNumber": f"SVC-{SUF}-1", "vehicleInfo": "Van", "numberOfSeats": 6,
      "hasAC": True, "hasHeating": False, "pin": "232323"})
st, r = call("POST", "/pickdrop", tok_u, {"name": "QA School Run", "description": "qa", "advertisement": {"title": "QA school run", "description": "", "fare": 6000, "daysOfWeek": [1, 2, 3, 4, 5],
    "startTime": "06:30", "endTime": "08:30", "locations": [{"location": "Stop A", "lat": 33.6, "lng": 73.0},
                                                             {"location": "Stop B", "lat": 33.7, "lng": 73.1}]}})
check("U0 they own a Pick & Drop service", st == 200, (st, r))
st, r = call("DELETE", "/driver/delete", tok_u, {"pin": "232323"})
check("U1 giving up driving while owning a service is refused", st == 400, (st, r))
check("U1 and says what to do about it",
      "pick & drop" in str(r.get("message", "")).lower(),
      "message was: " + str(r.get("message")))

# =============================================================================
section("K · gender, which drivers used to lose")
# =============================================================================
q = M(17)
st, r = register(q, "driver", "Lena Driver", gender="female")
activate(q, "driver", d(r, "tempOTP"))
st, r = login(q)
check("K1 a driver's gender is kept now", d(r, "user", "gender") == "female", r)

# =============================================================================
print("\n" + "=" * 78)
print(f"RESULT: {len(PASS)} passed, {len(FAIL)} failed")
if FAIL:
    print("\nFAILED:")
    for f in FAIL:
        print("  - " + f)
print("=" * 78)
sys.exit(1 if FAIL else 0)
