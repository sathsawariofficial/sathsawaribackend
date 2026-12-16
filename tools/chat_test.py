#!/usr/bin/env python3
"""End to end tests for chat groups, polls and shifts built from polls.

The owner of a Pick & Drop service opens chat groups. Passengers of the service see
them and ask to join, the owner approves or adds people directly. Only the owner posts
polls, whose options are stops and times; passengers vote for theirs and the owner
builds a shift straight from the poll. The group hears the shift's trips, live on the
/ws/chat socket.

Needs a running server on a development database. Records responses into
.sath/chat_responses.json for the postman collection.
"""
import base64
import json
import os
import socket
import struct
import subprocess
import time
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime, timedelta, timezone

BASE = os.environ.get("SATH_BASE", "http://localhost:5000")
API = BASE + "/api/v1"
WS_HOST = os.environ.get("QA_WS_HOST", "localhost")
WS_PORT = int(os.environ.get("QA_WS_PORT", "5001"))
OPEN_TOKEN = open(os.environ["OPEN_TOKEN_FILE"]).read().strip()
DB = os.environ.get("QA_DB", "rideshare")
PW = "Golang@12122"
SUF = os.environ.get("QA_SUFFIX", str(int(time.time()) % 10000).zfill(4))
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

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


def connect(token):
    ws = Socket()
    ws.send({"type": "auth", "token": token})
    return ws, ws.frame()


def sql(q):
    out = subprocess.run(["psql", "-h", "localhost", "-U", "postgres", "-d", DB, "-tAc", q],
                         capture_output=True, text=True, env={**os.environ, "PGPASSWORD": "postgres"})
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


def join_service(owner, service, token):
    call("POST", "/passenger/pickdrop/request", token, {"serviceId": service})
    st, r = call("GET", "/pickdrop/requests?type=passenger&page=1", owner)
    decisions = [{"type": "passenger", "requestId": x["requestId"], "action": "approve"} for x in (d(r, "requests") or [])]
    return call("PATCH", "/pickdrop/requests", owner, {"decisions": decisions})


PKT = timezone(timedelta(hours=5))
NOW = datetime.now(PKT)
TODAY = NOW.strftime("%Y-%m-%d")
START = (NOW + timedelta(days=2)).strftime("%Y-%m-%d")
ALL_DAYS = [1, 2, 3, 4, 5, 6, 7]


def clock(minutes):
    """A time later today, held inside the day so a trip can be driven now."""
    at = min(NOW + timedelta(minutes=minutes), NOW.replace(hour=23, minute=50) + timedelta(minutes=minutes - 30))
    return at.strftime("%H:%M")


# =============================================================================
section("setup · an owner, a driver, three members and an outsider")
# =============================================================================
OWNER, OWNER_ID, VAN = driver_with_vehicle(1, "Chat Owner", f"CH-{SUF}-O", 6)
_, _, TINY = driver_with_vehicle(9, "Tiny Owner", f"CH-{SUF}-T", 1)
D2, D2_ID, V2 = driver_with_vehicle(2, "Chat Driver", f"CH-{SUF}-2", 1)
P1, P1_ID = onboard(M(4), "passenger", "Chat Rider One")
P2, P2_ID = onboard(M(5), "passenger", "Chat Rider Two")
P3, P3_ID = onboard(M(6), "passenger", "Chat Rider Three")
OUT, OUT_ID = onboard(M(7), "passenger", "Chat Outsider")

st, r = call("POST", "/pickdrop", OWNER, {"name": f"Chat QA {SUF}", "description": "", "vehicleIds": [VAN],
             "advertisement": {"title": "School run", "description": "daily", "fare": 5000, "daysOfWeek": [1, 2, 3],
                               "startTime": "07:00", "endTime": "08:00",
                               "locations": [{"location": "Stop A", "lat": 33.6, "lng": 73.0, "time": "07:00"},
                                             {"location": "Stop B", "lat": 33.7, "lng": 73.1, "time": "08:00"}]}})
S = d(r, "serviceId")
check("S0 the service is enabled", st == 200 and bool(S), (st, r))

call("POST", "/pickdrop/request", D2, {"serviceId": S, "vehicleIds": [V2]})
dec = []
for kind in ("driver", "vehicle"):
    st, r = call("GET", f"/pickdrop/requests?type={kind}&page=1", OWNER)
    dec += [{"type": kind, "requestId": x["requestId"], "action": "approve"} for x in (d(r, "requests") or [])]
call("PATCH", "/pickdrop/requests", OWNER, {"decisions": dec})
for token in (P1, P2, P3):
    join_service(OWNER, S, token)
check("S1 the members are in", sql(f"SELECT count(*) FROM pick_drop_passengers WHERE service_id='{S}' AND status='approved'") == "3")

# =============================================================================
section("A · groups, joining and members")
# =============================================================================
st, r = call("POST", "/chat/group", P1, {"name": "Nope"}, label="chat group create by passenger refused")
check("A1 a passenger cannot open a group", st == 400, (st, r))
st, r = call("POST", "/chat/group", OWNER, {"name": "Morning Van", "description": "F-8 school run", "memberIds": [D2_ID]},
             label="chat group create")
G = d(r, "groupId")
check("A2 the owner opens a group with a driver in it", st == 200 and bool(G), (st, r))
st, r = call("POST", "/chat/group", OWNER, {"name": "Bad", "memberIds": [OUT_ID]}, label="chat group create outsider refused")
check("A3 somebody outside the service cannot be put in one", st == 400, (st, r))

st, r = call("GET", "/chat/groups", P1, label="chat groups passenger")
g = (d(r, "groups") or [{}])[0]
check("A4 a passenger of the service sees the group", st == 200 and g.get("id") == G and g.get("myStatus") == "none", (st, r))
check("A5 without its conversation", "lastMessage" not in g and g.get("unreadCount") == 0, g)
st, r = call("GET", "/chat/groups", OUT)
check("A6 an outsider sees no group", st == 200 and d(r, "groups") == [], (st, r))
st, r = call("GET", f"/chat/group?group_id={G}", OUT)
check("A7 nor can they open it by id", st == 400, (st, r))
st, r = call("GET", f"/chat/messages?group_id={G}", P1, label="chat messages not member refused")
check("A8 a passenger not in it cannot read it", st == 400, (st, r))

st, r = call("POST", "/chat/group/join", P1, {"groupId": G}, label="chat join request")
check("A9 a passenger asks to join", st == 200 and bool(d(r, "requestId")), (st, r))
st, r = call("POST", "/chat/group/join", P1, {"groupId": G}, label="chat join request twice refused")
check("A10 asking twice is refused", st == 400, (st, r))
st, r = call("POST", "/chat/group/join", P2, {"groupId": G})
st, r = call("DELETE", f"/chat/group/join?group_id={G}", P2, label="chat join withdraw")
check("A11 a request can be taken back before it is answered", st == 200, (st, r))
st, r = call("POST", "/chat/group/join", P2, {"groupId": G})
check("A12 and made again", st == 200, (st, r))
st, r = call("GET", f"/chat/group/requests?group_id={G}", P1)
check("A13 only the owner reads the requests", st == 400, (st, r))
st, r = call("GET", f"/chat/group/requests?group_id={G}", OWNER, label="chat join requests")
reqs = d(r, "requests") or []
check("A14 the owner sees both", st == 200 and len(reqs) == 2, (st, r))
st, r = call("PATCH", "/chat/group/requests", OWNER, {"groupId": G, "decisions": [
    {"requestId": x["requestId"], "approve": x["userId"] == P1_ID} for x in reqs]}, label="chat join decide")
check("A15 one is approved and one rejected", st == 200 and all(x["applied"] for x in d(r, "results")), (st, r))
st, r = call("GET", f"/chat/group/candidates?group_id={G}", OWNER, label="chat candidates")
ids = sorted(x["userId"] for x in (d(r, "candidates") or []))
check("A16 the candidates are the two left", ids == sorted([P2_ID, P3_ID]), (st, r))
st, r = call("POST", "/chat/group/members", OWNER, {"groupId": G, "userIds": [P2_ID, P3_ID]}, label="chat add members")
check("A17 the owner adds them", st == 200 and d(r, "added") == 2, (st, r))
st, r = call("GET", f"/chat/group?group_id={G}", P1, label="chat group detail")
members = d(r, "members") or []
check("A18 a member sees who is in it, without numbers", len(members) == 5 and not any(x.get("mobile") for x in members), (st, r))
check("A19 and it counts them all", d(r, "group", "memberCount") == 5, d(r, "group"))
st, r = call("PATCH", "/chat/group", OWNER, {"groupId": G, "name": "Morning Van F-8"}, label="chat group rename")
check("A20 the owner renames it", st == 200, (st, r))
st, r = call("PATCH", "/chat/group", P1, {"groupId": G, "name": "Mine"})
check("A21 a member cannot", st == 400, (st, r))

# =============================================================================
section("B · messages, live and over the api")
# =============================================================================
ws1, hello = connect(P1)
check("B1 the socket signs in", hello.get("type") == "ready" and hello["data"]["userId"] == P1_ID, hello)
ws_out, _ = connect(OUT)
bad, hello = connect("not-a-token")
check("B2 a bad token is refused", hello.get("type") == "error", hello)
bad.close()
bad, hello = connect(OPEN_TOKEN)
check("B3 the open token is refused too", hello.get("type") == "error", hello)
bad.close()
ws1.send({"type": "ping"})
check("B4 ping is answered", ws1.frame().get("type") == "pong")
ws1.send({"type": "call.offer"})
check("B5 call frames are reserved", ws1.frame().get("type") == "error")

body = {"groupId": G, "text": "Who needs the van tomorrow?\nReply <3", "clientMessageId": "c-1"}
st, r = call("POST", "/chat/message", OWNER, body, label="chat send message")
MSG = d(r, "id")
check("B6 the owner writes, line breaks and all", st == 200 and d(r, "text") == body["text"], (st, r))
frames = ws1.drain()
check("B7 a member's socket gets it", any(f["type"] == "chat.message.new" and f["data"]["id"] == MSG for f in frames), frames)
check("B8 an outsider's does not", not any(f["type"].startswith("chat.") for f in ws_out.drain()))
st, r = call("POST", "/chat/message", OWNER, body)
check("B9 sending it again adds nothing", st == 200 and d(r, "id") == MSG, (st, r))
st, r = call("POST", "/chat/message", OUT, {"groupId": G, "text": "hi"})
check("B10 an outsider cannot write", st == 400, (st, r))
st, r = call("POST", "/chat/message", P1, {"groupId": G, "text": "   "})
check("B11 nor anybody an empty message", st == 400, (st, r))
st, r = call("POST", "/chat/message", P1, {"groupId": G, "text": "Me please"})
MINE = d(r, "id")
SEQ = d(r, "seq")
check("B12 a member writes", st == 200 and SEQ > 0, (st, r))
st, r = call("GET", f"/chat/messages?group_id={G}", P2, label="chat messages")
msgs = d(r, "messages") or []
check("B13 a member reads them oldest first", [m["id"] for m in msgs] == [MSG, MINE], (st, r))
st, r = call("GET", f"/chat/messages?group_id={G}&after={msgs[0]['seq']}", P2)
check("B14 catching up gives only what is newer", [m["id"] for m in d(r, "messages")] == [MINE], (st, r))
st, r = call("GET", f"/chat/messages?group_id={G}&before={SEQ}&limit=1", P2)
check("B15 scrolling back gives what is older", [m["id"] for m in d(r, "messages")] == [MSG], (st, r))
st, r = call("GET", "/chat/groups", P2)
check("B16 the list counts what is unread", d(r, "groups")[0]["unreadCount"] == 2, d(r, "groups"))
st, r = call("POST", "/chat/read", P2, {"groupId": G, "seq": SEQ}, label="chat mark read")
st, r = call("GET", "/chat/groups", P2)
check("B17 and clears once read", d(r, "groups")[0]["unreadCount"] == 0, d(r, "groups"))
st, r = call("DELETE", f"/chat/message?message_id={MSG}", P1)
check("B18 a member cannot delete another's message", st == 400, (st, r))
st, r = call("DELETE", f"/chat/message?message_id={MINE}", OWNER)
check("B18b nor can the owner: everybody deletes only their own", st == 400, (st, r))
st, r = call("DELETE", f"/chat/message?message_id={MINE}", P1, label="chat delete message")
check("B19 they delete their own", st == 200, (st, r))
st, r = call("GET", f"/chat/messages?group_id={G}", P2)
gone = [m for m in d(r, "messages") if m["id"] == MINE][0]
check("B20 what it said is gone", gone["deleted"] is True and gone["text"] == "", gone)

# =============================================================================
section("C · polls and templates")
# =============================================================================
options = [{"text": "Bahria Phase 4", "time": clock(30), "lat": 33.51, "lng": 73.09},
           {"text": "DHA Phase 2", "time": clock(36), "lat": 33.53, "lng": 73.13}]
poll_body = {"groupId": G, "question": "Where will you board?", "vehicleId": VAN, "options": options}
st, r = call("POST", "/chat/poll", P1, poll_body, label="chat poll create by member refused")
check("C1 only the owner posts a poll", st == 400, (st, r))
st, r = call("POST", "/chat/poll", OWNER, {**poll_body, "options": options[:1]}, label="chat poll one option refused")
check("C2 one option is not a poll", st == 400, (st, r))
st, r = call("POST", "/chat/poll", OWNER, {**poll_body, "options": [options[0], {**options[1], "time": options[0]["time"]}]})
check("C3 two options cannot share a time", st == 400, (st, r))
st, r = call("POST", "/chat/poll", OWNER, {**poll_body, "vehicleId": TINY})
check("C4 a vehicle outside the service is refused", st == 400, (st, r))
st, r = call("POST", "/chat/poll", OWNER, {**poll_body, "saveAsTemplate": "Morning stops"}, label="chat poll create")
POLL = d(r, "id")
OPT = [o["id"] for o in (d(r, "options") or [])]
check("C5 the owner posts one without a driver", st == 200 and len(OPT) == 2 and d(r, "driverId") == "" and d(r, "remainingSeats") == 6, (st, r))
frames = ws1.drain()
check("C6 it arrives as a message", any(f["type"] == "chat.message.new" and f["data"].get("pollId") == POLL for f in frames), frames)
st, r = call("PUT", "/chat/poll/vote", OWNER, {"pollId": POLL, "optionId": OPT[0]})
check("C7 the owner does not vote", st == 400, (st, r))
st, r = call("PUT", "/chat/poll/vote", D2, {"pollId": POLL, "optionId": OPT[0]})
check("C8 nor does a driver", st == 400, (st, r))
st, r = call("PUT", "/chat/poll/vote", P1, {"pollId": POLL, "optionId": OPT[1]})
check("C9 a passenger votes", st == 200 and d(r, "myOptionId") == OPT[1], (st, r))
st, r = call("PUT", "/chat/poll/vote", P1, {"pollId": POLL, "optionId": OPT[0]}, label="chat poll vote")
check("C10 and moves their vote", st == 200 and d(r, "myOptionId") == OPT[0] and d(r, "remainingSeats") == 5, (st, r))
st, r = call("PUT", "/chat/poll/vote", P2, {"pollId": POLL, "optionId": OPT[1]})
st, r = call("PUT", "/chat/poll/vote", P3, {"pollId": POLL, "optionId": OPT[1]})
st, r = call("DELETE", f"/chat/poll/vote?poll_id={POLL}", P3, label="chat poll retract vote")
check("C11 a vote can be taken back", st == 200 and d(r, "remainingSeats") == 4, (st, r))
check("C12 the group hears the count move", any(f["type"] == "chat.poll.updated" for f in ws1.drain()))
st, r = call("GET", f"/chat/poll?poll_id={POLL}", P2, label="chat poll")
check("C13 everybody sees who picked what", [o["votes"] for o in d(r, "options")] == [1, 1], (st, r))

st, r = call("GET", f"/chat/poll/templates?group_id={G}", OWNER, label="chat templates")
TPL = (d(r, "templates") or [{}])[0].get("id")
check("C14 the poll was kept as a template", bool(TPL), (st, r))
st, r = call("POST", "/chat/poll", OWNER, {"groupId": G, "templateId": TPL, "vehicleId": V2, "driverId": D2_ID}, label="chat poll from template")
SMALL = d(r, "id")
small_opt = [o["id"] for o in (d(r, "options") or [])]
check("C15 a poll is posted from it with another vehicle", st == 200 and d(r, "question") == poll_body["question"] and d(r, "totalSeats") == 1, (st, r))
call("PUT", "/chat/poll/vote", P1, {"pollId": SMALL, "optionId": small_opt[0]})
st, r = call("PUT", "/chat/poll/vote", P2, {"pollId": SMALL, "optionId": small_opt[0]}, label="chat poll full refused")
check("C16 a full vehicle takes no more votes", st == 400, (st, r))
st, r = call("PATCH", "/chat/poll/close", OWNER, {"pollId": SMALL}, label="chat poll close")
check("C17 the owner closes it", st == 200 and d(r, "open") is False, (st, r))
st, r = call("PUT", "/chat/poll/vote", P1, {"pollId": SMALL, "optionId": small_opt[1]})
check("C18 a closed poll takes no vote", st == 400, (st, r))
st, r = call("POST", "/chat/poll/template", OWNER, {"groupId": G, "name": "Copy", "pollId": SMALL}, label="chat template save")
check("C19 an earlier poll can be saved as a template", st == 200, (st, r))
st, r = call("DELETE", f"/chat/poll/template?template_id={d(r, 'id')}", OWNER, label="chat template delete")
check("C20 and dropped", st == 200, (st, r))

# =============================================================================
section("D · a shift straight from the poll")
# =============================================================================
shift_body = {"pollId": POLL, "daysOfWeek": ALL_DAYS, "startDate": TODAY, "endDate": "",
              "extraStops": [{"location": "Roots School F-8", "lat": 33.71, "lng": 73.04, "time": clock(50)}]}
st, r = call("POST", "/shift/from-poll", OWNER, shift_body, label="shift from poll no driver refused")
check("D1 a poll without a driver needs one named", st == 400, (st, r))
st, r = call("POST", "/shift/from-poll", P1, {**shift_body, "driverId": OWNER_ID})
check("D2 a passenger cannot build it", st in (400, 401, 403), (st, r))
st, r = call("POST", "/shift/from-poll", OWNER, {**shift_body, "driverId": OWNER_ID}, label="shift from poll")
SHIFT = d(r, "shiftId")
check("D3 the shift is built", st == 200 and bool(SHIFT) and d(r, "seats", "occupiedSeats") == 2, (st, r))
st, r = call("GET", f"/shift/detail?shift_id={SHIFT}", OWNER)
route = [x["location"] for x in (d(r, "route") or [])]
check("D4 its stops are the poll's and the school", route == ["Bahria Phase 4", "DHA Phase 2", "Roots School F-8"], (route, r))
riders = sql(f"SELECT string_agg(passenger_id || ':' || location_sequence, ',' ORDER BY location_sequence) FROM shift_passengers WHERE shift_id='{SHIFT}' AND status='active'")
check("D5 the voters ride from their stops", riders == f"{P1_ID}:1,{P2_ID}:2", riders)
st, r = call("POST", "/shift/from-poll", OWNER, {**shift_body, "driverId": OWNER_ID})
check("D6 a poll makes only one shift", st == 400, (st, r))
st, r = call("GET", f"/chat/poll?poll_id={POLL}", P1)
check("D7 the poll is closed and names the shift", d(r, "open") is False and d(r, "shiftId") == SHIFT, (st, r))
st, r = call("GET", f"/chat/group?group_id={G}", OWNER)
check("D8 the shift is tied to the group", [x["shiftId"] for x in d(r, "shifts") or []] == [SHIFT], (st, r))

# =============================================================================
section("E · the group hears the trip")
# =============================================================================
ws3, _ = connect(P3)
ws1.drain()
st, r = call("POST", "/shift/trip/start", OWNER, {"shiftId": SHIFT})
check("E1 the trip starts", st == 200, (st, r))
started = [f["data"] for f in ws3.drain() if f["type"] == "chat.message.new"]
check("E2 a member not riding hears it in the group", len(started) == 1 and started[0]["kind"] == "system" and "Bahria" in started[0]["text"], started)
st, r = call("POST", "/shift/trip/reached", OWNER, {"shiftId": SHIFT, "sequence": 1})
check("E3 the first stop is reached", st == 200, (st, r))
st, r = call("POST", "/shift/trip/reached", OWNER, {"shiftId": SHIFT, "sequence": 2})
st, r = call("POST", "/shift/trip/reached", OWNER, {"shiftId": SHIFT, "sequence": 3})
check("E4 the trip finishes", st == 200, (st, r))
texts = [f["data"]["text"] for f in ws3.drain() if f["type"] == "chat.message.new"]
check("E5 each stop was said, and the end", len(texts) == 3 and "Next stop: DHA Phase 2" in texts[0] and "complete" in texts[2], texts)
st, r = call("GET", f"/chat/messages?group_id={G}&limit=100", P1, label="chat messages with polls and trip")
kinds = [m["kind"] for m in d(r, "messages")]
check("E6 and they stay in the conversation", kinds.count("system") == 5 and kinds.count("poll") == 2 and len(d(r, "polls")) == 2, kinds)

st, r = call("DELETE", f"/chat/group/shift?group_id={G}&shift_id={SHIFT}", OWNER, label="chat unlink shift")
check("E7 the shift is untied", st == 200, (st, r))
st, r = call("POST", "/chat/group/shift", OWNER, {"groupId": G, "shiftId": SHIFT}, label="chat link shift")
check("E8 and tied again", st == 200, (st, r))

# =============================================================================
section("F · leaving, removal and closing")
# =============================================================================
st, r = call("DELETE", f"/chat/group/leave?group_id={G}", P3, label="chat leave group")
check("F1 a member leaves", st == 200, (st, r))
st, r = call("GET", f"/chat/messages?group_id={G}", P3)
check("F2 and reads no more", st == 400, (st, r))
ws3.drain()
call("POST", "/chat/message", OWNER, {"groupId": G, "text": "after you left"})
check("F3 nor hears any more", not any(f["type"] == "chat.message.new" for f in ws3.drain()))
st, r = call("DELETE", f"/chat/group/member?group_id={G}&user_id={P2_ID}", OWNER, label="chat remove member")
check("F4 the owner removes one", st == 200, (st, r))
st, r = call("GET", f"/chat/messages?group_id={G}", P2)
check("F5 who is then out", st == 400, (st, r))
st, r = call("DELETE", f"/passenger/pickdrop/leave?service_id={S}", P1)
left = st
st, r = call("GET", f"/chat/messages?group_id={G}", P1)
check("F6 leaving the service takes the group with it", st == 400, (left, st, r))
st, r = call("GET", "/chat/groups", P1)
check("F7 and it is no longer listed", d(r, "groups") == [], (st, r))
st, r = call("DELETE", f"/chat/group?group_id={G}", OWNER, label="chat group delete")
check("F8 the owner closes the group", st == 200, (st, r))
st, r = call("GET", "/chat/groups", OWNER)
check("F9 it is gone from the list", d(r, "groups") == [], (st, r))
st, r = call("GET", f"/shift/detail?shift_id={SHIFT}", OWNER)
check("F10 the shift built from it stands", st == 200, (st, r))

ws1.send({"type": "ping"})
check("F11 the socket is still up", any(f["type"] == "pong" for f in ws1.drain()))
ws1.close()
ws3.close()
ws_out.close()

# =============================================================================
section("H · a parent acting as a child, and a way back from a poll")
# =============================================================================
PARENT, PARENT_ID = onboard(M(8), "passenger", "Chat Parent")
call("PUT", "/passenger/account-type", PARENT, {"accountType": "parent"})
st, r = call("POST", "/passenger/sub-account", PARENT, {"name": "Little One", "gender": "female"})
KID = d(r, "id") or d(r, "userId") or d(r, "subAccountId") or d(r, "account", "id") or d(r, "subAccount", "id")
AS_KID = {"X-Sub-Account": KID or ""}
call("POST", "/passenger/pickdrop/request", PARENT, {"serviceId": S}, headers=AS_KID)
st, r = call("GET", "/pickdrop/requests?type=passenger&page=1", OWNER)
call("PATCH", "/pickdrop/requests", OWNER, {"decisions": [{"type": "passenger", "requestId": x["requestId"], "action": "approve"} for x in (d(r, "requests") or [])]})
st, r = call("POST", "/chat/group", OWNER, {"name": "Evening Van", "memberIds": [KID]})
G2 = d(r, "groupId")
check("H1 a child is added to a group", st == 200 and bool(KID) and bool(G2), (KID, st, r))
st, r = call("GET", "/chat/groups", PARENT, headers=AS_KID)
check("H2 the parent sees it as the child", st == 200 and [g["myStatus"] for g in d(r, "groups")] == ["approved"], (st, r))
wsp, _ = connect(PARENT)
st, r = call("POST", "/chat/message", OWNER, {"groupId": G2, "text": "hello kids"})
check("H3 the parent's own socket hears the child's group", any(f["type"] == "chat.message.new" and f["data"]["groupId"] == G2 for f in wsp.drain()))
st, r = call("POST", "/chat/poll", OWNER, {"groupId": G2, "question": "Evening stop?", "vehicleId": VAN, "driverId": D2_ID, "options": [
    {"text": "School Gate", "time": "20:00"}, {"text": "Park Road", "time": "20:20"}]})
EPOLL = d(r, "id")
eopt = [o["id"] for o in (d(r, "options") or [])]
st, r = call("PUT", "/chat/poll/vote", PARENT, {"pollId": EPOLL, "optionId": eopt[0]}, headers=AS_KID, label="chat poll vote as sub account")
check("H4 the parent votes for the child", st == 200 and d(r, "myOptionId") == eopt[0], (st, r))
st, r = call("POST", "/shift/from-poll", OWNER, {"pollId": EPOLL, "daysOfWeek": ALL_DAYS, "startDate": START, "endDate": "",
             "returnShift": {"locations": [{"location": "Park Road", "lat": 33.6, "lng": 73.0, "time": "21:00"},
                                           {"location": "School Gate", "lat": 33.7, "lng": 73.1, "time": "21:20"}]}},
             label="shift from poll with return")
EV, BACK = d(r, "shiftId"), d(r, "returnShiftId")
check("H5 the shift and its way back are built with the poll's driver", st == 200 and bool(EV) and bool(BACK), (st, r))
check("H6 the child rides both ways",
      sql(f"SELECT string_agg(location_sequence::text, ',' ORDER BY location_sequence) FROM shift_passengers WHERE passenger_id='{KID}' AND status='active'") == "1,2")
check("H7 both are tied to the group", sql(f"SELECT count(*) FROM chat_group_shifts WHERE group_id='{G2}'") == "2")
statuses = [call("POST", "/chat/message", OWNER, {"groupId": G2, "text": f"m{i}"})[0] for i in range(35)]
check("H8 sending too fast is held back", 400 in statuses and statuses[0] == 200, statuses)
wsp.close()

st, r = call("POST", "/chat/poll", OWNER, {"groupId": G2, "question": "Gone soon?", "vehicleId": VAN, "options": [
    {"text": "X", "time": "20:00"}, {"text": "Y", "time": "20:20"}]})
GONE, gopt = d(r, "id"), [o["id"] for o in (d(r, "options") or [])]
time.sleep(11)
st, r = call("GET", f"/chat/messages?group_id={G2}&limit=100", OWNER)
gmsg = [m["id"] for m in d(r, "messages") if m.get("pollId") == GONE]
call("DELETE", f"/chat/message?message_id={gmsg[0]}", OWNER)
st, r = call("PUT", "/chat/poll/vote", PARENT, {"pollId": GONE, "optionId": gopt[0]}, headers=AS_KID)
check("H9 a deleted poll takes no votes", st == 400, (st, r))

# pushes for chat are not kept in the notifications list, the rest are
time.sleep(1.5)
check("G1 chat messages do not fill the notifications list",
      sql("SELECT count(*) FROM notification_requests WHERE notification_type='chat_message'") == "0")
check("G2 a poll does",
      int(sql(f"SELECT count(*) FROM notification_requests WHERE user_id='{P2_ID}' AND notification_type='chat_poll'") or 0) == 2)

# =============================================================================
section("I · a lapsed vote, and a socket whose session ended")
# =============================================================================
st, r = call("POST", "/chat/group", OWNER, {"name": "One Seat", "memberIds": [P2_ID, P3_ID]})
G3 = d(r, "groupId")
st, r = call("POST", "/chat/poll", OWNER, {"groupId": G3, "question": "One seat?", "vehicleId": V2, "options": options})
ONE, one_opt = d(r, "id"), [o["id"] for o in (d(r, "options") or [])]
call("PUT", "/chat/poll/vote", P2, {"pollId": ONE, "optionId": one_opt[0]})
call("DELETE", f"/chat/group/member?group_id={G3}&user_id={P2_ID}", OWNER)
st, r = call("PUT", "/chat/poll/vote", P3, {"pollId": ONE, "optionId": one_opt[1]})
check("I1 a removed member's seat can be taken", st == 200, (st, r))
call("POST", "/chat/group/members", OWNER, {"groupId": G3, "userIds": [P2_ID]})
st, r = call("GET", f"/chat/poll?poll_id={ONE}", OWNER)
check("I2 and their vote does not come back into it", sum(o["votes"] for o in (d(r, "options") or [])) == 1, (st, r))

wsl, _ = connect(P2)
call("GET", "/user/logout", P2)
call("POST", "/chat/message", OWNER, {"groupId": G3, "text": "after logout"})
check("I3 a logged out socket hears nothing more", not any(f["type"].startswith("chat.") for f in wsl.drain()))
wsl.close()

os.makedirs(os.path.join(ROOT, ".sath"), exist_ok=True)
with open(os.path.join(ROOT, ".sath", "chat_responses.json"), "w") as f:
    json.dump({"results": RECORD}, f, indent=1)

print(f"\n{len(PASS)} passed, {len(FAIL)} failed")
for name in FAIL:
    print("  FAIL", name)
raise SystemExit(1 if FAIL else 0)
