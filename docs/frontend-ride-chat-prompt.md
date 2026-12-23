# Backend change: carpool ride chat, and who may delete a message

You are updating the SathSawari mobile app (Android, Kotlin): the driver side and the passenger side, including parents acting as a sub account. The backend is on the `feature/shift-management` branch.

**The app is in production and in daily use.** Nothing existing is removed. Two endpoints and one socket event are new, group objects gain two fields, and one permission is tighter (section 5). Confirm with whoever gave you this prompt that the backend has been deployed before releasing.

The source of truth for request and response shapes is the Postman collection **SathSawari API** (`SathSawari-ShiftManagement.postman_collection.json`, regenerated), folder **19 · Ride Chat (Carpool)**, which has 9 requests with recorded responses and refusals (section 10 covers chat before booking). Folder 18 already documents the message calls and the `/ws/chat` socket this reuses. Book a seat in the passenger folder first, with the signed-in passenger's own number, before running folder 19.

---

## 1. What you are building

Every **carpool ride** (the ride board, not Pick & Drop shifts) gets a chat of its own: **the driver and everyone holding a seat on the ride.**

- Nobody creates it, joins it or leaves it. It opens by itself once someone has booked a seat.
- Text messages only, live over the existing `/ws/chat` socket, with the usual pushes.
- It is **short lived**. When the ride's end time passes, or the driver cancels the ride, the server archives the conversation and it can never be read again. Shift and Pick & Drop group chats are long term and are not affected.

## 2. Conventions

Same as the group chat prompt (`frontend-chat-prompt.md`): base path `{{base-url}}/api/v1`, `Authorization: Bearer <sessionId>`, responses `{code, message, data}`, a refusal is HTTP **400** and `message` is shown as it is, **401** means the session ended. Sub accounts send `X-Sub-Account: <childId>`.

## 3. Endpoints

| Call | Returns in `data` |
|---|---|
| `GET /chat/rides` | `groups[]`: every open ride the caller drives or holds a seat on that somebody has booked, busiest first |
| `GET /chat/ride?ride_id=` | `group` and `members[]`, the same shape as `GET /chat/group` |

Both open the chat if it is not open yet, so a rider finds a chat the driver has not opened. Neither is a "create" call, call them freely.

A ride chat's Group object has:

| Field | Value |
|---|---|
| `id` | use this as `groupId` in every message call |
| `kind` | `"ride"`. Group objects of services now carry `kind: "service"` too |
| `rideId` | the ride, only on a ride chat |
| `name` | the route, e.g. "bahria phase 4 → f-8" (locations are stored lowercase, display as given) |
| `description` | "Departs 2026-12-19 10:00:00" |
| `ownerId` | the ride's driver |
| `myStatus` | `owner` for the driver, `approved` for a rider |
| `memberCount`, `unreadCount`, `lastMessage` | as for groups |

`members[]`: the driver first (`owner: true, role: "driver"`), then riders. **Only the driver sees `mobile`.** Riders never see anybody's number.

`GET /chat/ride` is refused with a message when nobody has booked yet, when the caller has no seat on the ride, and when the ride is over. Show the message.

**Messages** are the group calls, using the ride chat's `group.id`: `GET /chat/messages`, `POST /chat/message`, `POST /chat/read`, `DELETE /chat/message`. Everything about them (paging, `clientMessageId`, the rate limit, catching up with `after=<seq>`) is as in the group chat prompt.

**Not available in a ride chat, hide these controls:** rename, delete group, add or remove members, join, leave, polls, templates, linked shifts. They are refused if called.

## 4. Live updates and ending

The same `/ws/chat` socket and the same `chat.message.new` and `chat.message.deleted` frames and pushes (`data.type: "chat_message"`, `data.groupId`). One new frame:

| `type` | `data` | What to do |
|---|---|---|
| `chat.group.ended` | `{groupId, rideId}` | The ride's chat is over. Remove it from the list. If it is open, show "This ride has ended" and disable the composer |

- The server sends it when the ride's end time passes and when the driver cancels the ride.
- A rider who cancels their own seat gets **no frame**: their next read or send is refused. Treat that refusal on a ride chat as "you are no longer in this chat" and close it.
- After every reconnect, call `GET /chat/rides`: anything missing from it has ended.
- Ignore unknown frame types, as before.

## 5. Who may delete a message (applies to every chat)

**Everybody can delete only their own messages, the owner of a service and the driver of a ride included.** Before this change the owner of a Pick & Drop service could delete anyone's message in a group. That no longer works and is refused (400, `operation not permitted`). So:

- Show "Delete" in the long press menu **only on the user's own messages** (`senderId` equals the acting user's id, which for a parent acting as a child is the child's id).
- Remove any "delete as owner" option from group chats.
- A deleted message still arrives as `deleted: true` with empty `text`: show "This message was deleted".

## 6. Sub accounts (parent acting as a child)

A child is in a ride chat when its parent's number holds a booking made **under the child's name** (compared ignoring case and extra spaces). Consequences for the booking screens:

- When a parent books a seat **for a child**, the name sent in the booking must be that child's exact name. Otherwise only the parent is in the chat.
- With `X-Sub-Account` set, `GET /chat/rides` shows only that child's rides, and messages go out under the child's name.
- A child whose name is on no booking, and a sibling, get a refusal.

## 7. Screens

1. **Entry point:** a "Ride chats" item, or a section at the top of the existing Groups screen, with a total unread badge. A booked rider sees it from the ride's detail screen, the driver from their ride's detail screen (show it only when the ride has at least one booking).
2. **List:** one row per chat: route as the title, "Departs …" below, last message, unread badge.
3. **Conversation:** the group conversation screen, minus polls, with the route and departure as the header and a member list (driver first) in the info sheet. Numbers only if `mobile` is present.
4. **Ended state:** as in section 4.

## 8. Refusals you will see (show as they are)

- `ride chat not found, it opens once somebody has booked a seat and closes when the ride is over`
- `group not found` (the chat ended, or you are not in it)
- `this is the chat of a ride, it cannot be changed this way`
- `operation not permitted` (deleting somebody else's message)
- `you are sending messages too quickly, wait a moment`

## 9. Done when

- A driver and two riders on a booked ride chat live, and an outsider and a rider who cancelled their seat get refusals.
- A parent acting as a child, booked under the child's name, chats as that child; a sibling cannot.
- When the ride ends or is cancelled, all open apps drop the chat on their own, and it is gone from the list after a reconnect.
- Nobody, owner and driver included, can delete another person's message in any chat, and the app no longer offers it.
- Existing group chats, shifts and notifications behave as before.

---

## 10. Chat before booking (kind `ride_inquiry`)

A passenger who has **not** booked a seat can open a private 1-to-1 chat with the ride's driver. The ride chat above (kind `ride`, driver + seat holders) is unchanged and still opens for riders the moment they book.

### Endpoints

| Call | Notes |
|---|---|
| `POST /chat/ride/inquiry` body `{"rideId": "<id>"}` | Creates the chat for (ride, caller) or returns the one that exists. Safe to call every time the user taps "Message driver". `data` is the shape of `GET /chat/ride`: `group` + `members[]` |
| `POST /chat/ride/inquiry/block` body `{"groupId": "<id>"}` | Driver only. Blocks that passenger **on that ride**. Idempotent. `data` is null |
| `GET /chat/rides` | Now also lists the inquiry chats the caller belongs to (the driver gets all of their rides' inquiries, a passenger their own), with `unreadCount`, `lastMessage`, `lastReadSeq`, `firstUnreadSeq` |
| `GET /chat/ride?ride_id=` | Unchanged for members. A signed-in caller with no seat who is not the driver gets `errorCode: "NOT_BOOKED"`: open the inquiry instead |
| `GET /chat/messages`, `POST /chat/message`, `POST /chat/read` | Work on an inquiry's `group.id`, for its two people only |

Group object of an inquiry: `kind: "ride_inquiry"`, `rideId`, `ownerId` (the driver), `passengerId`, `passengerName`, `driverName`, `myStatus` (`owner` for the driver, `approved` for the passenger), `memberCount: 2`, and `blocked: true` once blocked (absent otherwise). `name` is the **other** person's name: the driver sees the passenger's, the passenger sees the driver's. `members[]` is the driver then the passenger, with no phone numbers.

Request and response:

```json
POST /api/v1/chat/ride/inquiry
{ "rideId": "ed8de964-4b19-4001-8cb6-3a4b6f8cfd7e" }

{ "code": 200, "message": "Success", "data": {
  "group": { "id": "54e6f702-0c72-45cd-9cae-82e9aa258463", "name": "Hamza Driver",
    "description": "Departs 2026-12-24 10:00:00", "ownerId": "ebe46419-...", "kind": "ride_inquiry",
    "rideId": "ed8de964-...", "passengerId": "89beeb90-...", "passengerName": "Sana Rider",
    "driverName": "Hamza Driver", "myStatus": "approved", "memberCount": 2,
    "unreadCount": 0, "lastReadSeq": 0, "firstUnreadSeq": 0, "createdAt": "2026-12-21T13:28:12+05:00" },
  "members": [ { "userId": "ebe46419-...", "name": "Hamza Driver", "role": "driver", "owner": true },
               { "userId": "89beeb90-...", "name": "Sana Rider", "role": "passenger", "owner": false } ] } }
```

### Refusals

HTTP 400 as usual, with the `message` to show and a new **`errorCode`** field (present only on these refusals, absent everywhere else):

```json
{ "code": 400, "message": "you are the driver of this ride", "data": null, "errorCode": "OWN_RIDE" }
```

| `errorCode` | When | App should |
|---|---|---|
| `RIDE_NOT_FOUND` | no such ride (also `GET /chat/ride` for a ride nobody booked, or one that is over) | show the message |
| `RIDE_CLOSED` | the ride has started, finished or was cancelled | hide the "Message driver" button |
| `OWN_RIDE` | the caller is the ride's driver | never offer it |
| `ALREADY_BOOKED` | the caller holds a seat | open the normal ride chat (`GET /chat/ride`) |
| `BLOCKED` | the driver blocked this passenger on this ride (also returned by `POST /chat/message` in that chat) | show the message; the chat is read-only |
| `RATE_LIMITED` | more than 10 **new** inquiry chats by this passenger in 24 h (archived ones count). Re-opening an existing chat is never limited | show the message |
| `NOT_BOOKED` | `GET /chat/ride` by a signed-in caller with no seat who is not the driver | call `POST /chat/ride/inquiry` |

Other refusals (invalid id, outsider reading a chat they are not in, polls/templates/rename/join/leave on an inquiry) keep the plain 400 with no `errorCode`.

### Rules

- Text and system messages only. Polls, templates, shifts, join, leave, rename and member edits are refused, as for kind `ride`. Everybody can delete only their own message.
- **Booking** keeps the inquiry chat and posts the system message `"Seat booked"` into it (`kind: "system"`, pushed to nobody, delivered on the socket). The passenger now also has the ride chat, so both appear in `GET /chat/rides`, as two different groups.
- **Ride end or cancel** archives inquiry chats exactly like ride chats: `chat.group.ended` is sent to both people and the chat leaves `GET /chat/rides`.
- **Block** is for that ride only and does not stop the passenger booking. After it: sending in that chat is refused (`BLOCKED`), reading still works, and `POST /chat/ride/inquiry` returns `BLOCKED`. Both people get `chat.group.updated` (re-read the group to see `blocked: true`).

### Socket and push

Same events as ride chats, delivered to the two people only. The socket has no read-receipt or presence frames for any chat kind, so there are none here either: `chat.message.new` (the message view, `groupId` is the inquiry), `chat.message.deleted`, `chat.group.updated`, `chat.group.ended` (`{groupId, rideId}`).

Push for a new inquiry message (to the other person only, notification title is the sender's name, body `"<name>: <text>"`), `data` keys:

```json
{ "groupId": "54e6f702-...", "messageId": "c7475579-...", "rideId": "ed8de964-...",
  "kind": "ride_inquiry", "senderName": "Sana Rider" }
```
