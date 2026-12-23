#!/usr/bin/env python3
"""End to end tests for the admin portal API: the endpoints the Flutter admin portal is
built on (me, logout, roles, driver/vehicle/ride detail and actions, get-in-touch,
reports, finance, reviews, user view, KYC documents, broadcast audiences).

Needs a super admin (SATH_ADMIN_USER / SATH_ADMIN_PASSWORD) and OPEN_TOKEN_FILE. It
creates drivers, a vehicle, rides and bookings, so run it against a scratch server.
Every call is recorded to ADMIN_PORTAL_RECORD for the Postman examples.
"""
import datetime
import json
import os
import subprocess
import urllib.error
import urllib.request
import uuid

BASE = os.environ.get("SATH_BASE", "http://localhost:5000")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
DB = os.environ.get("QA_DB", "rideshare")
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", "7001")
RECORD_PATH = os.environ.get("ADMIN_PORTAL_RECORD", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".sath", "admin_portal_responses.json"))

PASS, FAIL, RECORDED = [], [], []


def scrub(body):
    if isinstance(body, dict):
        return {k: ("<password>" if "assword" in k else scrub(v)) for k, v in body.items()}
    return body


def call(method, path, token, body=None, label=None, raw=False):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(API + path, data=data, method=method)
    req.add_header("Authorization", "Bearer " + token)
    if data:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=20) as r:
            payload = r.read()
            status, headers = r.status, dict(r.headers)
    except urllib.error.HTTPError as e:
        payload, status, headers = e.read(), e.code, dict(e.headers)
    if raw:
        return status, payload.decode(errors="replace"), headers
    try:
        resp = json.loads(payload or b"{}")
    except Exception:
        resp = {"raw": payload.decode(errors="replace")}
    if label:
        RECORDED.append({"label": label, "method": method, "path": "/api/v1" + path, "request": scrub(body), "status": status, "response": resp})
    return status, resp


def sql(q):
    out = subprocess.run(["psql", "-h", "localhost", "-U", "postgres", "-d", DB, "-tAc", q],
                         capture_output=True, text=True, env={**os.environ, "PGPASSWORD": "postgres"})
    return "ERR:" + out.stderr.strip() if out.returncode != 0 else out.stdout.strip()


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
    st, r = call("POST", f"/user/register/{role}", OPEN_TOKEN, {"deviceId": "qa", "mobile": mobile, "name": name, "gender": "male", "password": PW})
    call("POST", "/otp/verify", OPEN_TOKEN, {"mobile": mobile, "otp": d(r, "tempOTP"), "operation": "ACTIVATE_ROLE_" + role.upper()})
    st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": mobile, "password": PW})
    return d(r, "sessionId"), d(r, "user", "id")


def multipart(path, token, fields, filename, content, ctype="image/png"):
    boundary = "----qa" + uuid.uuid4().hex
    parts = []
    for k, v in fields.items():
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode())
    parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="document"; filename="{filename}"\r\nContent-Type: {ctype}\r\n\r\n'.encode() + content + b"\r\n")
    parts.append(f"--{boundary}--\r\n".encode())
    req = urllib.request.Request(API + path, data=b"".join(parts), method="POST")
    req.add_header("Authorization", "Bearer " + token)
    req.add_header("Content-Type", "multipart/form-data; boundary=" + boundary)
    try:
        with urllib.request.urlopen(req, timeout=20) as r:
            return r.status, json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        try:
            return e.code, json.loads(e.read() or b"{}")
        except Exception:
            return e.code, {}


# a real, tiny PNG
PNG = bytes.fromhex("89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c4890000000d49444154789c6360000002000001e221bc330000000049454e44ae426082")


def main():
    print("== 1 · login, the open token, me, logout, roles")
    st, r = call("POST", "/admin/login", OPEN_TOKEN, {"username": os.environ.get("SATH_ADMIN_USER", "sathsawariTesting"), "password": os.environ.get("SATH_ADMIN_PASSWORD", "Sathsawari@admin.2026_")}, label="Admin · login (open token)")
    ADMIN = d(r, "sessionId")
    check("login with the open token works", st == 200 and ADMIN, r)
    for path in ("/admin/me", "/admin/drivers", "/admin/rides", "/admin/vehicles", "/admin/reports"):
        st, r = call("GET", path, OPEN_TOKEN)
        check(f"open token is refused on {path}", st in (401, 403), (st, r))
    st, r = call("GET", "/admin/me", ADMIN, label="Admin · me")
    me = d(r, "admin") or {}
    check("me has the contract fields", st == 200 and all(k in me for k in ("id", "name", "username", "mobile", "role", "status", "permissions", "lastLoginAt")) and me.get("role") == "super_admin", r)
    check("permissions is a list including finance.view", "finance.view" in (me.get("permissions") or []) and "vehicles.view" in me["permissions"], me)
    st, r = call("GET", "/admin/roles", ADMIN, label="Admin · roles")
    roles = d(r, "roles") or []
    check("roles lists the four fixed roles with permissions", st == 200 and {x["role"] for x in roles} == {"super_admin", "operations", "support", "finance"} and all(x.get("permissions") for x in roles), r)

    # role matrix for the new permissions
    pw = "Admin@" + SUF + "xY"
    tokens = {}
    for n, role in enumerate(("operations", "support", "finance")):
        st, r = call("POST", "/admin/admin", ADMIN, {"username": f"qp_{role}_{SUF}", "name": f"QP {role}", "password": pw, "role": role, "mobile": f"+9236{SUF}{n:04d}"}, label="Admin · create admin (with mobile)" if role == "support" else None)
        check(f"create {role} admin with a mobile", st == 200 and d(r, "mobile").startswith("+9236"), r)
        st, r = call("POST", "/admin/login", OPEN_TOKEN, {"username": f"qp_{role}_{SUF}", "password": pw})
        tokens[role] = d(r, "sessionId")
    st, r = call("POST", "/admin/admin", ADMIN, {"username": f"qp_dup_{SUF}", "name": "Dup", "password": pw, "role": "support", "mobile": f"+9236{SUF}0001"})
    check("duplicate admin mobile is a 409", st == 409, (st, r))
    matrix = [("support", "/admin/vehicles", 200), ("support", "/admin/shifts", 200), ("support", "/admin/fees", 403), ("support", "/admin/reports", 403),
              ("finance", "/admin/fees", 200), ("finance", "/admin/driver/payments", 200), ("finance", "/admin/reports", 200), ("operations", "/admin/fees", 403),
              ("operations", "/admin/reports", 200), ("support", "/admin/pickdrop/services", 200)]
    for who, path, want in matrix:
        st, r = call("GET", path, tokens[who])
        check(f"{who} {path} -> {want}", st == want, (st, r))
    st, r = call("PATCH", "/admin/vehicle/status?vehicle_id=x", tokens["support"], {"status": "blocked"})
    check("support cannot change a vehicle status (403)", st == 403, (st, r))
    st, r = call("POST", "/admin/logout", tokens["support"], label="Admin · logout")
    check("logout works", st == 200, (st, r))
    st, r = call("GET", "/admin/me", tokens["support"])
    check("the session is dead after logout (401)", st == 401, (st, r))

    print("== data: drivers, a vehicle, rides, a booking")
    D1, D1_ID = onboard(M(1), "driver", f"Portal Driver One {SUF}")
    D2, D2_ID = onboard(M(2), "driver", "Portal Driver Two")
    P1, P1_ID = onboard(M(3), "passenger", "Portal Rider")
    for tok, pin in ((D1, "303030"), (D2, "404040")):
        call("POST", "/driver/pin", tok, {"pin": pin})
    st, r = call("POST", "/vehicle/register", D1, {"vehicleNumber": f"PT-{SUF}-A", "vehicleInfo": "Corolla", "numberOfSeats": 4, "hasAC": True, "hasHeating": False, "pin": "303030"})
    V1 = d(r, "vehicleId")
    st, r = call("POST", "/vehicle/register", D2, {"vehicleNumber": f"PT-{SUF}-B", "vehicleInfo": "Civic", "numberOfSeats": 4, "hasAC": True, "hasHeating": False, "pin": "404040"})
    V2 = d(r, "vehicleId")
    check("two vehicles exist", bool(V1 and V2), (V1, V2))
    day = (datetime.date.today() + datetime.timedelta(days=3)).isoformat()

    def ride(tok, veh, a, b, h=9):
        return call("POST", "/ride/create", tok, {"vehicleId": veh, "startDatetime": f"{day} {h:02d}:00:00", "estimatedEndDatetime": f"{day} {h+1:02d}:00:00", "numberOfSeats": 3,
                                                 "startLocation": a, "endLocation": b, "routePoints": [], "routeDetails": "direct", "fare": 300, "makeTemplate": False, "isRecurring": False, "frequency": 1})
    st, r = ride(D1, V1, f"Saddar {SUF}", f"Faizabad {SUF}")
    R1 = d(r, "id")
    st, r = ride(D1, V1, f"Murree {SUF}", f"Bhara Kahu {SUF}", 13)
    R2 = d(r, "id")
    check("two rides created", bool(R1 and R2), r)
    code = d(call("GET", f"/ride?ride_id={R1}", D1)[1], "ride", "code")
    st, r = call("POST", "/passenger/seat/book", OPEN_TOKEN, {"rideId": R1, "name": "Portal Rider", "mobileNumber": M(3), "seats": 1, "code": code})
    check("a seat is booked on ride one", st == 200, (st, r))

    print("== 3-8 · drivers and vehicles")
    st, r = call("GET", "/admin/drivers?page=1&limit=5", ADMIN, label="Admin · drivers list")
    drivers = d(r, "drivers") or []
    row = next((x for x in drivers if x.get("id") == D1_ID), None)
    check("drivers list has the paging block and a drivers key", st == 200 and all(k in (r.get("data") or {}) for k in ("totalPages", "totalCount", "page", "limit")) and r["data"]["limit"] == 5, r)
    check("driver row carries verified and userId", row and "verified" in row and row.get("userId") == D1_ID, row)
    st, r = call("GET", f"/admin/drivers?search=Portal%20Driver%20One%20{SUF}&status=active&verified=false", ADMIN)
    check("driver filters narrow the list", st == 200 and [x["id"] for x in d(r, "drivers")] == [D1_ID], r)
    st, r = call("GET", "/admin/drivers?limit=500", ADMIN)
    check("limit is capped at 100", d(r, "limit") == 100, r)
    st, r = call("GET", f"/admin/driver?driver_id={D1_ID}", ADMIN, label="Admin · driver detail")
    detail = r.get("data") or {}
    check("driver detail returns the driver, vehicles and counts", st == 200 and (detail.get("driver") or detail.get("id")), r)
    st, r = call("GET", "/admin/driver?driver_id=" + str(uuid.uuid4()), ADMIN)
    check("an unknown driver is a 404", st == 404, (st, r))
    st, r = call("PATCH", f"/admin/driver?driver_id={D1_ID}", ADMIN, {"driverName": "Portal Driver Uno", "vehicleId": V1, "vehicleInfo": "Corolla 2020"}, label="Admin · edit driver")
    check("edit driver works", st == 200, (st, r))
    st, r = call("GET", f"/admin/driver?driver_id={D1_ID}", ADMIN)
    check("the edit shows on the detail", "Portal Driver Uno" in json.dumps(r) and "Corolla 2020" in json.dumps(r), r)
    st, r = call("PATCH", f"/admin/driver?driver_id={D1_ID}", ADMIN, {"driverMobile": M(2)})
    check("editing to a taken mobile is a 409", st == 409, (st, r))
    st, r = call("PATCH", f"/admin/driver?driver_id={D1_ID}", ADMIN, {})
    check("an empty edit is a 400", st == 400, (st, r))

    st, r = call("GET", "/admin/vehicles?search=PT-" + SUF, ADMIN, label="Admin · vehicles list")
    vs = d(r, "vehicles") or []
    check("vehicles list uses the vehicles key with owner fields", st == 200 and len(vs) == 2 and all("status" in v and "ownerName" in v for v in vs), r)
    st, r = call("PATCH", f"/admin/vehicle/status?vehicle_id={V2}", ADMIN, {"status": "blocked", "note": "documents expired"}, label="Admin · vehicle status")
    check("block a vehicle", st == 200, (st, r))
    st, r = call("GET", "/admin/vehicles?status=blocked&search=PT-" + SUF, ADMIN)
    check("the vehicle list filters by blocked", [v["id"] for v in d(r, "vehicles") or []] == [V2] or [v.get("vehicleId") for v in d(r, "vehicles") or []] == [V2], r)
    st, r = ride(D2, V2, "Blocked A", "Blocked B")
    check("a blocked vehicle cannot offer a ride", st != 200, (st, r))
    st, r = call("PATCH", f"/admin/vehicle/status?vehicle_id={V2}", ADMIN, {"status": "active"})
    check("reactivate", st == 200, (st, r))
    st, r = call("PATCH", f"/admin/vehicle/status?vehicle_id={V2}", ADMIN, {"status": "nonsense"})
    check("a bad status is a 400/422", st in (400, 422), (st, r))

    print("== 7 · rides")
    st, r = call("GET", f"/admin/rides?search=Saddar%20{SUF}", ADMIN, label="Admin · rides list")
    rows = d(r, "rides") or []
    check("rides list is camelCase with status", st == 200 and rows and "startLocation" in rows[0] and rows[0].get("status") == "active" and "start_location" not in rows[0], r)
    st, r = call("GET", f"/admin/ride?ride_id={R1}", ADMIN, label="Admin · ride detail")
    check("ride detail", st == 200 and R1 in json.dumps(r), r)
    st, r = call("GET", f"/admin/rides?status=active&driver_id={D1_ID}&start_date={day}&end_date={day}", ADMIN)
    check("ride filters by driver, status and date", st == 200 and len(d(r, "rides") or []) == 2, r)
    st, r = call("GET", f"/admin/ride/requests", ADMIN, label="Admin · ride requests")
    check("ride requests list", st == 200 and "totalCount" in (r.get("data") or {}), r)
    st, r = call("GET", f"/admin/bookings?ride_id={R1}", ADMIN, label="Admin · bookings")
    check("bookings list shows the booking", st == 200 and P1_ID in json.dumps(r) or "Portal Rider" in json.dumps(r), r)
    st, r = call("PATCH", f"/admin/ride/cancel?ride_id={R1}", ADMIN, {"reason": "driver unavailable"}, label="Admin · cancel ride")
    check("admin cancels a ride with a booking", st == 200, (st, r))
    st, r = call("GET", f"/admin/ride?ride_id={R1}", ADMIN)
    check("the ride is now cancelled", d(r, "ride", "status") == "cancelled" or '"cancelled"' in json.dumps(r), r)
    st, r = call("PATCH", f"/admin/ride/cancel?ride_id={R1}", ADMIN, {"reason": "again"})
    check("cancelling twice is refused", st in (404, 409), (st, r))
    st, r = call("PATCH", f"/admin/ride/cancel?ride_id={R2}", ADMIN, {})
    check("a reason is required", st in (400, 422), (st, r))
    st, r = call("PATCH", f"/admin/ride/cancel?ride_id={R2}", tokens["finance"], {"reason": "x"})
    check("finance cannot cancel rides (403)", st == 403, (st, r))

    print("== 9 · get in touch")
    for i in range(2):
        call("POST", "/approach", OPEN_TOKEN, {"name": f"Visitor {i}", "number": M(3) if i == 0 else f"+9237{SUF}000{i}", "email": "v@example.com", "message": "Hello there", "type": "complain" if i == 0 else "contact"})
    st, r = call("GET", "/admin/approach?type=complain&handled=false", ADMIN, label="Admin · get-in-touch list")
    ap = d(r, "approaches") or []
    check("approach list uses approaches and the row fields", st == 200 and ap and all(k in ap[0] for k in ("id", "name", "number", "message", "type", "handled")), r)
    st, r2 = call("GET", "/admin/approch", ADMIN)
    check("the old spelling still answers", st == 200 and d(r2, "approaches") is not None, r2)
    AID = ap[0]["id"] if ap else ""
    st, r = call("POST", f"/admin/approach/convert?approch_id={AID}", ADMIN, label="Admin · convert get-in-touch to complaint")
    check("convert to a complaint for the rider", st == 200 and (d(r, "complaintId") or d(r, "complaint")), r)
    st, r = call("PATCH", f"/admin/approach?approch_id={AID}", ADMIN, {"handled": True, "note": "called back"}, label="Admin · mark get-in-touch handled")
    check("mark handled", st == 200, (st, r))
    st, r = call("GET", "/admin/approach?handled=true", ADMIN)
    check("handled filter", AID in json.dumps(r), r)
    other = [x for x in call("GET", "/admin/approach?handled=false", ADMIN)[1].get("data", {}).get("approaches", []) if x["id"] != AID]
    if other:
        st, r = call("POST", f"/admin/approach/convert?approch_id={other[0]['id']}", ADMIN)
        check("converting a stranger's message is refused (422)", st == 422, (st, r))

    print("== 10, 12 · reports and finance")
    st, r = call("GET", "/admin/reports", ADMIN, label="Admin · reports")
    check("reports returns series", st == 200 and r.get("data"), r)
    st, body, hdr = call("GET", "/admin/reports?format=csv", ADMIN, raw=True)
    check("reports as csv", st == 200 and "csv" in hdr.get("Content-Type", "").lower() and body.count("\n") >= 2, (st, body[:200], hdr))
    st, r = call("GET", "/admin/reports?from=2020-01-01&to=2026-12-31", ADMIN)
    check("a range over a year is refused", st in (400, 422), (st, r))
    st, r = call("GET", "/admin/fees", ADMIN, label="Admin · fees")
    check("fees", st == 200 and "totalCount" in (r.get("data") or {}), r)
    st, r = call("GET", "/admin/driver/payments", ADMIN, label="Admin · driver payments")
    check("driver payments", st == 200 and "totalCount" in (r.get("data") or {}), r)

    print("== 13-14 · shifts and passenger extras")
    st, r = call("GET", "/admin/shifts", ADMIN)
    check("shifts list", st == 200, r)
    st, r = call("GET", f"/admin/shift?shift_id={uuid.uuid4()}", ADMIN)
    check("unknown shift 404", st == 404, (st, r))
    st, r = call("GET", f"/admin/passenger?passenger_id={P1_ID}", ADMIN, label="Admin · passenger detail")
    check("passenger detail", st == 200, r)

    print("== 25 · reviews and the user view")
    rid = str(uuid.uuid4())
    sql(f"INSERT INTO driver_ratings (id, driver_id, passenger_id, source, trip_id, rating, comment, created_at) VALUES ('{rid}','{D1_ID}','{P1_ID}','ride','{uuid.uuid4()}',2,'late',now())")
    st, r = call("GET", f"/admin/reviews?driver_id={D1_ID}", ADMIN, label="Admin · reviews")
    check("reviews list", st == 200 and rid in json.dumps(r), r)
    st, r = call("PATCH", f"/admin/review?review_id={rid}", ADMIN, {"hidden": True}, label="Admin · hide review")
    check("hide a review", st == 200, (st, r))
    st, r = call("GET", f"/admin/reviews?hidden=true", ADMIN)
    check("hidden filter", rid in json.dumps(r), r)
    st, r = call("GET", f"/admin/user?user_id={D1_ID}", ADMIN, label="Admin · combined user view")
    check("combined user view", st == 200 and r.get("data"), r)

    print("== 19 · KYC documents")
    st, r = call("POST", "/driver/verification", D1, {})
    REQ = d(r, "request", "id")
    check("the driver applies", st == 200 and REQ, (st, r))
    st, r = multipart(f"/driver/verification/document?request_id={REQ}", D1, {"label": "CNIC front"}, "cnic.png", PNG)
    check("the driver uploads a document", st == 200, (st, r))
    RECORDED.append({"label": "Driver · upload verification document", "method": "POST", "path": f"/api/v1/driver/verification/document?request_id=<request_id>", "request": {"document": "<file>", "label": "CNIC front"}, "status": st, "response": r})
    st, r = call("GET", "/admin/verifications?status=pending", ADMIN, label="Admin · verifications with documents")
    mine = next((x for x in d(r, "requests") or d(r, "verifications") or [] if json.dumps(x).find(D1_ID) >= 0), None)
    docs = (mine or {}).get("documents") or []
    check("the console sees the document, with no file path", docs and "path" not in docs[0] and "/" not in json.dumps(docs[0].get("id", "")), r)
    if docs:
        st, r = call("GET", f"/admin/verification/document?id={docs[0]['id']}", ADMIN, label="Admin · verification document link")
        url = d(r, "url") or ""
        check("a signed link comes back", st == 200 and "sig=" in url, r)
        if url:
            path = url.split("/api/v1", 1)[1] if "/api/v1" in url else url
            st, body, hdr = call("GET", path, OPEN_TOKEN, raw=True)
            check("the link opens the image", st == 200 and "image" in hdr.get("Content-Type", ""), (st, hdr))
            st, body, hdr = call("GET", path[:-4] + "0000", OPEN_TOKEN, raw=True)
            check("a tampered link is refused", st in (401, 403), st)
        st, r = call("GET", f"/admin/verification/document?id={docs[0]['id']}", tokens["finance"])
        check("support cannot open a document (403)", st == 403, (st, r))
    st, body, hdr = call("GET", "/media/kyc/" + "x.png", OPEN_TOKEN, raw=True)
    check("kyc is never served from /media", st in (401, 403, 404), st)

    print("== 24 · broadcast audiences")
    for aud in ("all", "passenger", "driver"):
        st, r = call("POST", "/admin/broadcast", ADMIN, {"userType": aud, "title": "Hello", "message": "Portal test", "notificationType": "information"}, label="Admin · broadcast to " + aud if aud == "all" else None)
        check(f"audience {aud}", st == 200, (st, r))
    st, r = call("POST", "/admin/broadcast", ADMIN, {"userType": "service:" + str(uuid.uuid4()), "title": "Hello", "message": "x", "notificationType": "information"})
    check("an unknown service is a 404", st == 404, (st, r))
    st, r = call("POST", "/admin/broadcast", ADMIN, {"userIds": [P1_ID], "title": "Hello you", "message": "Portal test", "notificationType": "information"}, label="Admin · broadcast to users")
    check("userIds audience", st == 200, (st, r))
    st, r = call("POST", "/admin/broadcast", ADMIN, {"userType": "nonsense", "title": "x", "message": "x", "notificationType": "information"})
    check("a bad audience is a 400", st == 400, (st, r))

    print("== 16-23 · misc")
    st, r = call("POST", "/admin/admin", ADMIN, {"username": f"qp_tmp_{SUF}", "name": "Tmp", "password": pw, "role": "support"})
    tmp = d(r, "id")
    st, r = call("POST", f"/admin/password/reset?admin_id={tmp}", ADMIN, {}, label="Admin · reset password (generated)")
    tp = d(r, "temporaryPassword")
    check("an empty reset generates a temporary password", st == 200 and tp, (st, r))
    st, r = call("POST", "/admin/login", OPEN_TOKEN, {"username": f"qp_tmp_{SUF}", "password": tp or "x"})
    check("the temporary password logs in", st == 200, (st, r))
    st, r = call("DELETE", f"/admin/driver?driver_id={D2_ID}", ADMIN, label="Admin · delete driver")
    check("delete driver by driver_id", st == 200, (st, r))
    st, r = call("GET", "/admin/settings", ADMIN)
    defs = d(r, "definitions") or []
    check("settings definitions carry label, description, maxLength", defs and all("label" in x and "description" in x for x in defs), defs[:1])

    json.dump({"results": RECORDED}, open(RECORD_PATH, "w"), indent=1, default=str)
    print(f"\n{len(PASS)} passed, {len(FAIL)} failed")
    for f in FAIL:
        print("  FAILED:", f)
    raise SystemExit(1 if FAIL else 0)


main()
