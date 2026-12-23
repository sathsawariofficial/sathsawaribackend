# Backend change: chat with the driver before booking a carpool seat

You are updating the SathSawari mobile app (Android, Kotlin): passenger side and driver side, parents acting as a sub account included. The backend is on the `feature/shift-management` branch. **The app is in production.** Nothing existing is removed or changed in shape: two endpoints are new, group objects gain a few optional fields, and error responses gain an optional `errorCode`. Confirm with whoever gave you this prompt that the backend is deployed before releasing.

Source of truth for shapes: Postman collection **SathSawari API** (`SathSawari-ShiftManagement.postman_collection.json`, regenerated), folder **19 · Ride Chat (Carpool)**, requests *Ask The Driver Before Booking*, *Block Passenger In Inquiry Chat*, *Inquiry Chats In The List* and *Open Ride Chat* (new NOT_BOOKED example), all with recorded responses. Message calls and the `/ws/chat` socket are as in `frontend-chat-prompt.md`.

## 1. What to build

On a carpool ride the passenger has not booked, add a **"Message driver"** action. It opens a private 1-to-1 chat with the ride's driver (`kind: "ride_inquiry"`). The existing ride chat (`kind: "ride"`, driver + seat holders) is unchanged and still opens by itself when a seat is booked.

Conventions as before: `{{base-url}}/api/v1`, `Authorization: Bearer <sessionId>`, envelope `{code, message, data}`, refusal = HTTP 400 with `message` shown as is, `X-Sub-Account` for children.

## 2. Endpoints

| Call | Notes |
|---|---|
| `POST /chat/ride/inquiry` `{"rideId": "<id>"}` | Creates the chat for (ride, caller) or returns the existing one. Call it every time the user taps "Message driver". `data` = `{group, members[]}`, same as `GET /chat/ride` |
| `POST /chat/ride/inquiry/block` `{"groupId": "<id>"}` | Driver only. Blocks that passenger **on that ride only**. Idempotent. `data` null |
| `GET /chat/rides` | Now also returns the inquiry chats the caller is in (driver: all inquiries on their rides; passenger: their own), with `unreadCount`, `lastMessage`, `lastReadSeq`, `firstUnreadSeq` |
| `GET /chat/ride?ride_id=` | Unchanged for members. For a signed-in caller with no seat who is not the driver: `errorCode: "NOT_BOOKED"` |
| `GET /chat/messages`, `POST /chat/message`, `POST /chat/read` | Use the inquiry's `group.id`. Only its two people may call them |

Group object of an inquiry: `kind: "ride_inquiry"`, `rideId`, `ownerId` (driver), `passengerId`, `passengerName`, `driverName`, `myStatus` (`owner` for the driver, `approved` for the passenger), `memberCount: 2`, `blocked: true` once blocked (absent otherwise). **`name` is the other person's name** (driver sees the passenger's, passenger sees the driver's). `members[]` is driver then passenger, no phone numbers.

```json
POST /api/v1/chat/ride/inquiry
{ "rideId": "ed8de964-4b19-4001-8cb6-3a4b6f8cfd7e" }

{ "code": 200, "message": "Success", "data": {
  "group": { "id": "54e6f702-...", "name": "Hamza Driver", "description": "Departs 2026-12-24 10:00:00",
    "ownerId": "ebe46419-...", "kind": "ride_inquiry", "rideId": "ed8de964-...",
    "passengerId": "89beeb90-...", "passengerName": "Sana Rider", "driverName": "Hamza Driver",
    "myStatus": "approved", "memberCount": 2, "unreadCount": 0, "lastReadSeq": 0, "firstUnreadSeq": 0,
    "createdAt": "2026-12-21T13:28:12+05:00" },
  "members": [ { "userId": "ebe46419-...", "name": "Hamza Driver", "role": "driver", "owner": true },
               { "userId": "89beeb90-...", "name": "Sana Rider", "role": "passenger", "owner": false } ] } }
```

## 3. Errors: new optional `errorCode`

```json
{ "code": 400, "message": "you are the driver of this ride", "data": null, "errorCode": "OWN_RIDE" }
```

`errorCode` appears only on these refusals; every other error is unchanged. Switch on it, show `message`.

| errorCode | When | App does |
|---|---|---|
| `RIDE_NOT_FOUND` | no such ride (`GET /chat/ride` also, for an over or never-booked ride) | show message |
| `RIDE_CLOSED` | ride started, finished or cancelled | hide "Message driver" |
| `OWN_RIDE` | caller is the driver | never offer it |
| `ALREADY_BOOKED` | caller holds a seat | open the normal ride chat via `GET /chat/ride` |
| `BLOCKED` | driver blocked this passenger on this ride; also returned by `POST /chat/message` in that chat | show message, chat becomes read-only |
| `RATE_LIMITED` | more than 10 **new** inquiry chats in 24 h (archived ones count). Re-opening an existing chat is never limited | show message |
| `NOT_BOOKED` | `GET /chat/ride`, caller has no seat and is not the driver | call `POST /chat/ride/inquiry` instead |

## 4. Behaviour

- Text and system messages only. Polls, templates, shifts, join, leave, rename and member edits are refused (plain 400, no `errorCode`). Everybody deletes only their own messages.
- **Booking** keeps the inquiry chat and posts a system message `"Seat booked"` (`kind: "system"`, delivered on the socket, no push). The new rider then has two chats for the ride (inquiry and ride chat); both are in `GET /chat/rides`. Render system messages as centred notices.
- **Ride end or cancel** archives inquiry chats like ride chats: both people get `chat.group.ended` `{groupId, rideId}`; drop the chat. After reconnect, `GET /chat/rides` is the truth.
- **Block** (driver, in the inquiry chat's menu): sending is refused with `BLOCKED`, reading still works, and `POST /chat/ride/inquiry` returns `BLOCKED`. It does not stop booking. Both people get `chat.group.updated`; re-read the group to see `blocked: true`.

## 5. Socket and push

Same events as ride chats, to the two people only: `chat.message.new` (message view, `groupId` = the inquiry), `chat.message.deleted`, `chat.group.updated`, `chat.group.ended`. **There are no read-receipt or presence frames for any chat kind**, so do not wait for them; `POST /chat/read` is how unread is tracked.

Push for a new inquiry message goes to the other person only; title is the sender's name, body `"<name>: <text>"`, data:

```json
{ "groupId": "54e6f702-...", "messageId": "c7475579-...", "rideId": "ed8de964-...",
  "kind": "ride_inquiry", "senderName": "Sana Rider" }
```

Route the tap to the inquiry chat by `groupId`.

## 6. Screens

- Ride details (passenger, not booked, ride open, not own ride): "Message driver" button → `POST /chat/ride/inquiry` → open the chat. Branch on `errorCode` per section 3.
- Chats list: show `kind: "ride_inquiry"` rows with `name` as the title, the route in the subtitle, an unread badge, and a "Before booking" tag.
- Driver: inquiries appear in the same list; a Block action in the chat menu; a read-only banner when `blocked`.

## 7. Done when

- An unbooked passenger can message the driver; the driver replies live and by push; asking again opens the same chat.
- Every error code above shows the right behaviour; NOT_BOOKED from `GET /chat/ride` falls through to the inquiry.
- Booking posts "Seat booked" and the rider ends up with both chats; ride end removes both on every open app.
- Blocked passenger cannot send or reopen, can still read and still book.
- Existing ride, group and shift chats behave as before.
