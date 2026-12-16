# Backend change: group chat, stop polls, and shifts built from a poll

You are updating the SathSawari mobile app (Android, Kotlin): the driver side, including service owners, and the passenger side. The backend is on the `feature/shift-management` branch.

**The app is in production and in daily use.** Everything here is new. No existing endpoint, field or push type changes, so do not alter current screens beyond adding the entry points described below. Confirm with whoever gave you this prompt that the backend has been deployed before releasing.

The source of truth for request and response shapes is the Postman collection **SathSawari API** (`SathSawari-ShiftManagement.postman_collection.json`), folder **18 · Chat Groups & Polls**. It has 31 requests with recorded responses and refusals, and runs top to bottom after folders 1–5.

---

## 1. What you are building

- The **owner** of a Pick & Drop service creates chat groups.
- **Passengers of the service** see those groups and ask to join. The owner approves or rejects, or adds people directly. Drivers of the service can be members too.
- Members send **text messages**. There are no images, voice notes or calls.
- The owner (only) posts **polls**. Each option is a stop and a time. A poll names a vehicle, and optionally a driver.
- A passenger votes for the one stop they board at.
- The owner builds a **shift straight from the poll**: voters become its passengers, at their stops and times.
- While that shift runs, the group receives **system messages** as the driver moves from stop to stop.
- The owner can **save polls as templates** and post them again.

| Who | Can do |
|---|---|
| Owner | Everything: groups, members, polls, templates, shift from poll. Does not vote. Deletes only their own messages, like everybody else. |
| Passenger member | Read, send, vote, delete own messages, leave |
| Driver member | Read, send, delete own messages, leave. Cannot vote. |
| Service passenger or driver, not a member | See the group's name and member count, ask to join, withdraw the request |

---

## 2. Conventions

- Base path `{{base-url}}/api/v1`. Header `Authorization: Bearer <sessionId>`.
- Every response is `{ "code", "message", "data" }`. A refusal is HTTP **400**: show `message` as it is. **401** means the session ended.
- **Sub accounts:** every `/chat/...` endpoint accepts `X-Sub-Account: <childId>`, so a parent acts as their child.
- Poll option `time` is `HH:MM` and `closesAt` is `YYYY-MM-DD HH:MM`, both Pakistan time. `createdAt` is RFC 3339 with offset.
- The same chat endpoints serve both roles. What a user may do follows from `myStatus`, not from which app side they are on.

---

## 3. Data

### Group (`GET /chat/groups` → `data.groups[]`, `GET /chat/group` → `data.group`)
```json
{ "id": "…", "name": "Morning Van", "description": "F-8 school run",
  "serviceId": "…", "serviceName": "Islamabad School Run", "ownerId": "…",
  "myStatus": "approved", "memberCount": 5, "pendingRequests": 2, "unreadCount": 3,
  "lastMessage": { "…": "a Message" }, "createdAt": "2026-12-14T12:33:05+05:00" }
```
- `myStatus`: `owner`, `approved`, `pending` or `none`.
- `pendingRequests` is present only for the owner, and only when above 0.
- `lastMessage` is present only for the owner and members.

`GET /chat/group` also returns, for the owner and members:
- `data.members[]`: `{ userId, name, role: "driver"|"passenger", owner, mobile }`. `mobile` is sent only to the owner.
- `data.shifts[]`: `{ shiftId, name, startTime, endTime }`.

### Message
```json
{ "id": "…", "seq": 41, "groupId": "…", "senderId": "…", "senderName": "Ayesha",
  "kind": "text", "text": "Me please", "pollId": "…", "data": { "…": "…" },
  "clientMessageId": "c-1", "deleted": false, "createdAt": "…" }
```
- `kind`: `text`, `poll` (`text` is the question, `pollId` is set) or `system` (no sender).
- `seq` only grows. Order, page and catch up by it, never by time.
- A deleted message has `deleted: true` and empty `text`. Show "This message was deleted".
- System message `data` holds `shiftId`, and either `pollId` (shift created) or `serviceId`, `occurrenceDate` and sometimes `stopSequence` (trip progress). Tapping it opens the shift or the trip with the screens you already have.

### Poll
```json
{ "id": "…", "groupId": "…", "question": "Where will you board?",
  "vehicleId": "…", "vehicleNumber": "LEA-1234", "driverId": "", "driverName": "",
  "totalSeats": 6, "remainingSeats": 4, "open": true, "closesAt": "2026-12-15 20:00",
  "shiftId": "…", "myOptionId": "…", "createdAt": "…",
  "options": [ { "id": "…", "text": "DHA Phase 2", "time": "07:20", "lat": 33.53, "lng": 73.13,
                 "votes": 1, "voters": [ { "userId": "…", "name": "Bilal" } ] } ] }
```
- Options arrive ordered by time.
- `closesAt`, `shiftId` and `myOptionId` are omitted when empty.

---

## 4. Endpoints

All under `/api/v1`. "Owner" means the request is refused for anyone else.

### Groups and members
| Call | Body or query | Returns in `data` | Who |
|---|---|---|---|
| `GET /chat/groups` | | `groups[]`, newest activity first, not paged | anyone signed in |
| `GET /chat/group` | `?group_id=` | `group`, `members[]`, `shifts[]` | service people |
| `POST /chat/group` | `{name, description, memberIds[]}` | `groupId` | owner |
| `PATCH /chat/group` | `{groupId, name?, description?}` | | owner |
| `DELETE /chat/group` | `?group_id=` | | owner |
| `POST /chat/group/join` | `{groupId}` | `requestId` | non member |
| `DELETE /chat/group/join` | `?group_id=` (withdraw a pending request) | | requester |
| `DELETE /chat/group/leave` | `?group_id=` | | member |
| `GET /chat/group/requests` | `?group_id=` | `requests[]`: `{requestId, userId, name, mobile, role, requestedAt}` | owner |
| `PATCH /chat/group/requests` | `{groupId, decisions:[{requestId, approve}]}` | `results[]`: `{requestId, approved, applied, reason}` | owner |
| `GET /chat/group/candidates` | `?group_id=` | `candidates[]`: `{userId, name, mobile, role, requested}` | owner |
| `POST /chat/group/members` | `{groupId, userIds[]}` | `added` (count) | owner |
| `DELETE /chat/group/member` | `?group_id=&user_id=` | | owner |
| `POST /chat/group/shift` | `{groupId, shiftId}` | | owner |
| `DELETE /chat/group/shift` | `?group_id=&shift_id=` | | owner |

A decision with `applied: false` was not carried out. Show its `reason` and refresh the list.

### Messages
| Call | Body or query | Returns in `data` |
|---|---|---|
| `GET /chat/messages` | `?group_id=&before=&after=&limit=` | `messages[]` oldest first, `polls[]`, `hasMore`, `lastReadSeq`, `firstUnreadSeq` (as before this call) |
| `POST /chat/message` | `{groupId, text, clientMessageId}` | the Message |
| `DELETE /chat/message` | `?message_id=` | |
| `POST /chat/read` | `{groupId, seq}` | |

- No `before` or `after` returns the newest 50. `before=<seq>` scrolls back, `after=<seq>` catches up. `limit` is at most 100.
- `polls[]` holds the current state of every poll carried by the messages of that page.
- Text is at most 2000 characters, shown as plain text.
- Make a new UUID as `clientMessageId` for each message and **reuse it on retry**, so nothing is posted twice. It is at most 64 characters.
- More than 30 messages in 10 seconds is refused.
- Deleting a poll's message also closes that poll.
- Call `POST /chat/read` with the newest `seq` on screen.
- **Unread line:** opening a chat reads nothing. `GET /chat/messages` and every group object carry `lastReadSeq` and `firstUnreadSeq` (0 = nothing unread). Draw an "unread messages" line above the message with `seq == firstUnreadSeq` (load the page from `lastReadSeq` back a little if it is not on the first page), scroll to it, then send `POST /chat/read` with the newest seq. The line is gone next time, because `lastReadSeq` has moved.
- A ride's chat now exists from the first booking, so either side can send before the other has opened it: list it with `GET /chat/rides`, the other side finds the messages unread.

### Polls
| Call | Body or query | Returns in `data` | Who |
|---|---|---|---|
| `POST /chat/poll` | see below | the Poll | owner |
| `GET /chat/poll` | `?poll_id=` | the Poll | members |
| `PUT /chat/poll/vote` | `{pollId, optionId}` | the Poll | passenger members |
| `DELETE /chat/poll/vote` | `?poll_id=` | the Poll | passenger members |
| `PATCH /chat/poll/close` | `{pollId}` | the Poll | owner |

```json
{ "groupId": "…", "question": "Where will you board?", "vehicleId": "…",
  "driverId": "", "closesAt": "", "saveAsTemplate": "Morning stops", "templateId": "",
  "options": [ { "text": "Bahria Phase 4", "time": "07:00", "lat": 33.51, "lng": 73.09 } ] }
```
- 2 to 20 options, each with a different time.
- `lat` and `lng` are optional, but send them when the owner picks a place: they travel into the shift.
- `vehicleId` is required: use `GET /pickdrop/vehicles/available`. `driverId` is optional: use `GET /pickdrop/drivers/available`.
- A poll takes no more voters than the vehicle has seats.
- A vote can be changed or removed while the poll is open.

### Templates (owner only, each belongs to one group)
| Call | Body or query | Returns in `data` |
|---|---|---|
| `GET /chat/poll/templates` | `?group_id=` | `templates[]`: `{id, name, question, vehicleId, driverId, options[], createdAt}` |
| `POST /chat/poll/template` | `{groupId, name, pollId}` or `{groupId, name, question, vehicleId, driverId, options[]}` | the template |
| `DELETE /chat/poll/template` | `?template_id=` | |

**Launching a poll from a template:** `POST /chat/poll` with `{groupId, templateId}`. Anything else sent overrides the saved value for that poll; `options` replaces the whole list. `closesAt` is not saved in a template. A template may have no vehicle, in which case send one.

### Shift from a poll (owner only)
`POST /shift/from-poll`
```json
{ "pollId": "…", "driverId": "…", "daysOfWeek": [1,2,3,4,5],
  "startDate": "2026-12-16", "endDate": "", "term": false,
  "extraStops": [ { "location": "Roots School F-8", "lat": 33.71, "lng": 73.04, "time": "07:50" } ],
  "excludePassengerIds": [],
  "returnShift": { "locations": [ { "location": "…", "lat": 0, "lng": 0, "time": "14:00" } ] } }
```
Returns `{ shiftId, seats: {totalSeats, occupiedSeats, remainingSeats}, openUrl, returnShiftId?, returnOpenUrl? }`.

- The route is the poll's options plus `extraStops`, ordered by time. Use `extraStops` for places nobody votes on, such as the school.
- `driverId` is needed only when the poll has none.
- `returnShift` is optional. It needs the same number of stops as the outbound route.
- `term` and `endDate` behave as in ordinary shift creation.
- All the usual seat and clash checks apply. A clash names the passenger: offer to add them to `excludePassengerIds` and retry.
- A poll makes one shift. The poll closes, and the shift is linked to the group.

---

## 5. Live updates: `/ws/chat`

URL: `wss://sathsawari.com/ws/chat` (same host as the existing `/ws`).

1. Connect.
2. Within 10 seconds send `{"type":"auth","token":"<sessionId>"}`.
3. Wait for `{"type":"ready","data":{"userId":"…"}}`. An `error` frame means the socket is closed: do not retry with the same session.

Every frame is `{ "type": "…", "data": … }`.

| `type` | `data` | What to do |
|---|---|---|
| `chat.message.new` | a Message | Append if `id` is not already shown. For `kind: "poll"`, fetch the poll. |
| `chat.message.deleted` | a Message | Replace by `id` |
| `chat.poll.updated` | a Poll | Update counts and voters. **`myOptionId` is empty here:** keep your own, or find your id (or the child's) in `voters`. |
| `chat.group.updated` | `{groupId}` | Refetch that group and the list |
| `chat.group.ended` | `{groupId, rideId}` | A carpool ride's chat is over (section 10). Drop it from the list, close it if open |
| `pong` | | Reply to your `{"type":"ping"}` |

- **The socket only delivers.** Send messages and votes over REST.
- Keep one socket while the app is in the foreground, and close it in the background. Push covers that.
- The server pings every 30 seconds. Reconnect with backoff (1, 2, 4 … 30 s).
- **After every reconnect**, call `GET /chat/messages?group_id=&after=<last seq>` for the open group and refetch `/chat/groups`. Deletions made while offline are not replayed by `after`, so reload the newest page of the open group.
- A parent's socket also receives their children's groups. Reconnect after adding a sub account.
- Ignore unknown `type` values. Names beginning `call.` are reserved for calls later. Build the client so a new type is just a new handler.

---

## 6. Push notifications

Every chat push has `data.type` and `data.groupId`. For a child's group, `data.subAccountId` is also set and the title is prefixed with the child's name.

| `data.type` | Sent to | Extra data | Tap opens | In notifications list |
|---|---|---|---|---|
| `chat_message` | members other than the sender | `messageId` | the conversation | **No** |
| `chat_poll` | members | `pollId` | the poll in the conversation | Yes |
| `chat_join_request` | owner | | the group's requests | Yes |
| `chat_join_decision` | requester | | the group | Yes |
| `chat_group` | person added or removed | | the group list | Yes |

- Trip progress messages arrive as `chat_message` pushes to members who did not already get the trip's own push.
- Do not show a `chat_message` notification while that conversation is open.
- Group `chat_message` notifications by `groupId`.
- Put chat in its **own Android notification channel**, so a user can silence it without silencing trip alerts. There is no server side mute.

---

## 7. Screens

1. **Entry point:** a "Groups" item on the passenger side, the driver side and the owner's Pick & Drop screen, with a total unread badge.
2. **Group list:** name, service, last message, unread badge. For `myStatus: "none"` show **Request to join**; for `pending` show **Requested** with **Withdraw**. The owner sees **New group** and a pending requests badge.
3. **Conversation:** bubbles with sender names, system messages centred, poll cards inline, pagination on scroll up, unsent messages with retry. Long press deletes, on the user's own messages only.
4. **Poll card:** question, vehicle, driver if set, one row per option with time, stop, vote count and voters, seats left, closing time. Passengers tap to vote and tap again to remove. Disable voting when `open` is false, or when `remainingSeats` is 0 and the user has not voted.
5. **Create poll (owner):** question, vehicle, optional driver, option rows (place search plus time picker), optional closing time, "Save as template", "Start from template".
6. **Create shift (owner):** from a poll card with no `shiftId`: days, dates, term, driver if missing, extra stops, optional return route, and the list of voters with a way to leave one out.
7. **Group info:** members, linked shifts, leave. For the owner: rename, delete, add members, requests, templates, link or unlink a shift.

---

## 8. Refusals you will see (show as they are)

- `group not found`
- `you are not a member of this group`
- `only the owner of the service can do this`
- `you are already in this group or have asked to join it`
- `there is no pending request to act on`
- `<name> is not an approved member of the service`
- `you are sending messages too quickly, wait a moment`
- `this poll is closed`
- `all 6 seats of this vehicle are taken`
- `only passengers of the group can vote`
- `a shift has already been built from this poll`
- `choose a driver, the poll has none`

---

## 9. Done when

- An owner creates a group, approves a request and adds a member; the person added gets a push.
- Two devices in a group see each other's messages without refreshing, and catch up after airplane mode with nothing duplicated or missing.
- A passenger votes, moves the vote, and sees others' votes arrive live without losing their own highlight.
- The owner posts a poll from a template, builds a shift from it, and the voters appear on it at their stops.
- Driving that shift puts a message in the group at start, at each stop and at the end.
- A parent can join, chat and vote as a child.
- A person who leaves or is removed loses the conversation at once.
- Existing screens and notifications behave as before.

---

## 10. Ride chat (carpool)

Every carpool ride has a chat of its own: **the driver and whoever holds a seat on the ride**. Nobody creates it, joins it or leaves it. It is short lived: it ends with the ride, and Pick & Drop group chats are not affected.

**Finding it** (both open the chat if it was not open yet, so the rider finds it too):

| | |
|---|---|
| `GET /chat/rides` | Every open ride the caller drives or holds a seat on that somebody has booked. `data.groups[]` are Group objects with `kind: "ride"`, `rideId`, `name` (the route), `description` ("Departs …"), `unreadCount`, `lastMessage`. Busiest first |
| `GET /chat/ride?ride_id=` | One ride's chat in the shape of `GET /chat/group`: `group` and `members` (driver first). Only the driver sees numbers. Refused with a message when nobody has booked, the caller has no seat on it, or the ride is over |

Group objects now carry `kind` (`"service"` or `"ride"`), and `rideId` on a ride's. Service groups are as before.

**Sub accounts:** a parent acting as a child (`X-Sub-Account`) uses ride chats as that child, for the rides where the parent's number holds a booking made **under the child's name** (compared ignoring case and extra spaces). Book the seat with the child's exact name, otherwise only the parent is in the chat. A child whose name is not on any booking sees nothing.

**Using it:** exactly the group calls, with this `group.id`: `GET /chat/messages`, `POST /chat/message`, `POST /chat/read`, `DELETE /chat/message`, and the same `chat.message.new` / `chat.message.deleted` frames and pushes. Everybody, the driver too, can delete only their own messages. Everything else for groups (rename, delete, polls, templates, join, leave, add or remove people, linked shifts) is refused for a ride chat: hide those controls.

**When it ends:**
- The ride's end time passes, or the driver cancels the ride: the conversation is archived on the server and cannot be read again. Everyone in it gets `chat.group.ended`. Show "this ride has ended" and remove it from the list.
- A rider who cancels their seat loses the chat at once (reads and sends are refused; there is no frame for them).
- After a reconnect, `GET /chat/rides` is the truth: anything missing from it has ended.

**Done when:** a driver and two riders chat live on a booked ride, an outsider and a rider who cancelled get refusals, and when the ride ends all three apps drop the chat on their own.

## 11. Update 2026-12-16: send before the other side has opened, and the unread line

**Prompt for the frontend (Compose Multiplatform app):**

> Two chat changes, backend already live; no new endpoints.
>
> 1. **Carpool chat now exists from the first booking.** Before, a ride's chat was only created when someone opened it, so the driver or a rider could not write until the other had opened it. Now, as soon as a seat is booked, `GET /chat/rides` lists the chat for the driver and for every rider. Remove any "wait for the other person to open the chat" logic. Load `GET /chat/rides` when the app opens, on `chat.message.new` for a group you do not know yet (refetch the list) and on pull to refresh. Do not hide a ride chat because it has no messages. Shift/Pick & Drop group chats are unchanged: they exist from group creation, so if a send fails there, show the server's error text and report it.
> 2. **Unread line.** Opening a chat does not mark anything read. Every group object (`/chat/groups`, `/chat/rides`, `/chat/group`, `/chat/ride`) and `GET /chat/messages` now carry `lastReadSeq` and `firstUnreadSeq` (0 = nothing unread; both are the position before this call).
>    - On opening a chat, call `GET /chat/messages?group_id=`. If `firstUnreadSeq > 0`, insert a divider row "N unread messages" (N = `unreadCount` from the group object) directly above the message whose `seq == firstUnreadSeq`, and scroll to it. If that message is not in the newest page, page back with `before=` until it is.
>    - Keep the divider on screen while the chat stays open, even after you mark read. Messages arriving live while it is open go below, no new divider.
>    - Once the person has seen the unread messages (screen open and scrolled to the bottom, or the divider visible), call `POST /chat/read {groupId, seq: <newest seq>}` and set the list badge to 0. The next open has `firstUnreadSeq = 0` and no divider.
>    - Your own messages are never counted as unread and never get a divider.
>    - Same behaviour for ride chats and shift/service group chats, they share these calls.
