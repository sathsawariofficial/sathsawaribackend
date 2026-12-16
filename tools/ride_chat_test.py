#!/usr/bin/env python3
"""End to end tests for the chat of a carpool ride.

A ride's chat is its driver and whoever holds a seat on it. It opens once somebody has
booked, is read and written through the same /chat/messages, /chat/message and /chat/read
calls as a group and arrives on the same /ws/chat socket, and ends with the ride: when
the worker closes the ride or the driver cancels it, the conversation moves to the
del_chat_* tables and the live ones forget it.

Needs a running server on a development database. Records responses into
.sath/ride_chat_responses.json for the postman collection.
"""
import json
import os
import subprocess
import time
import urllib.error
import urllib.request
from datetime import datetime, timedelta, timezone

import importlib.util

HERE = os.path.dirname(os.path.abspath(__file__))
BASE = os.environ.get("SATH_BASE", "http://localhost:5000")
API = BASE + "/api/v1"
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
DB = os.environ.get("QA_DB", "rideshare")
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", str(int(time.time()) % 10000).zfill(4))
ROOT = os.path.dirname(HERE)

PASS, FAIL, RECORD = [], [], []


def call(method, path, token, body=None, headers=None, label=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(API + path, data=data, method=method)
    req.add_header("Authorization", "Bearer " + token)
    for key, value in (headers or {}).items():
        req.add_header(key, value)
    if data:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=20) as r:
            status, resp = r.status, json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            status, resp = e.code, json.loads(raw or b"{}")
        except Exception:
            status, resp = e.code, {"raw": raw.decode(errors="replace")}
    if label:
        RECORD.append({"label": label, "method": method, "path": "/api/v1" + path,
                       "body": body, "status": status, "response": resp})
    return status, resp


def sql(q):
    out = subprocess.run(["psql", "-h", "localhost", "-U", "postgres", "-d", DB, "-tAc", q],
                         capture_output=True, text=True, env={**os.environ, "PGPASSWORD": os.environ.get("PGPASSWORD", "postgres")})
    return "ERR:" + out.stderr.strip() if out.returncode != 0 else out.stdout.strip()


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


def section(t):
    print("\n" + "=" * 78 + "\n" + t + "\n" + "=" * 78)


def M(n):
    return f"+9235{SUF}{n:04d}"


# the websocket client is the one chat_test.py already carries, read without running it
def load_socket():
    source = open(os.path.join(HERE, "chat_test.py")).read()
    start = source.index("class Socket:")
    end = source.index("def sql(q):")
    namespace = {}
    exec("import base64, json, os, socket, struct\nWS_HOST = os.environ.get('QA_WS_HOST', 'localhost')\n"
         "WS_PORT = int(os.environ.get('QA_WS_PORT', '5001'))\n" + source[start:end], namespace)
    return namespace["Socket"], namespace["connect"]


Socket, connect = load_socket()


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


PKT = timezone(timedelta(hours=5))
DAY = (datetime.now(PKT) + timedelta(days=3)).strftime("%Y-%m-%d")


def make_ride(token, vehicle, hour, label):
    st, r = call("POST", "/ride/create", token, {
        "startDatetime": f"{DAY} {hour}:00:00", "estimatedEndDatetime": f"{DAY} {hour}:50:00",
        "numberOfSeats": 3, "startLocation": f"Start {label}", "endLocation": f"End {label}",
        "routePoints": [], "fare": 100, "routeDetails": "direct", "vehicleId": vehicle,
        "makeTemplate": False, "isRecurring": False, "frequency": 1, "period": 1, "daysOfWeek": [1]})
    ride_id = d(r, "id")
    st, r = call("GET", f"/ride?ride_id={ride_id}", token)
    return ride_id, d(r, "ride", "code")


def book(ride_id, code, mobile, name):
    return call("POST", "/passenger/seat/book", OPEN_TOKEN,
                {"rideId": ride_id, "name": name, "mobileNumber": mobile, "seats": 1, "code": code})


def kinds(frames):
    return [f.get("type") for f in frames]


# =============================================================================
section("setup · a driver, two riders, an outsider and another driver")
# =============================================================================
DRV, DRV_ID, VAN = driver_with_vehicle(1, "Ride Driver", f"RC-{SUF}-1", 4)
OTHER, OTHER_ID, _ = driver_with_vehicle(2, "Other Driver", f"RC-{SUF}-2", 4)
R1, R1_ID = onboard(M(4), "passenger", "Rider One")
R2, R2_ID = onboard(M(5), "passenger", "Rider Two")
OUT, OUT_ID = onboard(M(6), "passenger", "Outsider")
RIDE, CODE = make_ride(DRV, VAN, "10", "A")
check("setup made a ride with a booking code", bool(RIDE) and bool(CODE), (RIDE, CODE))

# =============================================================================
section("before anybody books · there is nobody to talk to")
# =============================================================================
st, r = call("GET", f"/chat/ride?ride_id={RIDE}", DRV, label="Ride chat before any booking (refused)")
check("the driver cannot open the chat of a ride nobody booked", st == 400, (st, r))
st, r = call("GET", "/chat/rides", DRV, label="List ride chats (none yet)")
check("the driver's list of ride chats is empty", st == 200 and d(r, "groups") == [], (st, r))

# =============================================================================
section("booking · the chat opens for the driver and the riders")
# =============================================================================
st, r = book(RIDE, CODE, M(4), "Rider One")
check("rider one books a seat", st == 200, (st, r))
st, r = book(RIDE, CODE, M(5), "Rider Two")
check("rider two books a seat", st == 200, (st, r))

st, r = call("GET", f"/chat/ride?ride_id={RIDE}", DRV, label="Open the chat of a ride (driver)")
GROUP = d(r, "group", "id")
check("the driver opens the chat", st == 200 and bool(GROUP), (st, r))
check("it is the chat of a ride, owned by the driver",
      d(r, "group", "kind") == "ride" and d(r, "group", "rideId") == RIDE and d(r, "group", "ownerId") == DRV_ID
      and d(r, "group", "myStatus") == "owner", d(r, "group"))
check("it is named after the route", d(r, "group", "name") == "start a → end a", d(r, "group", "name"))
members = d(r, "members") or []
check("it holds the driver and both riders, driver first",
      [m["name"] for m in members] == ["Ride Driver", "Rider One", "Rider Two"], members)
check("the driver sees the riders' numbers", all(m.get("mobile") for m in members[1:]), members)

st, r = call("GET", f"/chat/ride?ride_id={RIDE}", R1, label="Open the chat of a ride (rider)")
check("a rider opens the same chat", st == 200 and d(r, "group", "id") == GROUP and d(r, "group", "myStatus") == "approved", (st, r))
check("a rider is not shown anybody's number", not any(m.get("mobile") for m in (d(r, "members") or [])), d(r, "members"))

st, r = call("GET", f"/chat/ride?ride_id={RIDE}", OUT, label="Open the chat of a ride (outsider, refused)")
check("somebody with no seat cannot open it", st == 400, (st, r))
st, r = call("GET", f"/chat/ride?ride_id={RIDE}", OTHER, label="Open the chat of a ride (another driver, refused)")
check("another driver cannot open it", st == 400, (st, r))
st, r = call("GET", f"/chat/group?group_id={GROUP}", OUT)
check("the group id does not give an outsider the chat either", st == 400, (st, r))

st, r = call("GET", "/chat/rides", R2, label="List ride chats")
check("a rider's list shows the chat", st == 200 and [g["id"] for g in d(r, "groups")] == [GROUP], (st, r))
st, r = call("GET", "/chat/rides", OUT)
check("an outsider's list is empty", st == 200 and d(r, "groups") == [], (st, r))
st, r = call("GET", "/chat/groups", R1)
check("ride chats do not turn up among a service's groups", st == 200 and not any(g["id"] == GROUP for g in d(r, "groups") or []), (st, r))

# =============================================================================
section("talking · live on the socket, and nothing for outsiders")
# =============================================================================
ws_d, ready = connect(DRV)
ws_1, _ = connect(R1)
ws_2, _ = connect(R2)
ws_o, _ = connect(OUT)
for ws in (ws_d, ws_1, ws_2, ws_o):
    ws.drain(0.5)

st, r = call("POST", "/chat/message", R1, {"groupId": GROUP, "text": "Good morning, where do we meet?", "clientMessageId": "c1"},
             label="Send a message to a ride chat")
check("a rider writes", st == 200, (st, r))
FIRST = d(r, "id")
got = {n: kinds(ws.drain(1.5)) for n, ws in (("driver", ws_d), ("r2", ws_2), ("outsider", ws_o))}
check("the driver and the other rider hear it live", "chat.message.new" in got["driver"] and "chat.message.new" in got["r2"], got)
check("the outsider hears nothing", got["outsider"] == [], got)

st, r = call("POST", "/chat/message", DRV, {"groupId": GROUP, "text": "At the gate, 09:50"})
check("the driver answers", st == 200, (st, r))
st, r = call("POST", "/chat/message", OUT, {"groupId": GROUP, "text": "let me in"})
check("an outsider cannot write", st == 400, (st, r))
st, r = call("GET", f"/chat/messages?group_id={GROUP}", OUT)
check("an outsider cannot read", st == 400, (st, r))
st, r = call("GET", f"/chat/messages?group_id={GROUP}", R2, label="Read a ride chat")
check("the other rider reads both messages", st == 200 and [m["text"] for m in d(r, "messages")] ==
      ["Good morning, where do we meet?", "At the gate, 09:50"], (st, r))

st, r = call("GET", "/chat/rides", R2)
mine = (d(r, "groups") or [{}])[0]
check("two unread for a rider who has read nothing", mine.get("unreadCount") == 2, mine)
st, r = call("POST", "/chat/read", R2, {"groupId": GROUP, "seq": 999999999})
check("the rider marks it read", st == 200, (st, r))
st, r = call("GET", "/chat/rides", R2)
check("nothing is unread after", (d(r, "groups") or [{}])[0].get("unreadCount") == 0, d(r, "groups"))

st, r = call("DELETE", f"/chat/message?message_id={FIRST}", R2)
check("a rider cannot delete somebody else's message", st == 400, (st, r))
st, r = call("DELETE", f"/chat/message?message_id={FIRST}", DRV, label="Driver deletes a rider's message (refused)")
check("nor can the driver", st == 400, (st, r))
st, r = call("DELETE", f"/chat/message?message_id={FIRST}", R1, label="Rider deletes their own message")
check("a rider can delete their own", st == 200, (st, r))

# =============================================================================
section("a ride's chat is not a service group")
# =============================================================================
for label, method, path, who, body in [
    ("rename", "PATCH", "/chat/group", DRV, {"groupId": GROUP, "name": "Mine"}),
    ("delete", "DELETE", f"/chat/group?group_id={GROUP}", DRV, None),
    ("add members", "POST", "/chat/group/members", DRV, {"groupId": GROUP, "userIds": [OUT_ID]}),
    ("post a poll", "POST", "/chat/poll", DRV, {"groupId": GROUP, "question": "Where?", "vehicleId": VAN,
                                               "options": [{"text": "A", "time": "08:00"}, {"text": "B", "time": "08:10"}]}),
    ("ask to join", "POST", "/chat/group/join", OUT, {"groupId": GROUP}),
    ("leave", "DELETE", f"/chat/group/leave?group_id={GROUP}", R1, None),
]:
    st, r = call(method, path, who, body)
    check(f"the driver or a rider cannot {label}", st == 400, (st, r))
st, r = call("GET", f"/chat/group?group_id={GROUP}", DRV)
check("the group is untouched by all that", d(r, "group", "name") == "start a → end a", d(r, "group"))

# =============================================================================
section("a sub account rides too · the seat the parent booked in its name")
# =============================================================================
PARENT, PARENT_ID = onboard(M(8), "passenger", "Chat Parent")
call("PUT", "/passenger/account-type", PARENT, {"accountType": "parent"})
st, r = call("POST", "/passenger/sub-account", PARENT, {"name": "Little One", "gender": "female"})
KID = d(r, "id") or d(r, "userId") or d(r, "subAccountId") or d(r, "account", "id") or d(r, "subAccount", "id")
st, r = call("POST", "/passenger/sub-account", PARENT, {"name": "Other Kid", "gender": "male"})
KID2 = d(r, "id") or d(r, "userId") or d(r, "subAccountId") or d(r, "account", "id") or d(r, "subAccount", "id")
AS_KID, AS_KID2 = {"X-Sub-Account": KID or ""}, {"X-Sub-Account": KID2 or ""}
check("the parent has two sub accounts", bool(KID) and bool(KID2) and KID != KID2, (KID, KID2))

st, r = call("GET", f"/chat/ride?ride_id={RIDE}", PARENT, headers=AS_KID)
check("before any seat is booked in its name, a child is refused", st == 400, (st, r))
st, r = book(RIDE, CODE, M(8), "  little   ONE ")
check("the parent books a seat for the child, by name", st == 200, (st, r))

st, r = call("GET", f"/chat/ride?ride_id={RIDE}", PARENT, headers=AS_KID, label="Open the chat of a ride (sub account)")
check("the child opens the chat", st == 200 and d(r, "group", "id") == GROUP and d(r, "group", "myStatus") == "approved", (st, r))
check("it lists the child among the riders", "Little One" in [m["name"] for m in (d(r, "members") or [])], d(r, "members"))
st, r = call("GET", f"/chat/ride?ride_id={RIDE}", PARENT, headers=AS_KID2)
check("another child of the same parent is refused", st == 400, (st, r))
st, r = call("GET", "/chat/rides", PARENT, headers=AS_KID)
check("the child's list has the chat", st == 200 and [g["id"] for g in d(r, "groups")] == [GROUP], (st, r))
st, r = call("GET", "/chat/rides", PARENT, headers=AS_KID2)
check("the other child's list is empty", st == 200 and d(r, "groups") == [], (st, r))

ws_d.drain(0.2)
st, r = call("POST", "/chat/message", PARENT, {"groupId": GROUP, "text": "Little One is on board"}, headers=AS_KID,
             label="Send a message to a ride chat as a sub account")
check("the child writes, under its own name", st == 200 and d(r, "senderName") == "Little One" and d(r, "senderId") == KID, (st, r))
check("the driver hears it live", "chat.message.new" in kinds(ws_d.drain(1.5)))
st, r = call("POST", "/chat/message", PARENT, {"groupId": GROUP, "text": "not mine"}, headers=AS_KID2)
check("the other child cannot write", st == 400, (st, r))

call("DELETE", "/passenger/seat/book", OPEN_TOKEN, {"bookingId": {b.get("mobileNumber"): b.get("bookingId") for b in (d(call("GET", f"/driver/bookings?ride_id={RIDE}", DRV)[1], "bookings") or [])}.get(M(8)), "mobileNumber": M(8)})
st, r = call("GET", f"/chat/ride?ride_id={RIDE}", PARENT, headers=AS_KID)
check("when the seat is cancelled the child is out", st == 400, (st, r))

# =============================================================================
section("a rider who gives up the seat leaves the chat")
# =============================================================================
st, r = call("GET", f"/driver/bookings?ride_id={RIDE}", DRV)
booking_ids = {b.get("mobileNumber"): b.get("bookingId") for b in (d(r, "bookings") or [])}
st, r = call("DELETE", "/passenger/seat/book", OPEN_TOKEN, {"bookingId": booking_ids.get(M(5)), "mobileNumber": M(5)})
check("rider two cancels the seat", st == 200, (st, r))
st, r = call("GET", f"/chat/messages?group_id={GROUP}", R2)
check("rider two can no longer read the chat", st == 400, (st, r))
st, r = call("GET", f"/chat/messages?group_id={GROUP}", R1)
check("rider one still can", st == 200, (st, r))

# =============================================================================
section("the ride is cancelled · its chat is archived")
# =============================================================================
ws_d.drain(0.2)
ws_1.drain(0.2)
st, r = call("DELETE", "/passenger/seat/book", OPEN_TOKEN, {"bookingId": booking_ids.get(M(4)), "mobileNumber": M(4)})
check("rider one cancels the seat too", st == 200, (st, r))
live_before = sql(f"select count(*) from chat_messages where group_id = '{GROUP}'")
check("the messages are still live while the ride is", live_before == "3", live_before)
st, r = call("PATCH", f"/driver/ride/update?ride_id={RIDE}", DRV, {"status": "inactive"}, label="Cancel a ride, which archives its chat")
check("the driver cancels the empty ride", st == 200, (st, r))
check("the live group is gone", sql(f"select count(*) from chat_groups where id = '{GROUP}'") == "0")
check("the live messages are gone", sql(f"select count(*) from chat_messages where group_id = '{GROUP}'") == "0")
check("the group is in the archive as cancelled",
      sql(f"select archive_reason || '/' || ride_id from del_chat_groups where id = '{GROUP}'") == f"cancelled/{RIDE}")
check("all three messages are in the archive, the deleted one still marked",
      sql(f"select count(*) || '/' || count(deleted_at) from del_chat_messages where group_id = '{GROUP}'") == "3/1")
check("the read marks are archived", sql(f"select count(*) from del_chat_reads where group_id = '{GROUP}'") == "1")
frames_d, frames_1 = ws_d.drain(1.5), ws_1.drain(0.5)
check("the driver's open app is told the chat ended", "chat.group.ended" in kinds(frames_d), frames_d)
check("rider one is not told, they had already left", "chat.group.ended" not in kinds(frames_1), frames_1)
st, r = call("GET", f"/chat/messages?group_id={GROUP}", DRV)
check("the archived chat cannot be read", st == 400, (st, r))
st, r = call("POST", "/chat/message", DRV, {"groupId": GROUP, "text": "anyone?"})
check("nor written to", st == 400, (st, r))
st, r = call("GET", f"/chat/ride?ride_id={RIDE}", DRV)
check("nor opened again", st == 400, (st, r))

# =============================================================================
section("the ride is over · the worker archives its chat")
# =============================================================================
RIDE2, CODE2 = make_ride(DRV, VAN, "14", "B")
book(RIDE2, CODE2, M(4), "Rider One")
book(RIDE2, CODE2, M(5), "Rider Two")
st, r = call("GET", f"/chat/ride?ride_id={RIDE2}", R1)
GROUP2 = d(r, "group", "id")
call("POST", "/chat/message", R1, {"groupId": GROUP2, "text": "see you there"})
call("POST", "/chat/message", DRV, {"groupId": GROUP2, "text": "on my way"})
call("POST", "/chat/message", R2, {"groupId": GROUP2, "text": "thanks"})
call("POST", "/chat/read", R1, {"groupId": GROUP2, "seq": 999999999})
ws_2.drain(0.2)
ws_d.drain(0.2)
ws_1.drain(0.2)

# an ongoing ride keeps its chat: a ride that has not ended is left alone by the worker
time.sleep(7)
check("the chat is still there while the ride runs", sql(f"select count(*) from chat_groups where id = '{GROUP2}'") == "1")

past = (datetime.now(PKT) - timedelta(minutes=1)).strftime("%Y-%m-%d %H:%M:%S")
sql(f"update rides set estimated_end_datetime = '{past}' where id = '{RIDE2}'")
time.sleep(12)
check("the ride is closed", sql(f"select is_active from rides where id = '{RIDE2}'") == "f")
check("the live group and messages are gone",
      sql(f"select (select count(*) from chat_groups where id = '{GROUP2}') + (select count(*) from chat_messages where group_id = '{GROUP2}')") == "0")
check("the group is archived as ended", sql(f"select archive_reason from del_chat_groups where id = '{GROUP2}'") == "ended")
check("all three messages are archived, in order",
      sql(f"select string_agg(body, '|' order by seq) from del_chat_messages where group_id = '{GROUP2}'") == "see you there|on my way|thanks")
check("the sender is kept on archived messages",
      sql(f"select count(*) from del_chat_messages where group_id = '{GROUP2}' and sender_id <> ''") == "3")
for name, ws in (("driver", ws_d), ("rider one", ws_1), ("rider two", ws_2)):
    frames = ws.drain(1.0)
    check(f"{name} is told the chat ended", "chat.group.ended" in kinds(frames), frames)
st, r = call("GET", "/chat/rides", R1)
check("the rider's list no longer carries it", st == 200 and d(r, "groups") == [], (st, r))
st, r = call("GET", f"/chat/ride?ride_id={RIDE2}", R1)
check("the closed ride's chat cannot be opened", st == 400, (st, r))

# =============================================================================
section("a ride cannot be left with a chat behind")
# =============================================================================
check("no live chat group belongs to a ride that is not open",
      sql("select count(*) from chat_groups g where g.ride_id <> '' and not exists "
          "(select 1 from rides r where r.id = g.ride_id and r.is_active)") == "0")
check("every group id is archived at most once", sql("select count(*) from (select id from del_chat_groups group by id having count(*) > 1) x") == "0")

for ws in (ws_d, ws_1, ws_2, ws_o):
    ws.close()

with open(os.path.join(ROOT, ".sath", "ride_chat_responses.json"), "w") as f:
    json.dump({"results": RECORD}, f, indent=1)

print(f"\n{len(PASS)} passed, {len(FAIL)} failed")
if FAIL:
    print("FAILED: " + "; ".join(FAIL))
    raise SystemExit(1)
