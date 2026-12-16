# Backend change: carpool ride chat, and who may delete a message

You are updating the SathSawari mobile app (Android, Kotlin): the driver side and the passenger side, including parents acting as a sub account. The backend is on the `feature/shift-management` branch.

**The app is in production and in daily use.** Nothing existing is removed. Two endpoints and one socket event are new, group objects gain two fields, and one permission is tighter (section 5). Confirm with whoever gave you this prompt that the backend has been deployed before releasing.

The source of truth for request and response shapes is the Postman collection **SathSawari API** (`SathSawari-ShiftManagement.postman_collection.json`, regenerated), folder **19 · Ride Chat (Carpool)**, which has 6 requests with recorded responses and refusals. Folder 18 already documents the message calls and the `/ws/chat` socket this reuses. Book a seat in the passenger folder first, with the signed-in passenger's own number, before running folder 19.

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
