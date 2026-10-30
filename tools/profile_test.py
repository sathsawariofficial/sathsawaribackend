#!/usr/bin/env python3
"""End to end tests for profile pictures, vehicle pictures, editing a ride before it
starts, and editing basic info including a mobile number change confirmed by otp.

Run it against a scratch server, it creates accounts, vehicles and rides. The server's
media folder is read from MEDIA_DIR to prove files are really written and removed.
"""
import json
import os
import struct
import sys
import time
import urllib.error
import urllib.request
import uuid
import zlib
from datetime import datetime, timedelta, timezone

BASE = os.environ.get("SATH_BASE", "http://localhost:5000")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
MEDIA_DIR = os.environ.get("MEDIA_DIR", "")
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", str(int(time.time()) % 100000))
PKT = timezone(timedelta(hours=5))

PASS, FAIL = [], []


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


RECORDED = []
RECORD_PATH = os.environ.get("PROFILE_RECORD", os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".sath", "profile_responses.json"))


def record(label, method, path, request, status, response):
    if label:
        RECORDED.append({"label": label, "method": method, "path": "/api/v1" + path, "headers": {},
                         "request": request, "status": status, "response": response})


def call(method, path, token, body=None, label=None):
    data = json.dumps(body).encode() if body is not None else None
    status, resp = _send(method, path, token, data, "application/json" if data else None)
    record(label, method, path, scrub(body), status, resp)
    return status, resp


def scrub(body):
    """Passwords and pins never go into the recording the Postman examples are built from."""
    if isinstance(body, dict):
        return {k: ("<secret>" if ("assword" in k or k == "pin") else scrub(v)) for k, v in body.items()}
    return body


def _send(method, path, token, data, content_type):
    req = urllib.request.Request(API + path, data=data, method=method)
    req.add_header("Authorization", "Bearer " + token)
    if content_type:
        req.add_header("Content-Type", content_type)
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.status, json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw or b"{}")
        except Exception:
            return e.code, {"raw": raw.decode(errors="replace")}


def multipart(method, path, token, fields, files, label=None):
    """files: {field: (filename, bytes)}"""
    status, resp = _multipart(method, path, token, fields, files)
    record(label, method, path, scrub(dict(fields, **{k: f"<{name}>" for k, (name, _) in files.items()})), status, resp)
    return status, resp


def _multipart(method, path, token, fields, files):
    boundary = uuid.uuid4().hex
    parts = []
    for k, v in fields.items():
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{v}\r\n'.encode())
    for k, (name, content) in files.items():
        parts.append((f'--{boundary}\r\nContent-Disposition: form-data; name="{k}"; filename="{name}"\r\n'
                      f'Content-Type: application/octet-stream\r\n\r\n').encode() + content + b"\r\n")
    parts.append(f"--{boundary}--\r\n".encode())
    return _send(method, path, token, b"".join(parts), f"multipart/form-data; boundary={boundary}")


def fetch(url):
    """GET a stored picture from this server, whatever host the url names."""
    path = "/media/" + url.split("/media/", 1)[1]
    try:
        with urllib.request.urlopen(BASE + path, timeout=20) as r:
            return r.status, r.headers.get("Content-Type"), r.headers.get("Cache-Control"), r.read()
    except urllib.error.HTTPError as e:
        return e.code, None, None, b""


def png(width=4, height=4, color=(200, 30, 30)):
    raw = b"".join(b"\x00" + bytes(color) * width for _ in range(height))

    def chunk(kind, content):
        body = kind + content
        return struct.pack(">I", len(content)) + body + struct.pack(">I", zlib.crc32(body) & 0xFFFFFFFF)

    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))


def onboard(mobile, role, name):
    st, r = call("POST", f"/user/register/{role}", OPEN_TOKEN,
                 {"deviceId": "qa", "mobile": mobile, "name": name, "gender": "female", "password": PW})
    call("POST", "/otp/verify", OPEN_TOKEN,
         {"mobile": mobile, "otp": d(r, "tempOTP"), "operation": "ACTIVATE_ROLE_" + role.upper()})
    st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": mobile, "password": PW})
    return d(r, "sessionId"), d(r, "user", "id")


def M(n):
    return f"+9234{SUF.zfill(5)}{n:04d}"


def media_files(kind):
    folder = os.path.join(MEDIA_DIR, kind)
    return set(os.listdir(folder)) if MEDIA_DIR and os.path.isdir(folder) else set()


def stamp(minutes):
    return (datetime.now(PKT) + timedelta(minutes=minutes)).strftime("%Y-%m-%d %H:%M:%S")


def new_ride(token, vehicle, start_min, length_min=60, **extra):
    body = {"vehicleId": vehicle, "startDatetime": stamp(start_min), "estimatedEndDatetime": stamp(start_min + length_min),
            "numberOfSeats": 3, "startLocation": f"Pic Start {SUF}", "endLocation": f"Pic End {SUF}",
            "routePoints": [], "routeDetails": "direct", "fare": 300, "makeTemplate": False,
            "isRecurring": False, "frequency": 1}
    body.update(extra)
    return call("POST", "/ride/create", token, body)


def main():
    print("== profile picture")
    pax, pax_id = onboard(M(1), "passenger", "Pic Rider")
    st, r = call("GET", "/user/info", pax)
    check("no picture to start with", st == 200 and d(r, "user", "profilePicture") == "", r)

    good = png()
    st, r = multipart("POST", "/user/picture", pax, {}, {"picture": ("me.png", good)}, label="Profile · upload a picture")
    url = d(r, "profilePicture")
    check("upload a picture", st == 200 and url and url.endswith(".png") and "/media/profiles/" in url, (st, r))
    st, ctype, cache, body = fetch(url)
    check("the picture is served as stored", st == 200 and ctype == "image/png" and body == good and "immutable" in (cache or ""), (st, ctype, cache))
    st, r = call("GET", "/user/info", pax, label="Profile · info carries the picture")
    check("info carries the address", d(r, "user", "profilePicture") == url, r)

    files_before = media_files("profiles")
    st, r = multipart("POST", "/user/picture", pax, {}, {"picture": ("new.png", png(color=(10, 200, 10)))})
    url2 = d(r, "profilePicture")
    check("replace the picture", st == 200 and url2 and url2 != url, (st, r))
    check("the old file is gone", fetch(url)[0] == 404)
    check("only the new file remains", MEDIA_DIR == "" or len(media_files("profiles")) == len(files_before), media_files("profiles"))

    st, r = multipart("POST", "/user/picture", pax, {}, {"picture": ("evil.png", b"<html><script>alert(1)</script></html>")},
                   label="Profile · a non image is refused")
    check("a non image is refused whatever it is called", st == 400, (st, r))
    st, r = multipart("POST", "/user/picture", pax, {}, {"picture": ("a.png", b"\x89PNG\r\n\x1a\nbroken")})
    check("a truncated png is refused", st == 400, (st, r))
    st, r = multipart("POST", "/user/picture", pax, {}, {"picture": ("a.gif", b"GIF89a" + b"\x00" * 40)})
    check("a gif is refused", st == 400, (st, r))
    st, r = multipart("POST", "/user/picture", pax, {}, {"picture": ("big.png", good + b"\x00" * (5 * 1024 * 1024 + 10))})
    check("over 5 MB is refused", st == 400, (st, str(r)[:100]))
    st, r = multipart("POST", "/user/picture", pax, {}, {})
    check("no file is refused", st == 400, (st, r))
    st, r = call("GET", "/user/info", pax)
    check("refusals leave the picture alone", d(r, "user", "profilePicture") == url2, r)
    st, r = multipart("POST", "/user/picture", OPEN_TOKEN, {}, {"picture": ("me.png", good)})
    check("an open token cannot upload", st == 401, (st, r))

    st, r = call("DELETE", "/user/picture", pax, label="Profile · remove the picture")
    check("remove the picture", st == 200, r)
    check("and its file", fetch(url2)[0] == 404)
    st, r = call("GET", "/user/info", pax)
    check("info is empty again", d(r, "user", "profilePicture") == "", r)

    print("== vehicle picture")
    drv, drv_id = onboard(M(2), "driver", "Pic Driver")
    st, r = call("POST", "/driver/pin", drv, {"pin": "303030"})
    car = {"vehicleNumber": f"PIC{SUF}1", "vehicleInfo": "White Corolla", "numberOfSeats": "4", "hasAC": "true",
           "hasHeating": "false", "pin": "303030"}
    st, r = multipart("POST", "/vehicle/register", drv, car, {"picture": ("car.png", good)}, label="Vehicle · register with a picture")
    vid, vurl = d(r, "vehicleId"), d(r, "picture")
    check("register a car with its picture", st == 200 and vid and vurl and "/media/vehicles/" in vurl, (st, r))
    check("the car's picture is served", fetch(vurl)[0] == 200 and fetch(vurl)[3] == good)
    st, r = call("GET", "/vehicle/", drv, label="Vehicle · list carries the picture")
    mine = [v for v in (d(r, "vehicles") or []) if v["id"] == vid]
    check("the vehicle list carries it, with the flags from the form",
          mine and mine[0]["picture"] == vurl and mine[0]["hasAC"] is True and mine[0]["numberOfSeats"] == 4, r)

    bad = dict(car, vehicleNumber=f"PIC{SUF}2")
    before = media_files("vehicles")
    st, r = multipart("POST", "/vehicle/register", drv, bad, {"picture": ("car.png", b"not a picture")})
    check("a fake picture refuses the registration", st == 400, (st, r))
    st, r = call("POST", "/vehicle/register", drv, {"vehicleNumber": f"PIC{SUF}2", "vehicleInfo": "Grey Civic",
                                                      "numberOfSeats": 4, "hasAC": True, "hasHeating": False, "pin": "303030"})
    vid2 = d(r, "vehicleId")
    check("and does not use up the plate; JSON without a picture still works", st == 200 and vid2 and d(r, "picture") == "", (st, r))
    st, r = multipart("POST", "/vehicle/register", drv, dict(car, pin="111111", vehicleNumber=f"PIC{SUF}3"), {"picture": ("car.png", good)})
    check("a wrong pin refuses the registration", st == 400, (st, r))
    check("and leaves no stray file", media_files("vehicles") == before | {vurl.rsplit("/", 1)[1]}, media_files("vehicles"))
    st, r = multipart("POST", "/vehicle/register", drv, dict(car, vehicleNumber=f"PIC{SUF}1"), {"picture": ("car.png", good)})
    check("a taken plate refuses it too, with no stray file", st == 400 and media_files("vehicles") == before | {vurl.rsplit("/", 1)[1]}, (st, r))

    st, r = multipart("POST", f"/vehicle/picture?vehicle_id={vid2}", drv, {"pin": "303030"}, {"picture": ("c.png", png(color=(1, 2, 3)))})
    vurl2 = d(r, "picture")
    check("add a picture to a car that had none", st == 200 and vurl2, (st, r))
    st, r = multipart("POST", f"/vehicle/picture?vehicle_id={vid2}", drv, {"pin": "303030"}, {"picture": ("c.png", png(color=(9, 9, 9)))},
                       label="Vehicle · replace the picture")
    vurl3 = d(r, "picture")
    check("replace it", st == 200 and vurl3 and vurl3 != vurl2 and fetch(vurl2)[0] == 404 and fetch(vurl3)[0] == 200, (st, r))
    st, r = multipart("POST", f"/vehicle/picture?vehicle_id={vid2}", drv, {"pin": "000000"}, {"picture": ("c.png", good)},
                       label="Vehicle · picture with a wrong pin is refused")
    check("wrong pin is refused", st == 400, (st, r))
    st, r = multipart("POST", f"/vehicle/picture?vehicle_id={vid2}", drv, {"pin": "303030"}, {"picture": ("c.png", b"nope")})
    check("a fake picture is refused and the old stays", st == 400 and fetch(vurl3)[0] == 200, (st, r))
    st, r = multipart("POST", "/vehicle/picture?vehicle_id=nothere", drv, {"pin": "303030"}, {"picture": ("c.png", good)})
    check("an unknown vehicle is refused", st == 400, (st, r))
    other, _ = onboard(M(3), "driver", "Other Driver")
    call("POST", "/driver/pin", other, {"pin": "404040"})
    st, r = multipart("POST", f"/vehicle/picture?vehicle_id={vid2}", other, {"pin": "404040"}, {"picture": ("c.png", good)})
    check("another driver cannot change it", st == 400 and fetch(vurl3)[0] == 200, (st, r))
    st, r = multipart("POST", f"/vehicle/picture?vehicle_id={vid2}", pax, {"pin": "303030"}, {"picture": ("c.png", good)})
    check("a passenger cannot", st in (401, 403), (st, r))

    print("== editing a ride before it starts")
    st, r = new_ride(drv, vid, 180)
    ride = d(r, "id") or d(r, "rideId")
    check("create a ride three hours out", st == 200 and ride, (st, r))
    st, r = call("GET", f"/ride?ride_id={ride}", drv)
    code = d(r, "code") or d(r, "ride", "code") or ""
    st, r = call("POST", "/passenger/seat/book", OPEN_TOKEN,
                 {"rideId": ride, "name": "Pic Rider", "mobileNumber": M(1), "seats": 1, "code": code})
    check("the rider holds a seat", st == 200, (st, r))

    new_start, new_end = stamp(240), stamp(310)
    st, r = call("PATCH", f"/driver/ride/update?ride_id={ride}", drv,
                 {"startDatetime": new_start, "estimatedEndDatetime": new_end}, label="Ride · move the time")
    check("move the ride's time", st == 200, (st, r))
    st, r = call("GET", f"/ride?ride_id={ride}", drv)
    shown = json.dumps(r)
    check("the ride shows the new time", new_start in shown and new_end in shown, shown[:300])

    st, r = call("PATCH", f"/driver/ride/update?ride_id={ride}", drv,
                 {"startLocation": f"New Start {SUF}", "endLocation": f"New End {SUF}", "routePoints": ["Midway A", "Midway B"],
                  "routeDetails": "via the motorway"}, label="Ride · change the places and route")
    check("change the places and route", st == 200, (st, r))
    st, r = call("GET", f"/ride?ride_id={ride}", drv)
    shown = json.dumps(r)
    check("the ride shows them", f"New Start {SUF}" in shown and "Midway B" in shown and "via the motorway" in shown, shown[:300])

    got = False
    for _ in range(20):
        st, r = call("GET", "/user/notifications?page=1", pax)
        got = any(n.get("title") == "Your ride was changed" and (n.get("data") or {}).get("rideId") == ride
                  for n in (d(r, "notifications") or []))
        if got:
            break
        time.sleep(1)
    check("the rider with an account was told", got, r)

    refuse = [
        ("same place both ends", {"startLocation": "Same Place", "endLocation": "same place"}),
        ("end before start", {"startDatetime": stamp(300), "estimatedEndDatetime": stamp(250)}),
        ("a start in the past", {"startDatetime": stamp(-60), "estimatedEndDatetime": stamp(60)}),
        ("a start too far out", {"startDatetime": stamp(60 * 24 * 40), "estimatedEndDatetime": stamp(60 * 24 * 40 + 60)}),
        ("a malformed date", {"startDatetime": "tomorrow"}),
        ("markup in a place", {"startLocation": "<b>x</b>"}),
        ("too many route points", {"routePoints": [f"P{i}" for i in range(60)]}),
        ("an empty place", {"endLocation": ""}),
    ]
    for name, body in refuse:
        st, r = call("PATCH", f"/driver/ride/update?ride_id={ride}", drv, body,
                     label="Ride · refused, " + name if name in ("same place both ends", "a start in the past") else None)
        check("refused: " + name, st == 400, (st, r))
    st, r = call("PATCH", f"/driver/ride/update?ride_id={ride}", other, {"startLocation": "Hijack Place"})
    check("another driver cannot edit it", st == 400, (st, r))

    st, r = new_ride(drv, vid, 200)
    check("a second ride at the same time on the same car is refused", st == 400, (st, r))
    st, r = new_ride(drv, vid, 600)
    ride2 = d(r, "id") or d(r, "rideId")
    check("a ride later in the day", st == 200 and ride2, (st, r))
    st, r = call("PATCH", f"/driver/ride/update?ride_id={ride2}", drv, {"startDatetime": stamp(250), "estimatedEndDatetime": stamp(290)},
                 label="Ride · moving onto another ride is a clash")
    check("moving it onto the first ride's time is refused as a clash", st == 400 and "ride" in json.dumps(r).lower(), (st, r))
    st, r = call("PATCH", f"/driver/ride/update?ride_id={ride2}", drv, {"startDatetime": stamp(720), "estimatedEndDatetime": stamp(780)})
    check("moving it somewhere free is fine", st == 200, (st, r))

    st, r = call("PATCH", f"/driver/ride/update?ride_id={ride2}", drv, {"numberOfSeats": 2})
    check("seats alone still work as before", st == 200, (st, r))

    veh3 = d(call("POST", "/vehicle/register", drv, {"vehicleNumber": f"PIC{SUF}4", "vehicleInfo": "Blue Van",
                                                      "numberOfSeats": 4, "hasAC": True, "hasHeating": False, "pin": "303030"})[1], "vehicleId")
    st, r = new_ride(drv, veh3, 20)
    soon = d(r, "id") or d(r, "rideId")
    check("a ride starting in 20 minutes exists", st == 200 and soon, (st, r))
    st, r = call("PATCH", f"/driver/ride/update?ride_id={soon}", drv, {"startLocation": "Too Late Place"}, label="Ride · inside 30 minutes it cannot be changed")
    check("inside 30 minutes it can no longer be changed", st == 400 and "30 minutes" in json.dumps(r), (st, r))
    st, r = call("PATCH", f"/driver/ride/update?ride_id={soon}", drv, {"numberOfSeats": 2})
    check("though its seats still can", st == 200, (st, r))
    veh4 = d(call("POST", "/vehicle/register", other, {"vehicleNumber": f"PIC{SUF}5", "vehicleInfo": "Red Van",
                                                        "numberOfSeats": 4, "hasAC": True, "hasHeating": False, "pin": "404040"})[1], "vehicleId")
    st, r = new_ride(other, veh4, 45)
    edge = d(r, "id") or d(r, "rideId")
    check("a ride starting in 45 minutes exists", st == 200 and edge, (st, r))
    st, r = call("PATCH", f"/driver/ride/update?ride_id={edge}", other, {"startLocation": "Edge Place"})
    check("45 minutes out is still allowed", st == 200, (st, r))

    print("== basic info")
    st, r = call("PATCH", "/user/info", pax, {"name": "  Renamed   Rider  ", "gender": "male"}, label="Profile · change name and gender")
    check("change name and gender", st == 200 and d(r, "user", "name") == "Renamed Rider" and d(r, "user", "gender") == "male", (st, r))
    st, r = call("PATCH", "/user/info", pax, {"name": "Only Name"})
    check("only what is sent changes", st == 200 and d(r, "user", "gender") == "male" and d(r, "user", "name") == "Only Name", (st, r))
    for name, body in [("nothing to change", {}), ("an empty name", {"name": "   "}), ("markup", {"name": "<b>x</b>"}),
                       ("a bad gender", {"gender": "robot"}), ("a name too long", {"name": "x" * 200})]:
        st, r = call("PATCH", "/user/info", pax, body, label="Profile · refused, a bad gender" if name == "a bad gender" else None)
        check("refused: " + name, st == 400, (st, r))
    st, r = call("PATCH", "/user/info", pax, {"name": "Sneaky", "mobile": "+923009999999", "status": "inactive"})
    st2, r2 = call("GET", "/user/info", pax)
    check("mobile and status cannot be slipped into an edit", d(r2, "user", "mobile") == M(1) and d(r2, "user", "status") == "active", r2)

    print("== changing the mobile number")
    new = M(9)
    st, r = call("POST", "/user/mobile", pax, {"newMobileNumber": new, "password": "wrong"}, label="Mobile · wrong password is refused")
    check("wrong password is refused", st == 400, (st, r))
    st, r = call("POST", "/user/mobile", pax, {"newMobileNumber": M(1), "password": PW})
    check("the same number is refused", st == 400, (st, r))
    st, r = call("POST", "/user/mobile", pax, {"newMobileNumber": M(2), "password": PW}, label="Mobile · a taken number is refused")
    check("a number that has an account is refused", st == 400, (st, r))
    st, r = call("POST", "/user/mobile", pax, {"newMobileNumber": "+14155550123", "password": PW})
    check("a non Pakistani number is refused", st == 400, (st, r))
    st, r = call("POST", "/user/mobile", pax, {"newMobileNumber": "123", "password": PW})
    check("a malformed number is refused", st == 400, (st, r))
    st, r = call("POST", "/user/mobile", OPEN_TOKEN, {"newMobileNumber": new, "password": PW})
    check("an open token cannot", st == 401, (st, r))

    st, r = call("POST", "/user/mobile", pax, {"newMobileNumber": new, "password": PW}, label="Mobile · ask for the change")
    otp = d(r, "tempOTP")
    check("a code is sent to the new number", st == 200 and otp, (st, r))
    st, r = call("GET", "/user/info", pax)
    check("nothing changes before the code comes back", d(r, "user", "mobile") == M(1), r)

    wrong = "000000" if otp != "000000" else "111111"
    st, r = call("POST", "/otp/verify", OPEN_TOKEN, {"mobile": new, "otp": wrong, "operation": "UPDATE_MOBILE"}, label="Mobile · a wrong code is refused")
    check("a wrong code does not move the account", st == 400, (st, r))
    st, r = call("POST", "/user/mobile", pax, {"newMobileNumber": new, "password": PW})
    otp = d(r, "tempOTP")
    check("asking again sends a fresh code", st == 200 and otp, (st, r))
    st, r = call("POST", "/otp/verify", OPEN_TOKEN, {"mobile": new, "otp": otp, "operation": "UPDATE_MOBILE"}, label="Mobile · confirm with the code")
    check("the right code moves the account", st == 200, (st, r))
    st, r = call("POST", "/otp/verify", OPEN_TOKEN, {"mobile": new, "otp": otp, "operation": "UPDATE_MOBILE"})
    check("a code works once", st == 400, (st, r))

    st, r = call("GET", "/user/info", pax)
    check("info shows the new number and the same account", d(r, "user", "mobile") == new and d(r, "user", "id") == pax_id, r)
    st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": new, "password": PW})
    check("they sign in with the new number", st == 200 and d(r, "sessionId"), (st, r))
    st, r = call("POST", "/user/login", OPEN_TOKEN, {"deviceId": "qa", "mobile": M(1), "password": PW})
    check("and no longer with the old one", st != 200, (st, r))

    # a number taken between the request and the code
    racer, _ = onboard(M(4), "passenger", "Racer")
    taker = M(10)
    st, r = call("POST", "/user/mobile", racer, {"newMobileNumber": taker, "password": PW})
    racer_otp = d(r, "tempOTP")
    onboard(taker, "passenger", "Number Taker")
    st, r = call("POST", "/otp/verify", OPEN_TOKEN, {"mobile": taker, "otp": racer_otp, "operation": "UPDATE_MOBILE"})
    st2, r2 = call("GET", "/user/info", racer)
    check("a number registered meanwhile is not taken over", d(r2, "user", "mobile") == M(4), (st, r, r2))

    os.makedirs(os.path.dirname(os.path.abspath(RECORD_PATH)), exist_ok=True)
    with open(RECORD_PATH, "w") as f:
        json.dump({"results": RECORDED}, f, indent=1)

    print(f"\n{len(PASS)} passed, {len(FAIL)} failed")
    for name in FAIL:
        print("  FAILED: " + name)
    sys.exit(1 if FAIL else 0)


if __name__ == "__main__":
    main()
