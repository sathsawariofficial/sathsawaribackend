# Backend changes: trip tracking, shift announcements, passenger fees and driver payments, withdrawing requests, dashboards, app-reported fixes

You are updating the SathSawari mobile app (driver side, including service owners, and passenger side) to match backend changes on the `feature/shift-management` branch. None of this is in production yet, so you can change screens and models freely. The old endpoints listed in section 2 are gone, so remove every use of them.

This prompt covers eight changes. **Part A**, sections 1–10 (14 Oct): trip tracking and shift announcements. **Part B**, sections 11–18 (16 Oct): passenger fees and driver payments. Part B only adds endpoints and changes nothing that already exists, so if Part A is already built, start at section 11. **Part C**, sections 19–24 (16 Oct, after a full QA pass): fixes that add refusals and one push type and correct a few ride share responses. If Parts A and B are already built, start at section 19. **Part D**, sections 25–29 (19 Oct): anything sent for approval can be taken back until it is decided, which fixes a driver being unable to withdraw a request to join with vehicles only. If Parts A–C are already built, start at section 25. **Part E**, sections 30–36 (20 Oct): the Dashboard tab, one dashboard for every driver and one for Pick & Drop owners, where every item comes with the actions that resolve it. It only adds endpoints, and it stands on its own: if Parts A–D are built, start at section 30, or paste Part E alone. **Part F**, sections 37–42 (21 Oct): answers to four issues the app reported (ride code exposure, 403 after adding a role, place search, fee status with no fee). If Parts A–E are built, start at section 37. **Part G**, sections 43–48 (27 Oct): the verified badge for drivers. It only adds endpoints and fields, and it stands on its own: start at section 43, or paste Part G alone. **Part H**, sections 49–53 (27 Oct): share links for shifts, shift requests and Pick & Drop services. It only adds fields and three open links, and it stands on its own: start at section 49, or paste Part H alone. **Part I**, sections 54–60 (29 Oct): the admin console's missing backend: admin roles and permissions, audit log, complaints, broadcast history and scheduling, server side settings. It adds endpoints and one login field, and it stands on its own: start at section 54, or paste Part I alone. **Part J**, sections 61–66 (29 Oct): profile and vehicle pictures, editing a ride until 30 minutes before it starts, editing basic info, and changing the mobile number with an otp. It only adds endpoints and fields (and lets vehicle registration take a form), and it stands on its own: start at section 61, or paste Part J alone. **Part L**, section 74 (1 Dec): the driver marks passengers absent or present, ahead of the day or during the trip, and the owner and the driver see who is absent and who marked them. It adds one endpoint and two response fields, and it stands on its own: start at section 74, or paste Part L alone.

The source of truth for request and response shapes is the Postman collection **SathSawari API** (`SathSawari-ShiftManagement.postman_collection.json`). Every request in it carries real recorded responses: the success, and each refusal that proves a rule. Section 9 explains how to run it.

---

## 1. What changed, in one minute

- **Trips are tracked live.** A shift repeats on its days (for example Mon–Fri, 07:00–08:00), and each day it runs is a **trip**. The driver presses **Start**, then marks each stop **Reached** in route order. The last stop completes the trip.
- **Passengers are told as it happens.** When the trip starts, everybody travelling is told. When a stop is reached, its passengers are told the driver has arrived, and the passengers of the next stop with somebody waiting are told the driver is coming to them next. The owner is told when the trip starts and when it ends.
- **Trips nobody finished are closed.** Two hours after a trip's scheduled end, a trip that was never started becomes `missed`, and one that was started but not finished is completed automatically (`autoCompleted: true`). The owner is told either way.
- **New trip lists.** Drivers list the trips they drive. Owners list their service's trips day by day. Passengers list the trips they are on. Each list filters by status: upcoming (`scheduled`), current (`in_transit`), `completed` and `missed`.
- **Shift announcements.** The owner, or the shift's driver, can post a message to everybody on a shift. Announcements are kept, and returned with the shift detail and the trip detail in their own section.
- **Notifications carry their type.** Every Pick & Drop and shift push now carries `data.type`, so the app can open the right screen without reading the title.

---

## 2. Breaking changes (remove these)

| Removed | Use instead |
|---|---|
| `POST /api/v1/shift/location` (driver update) | `POST /api/v1/shift/announcement` |
| `GET /api/v1/shift/occurrences` | `GET /api/v1/shift/service/trips`. The list key is now `trips` (was `occurrences`). It is owner-only; a driver uses `GET /api/v1/shift/trips`. |
| `GET /api/v1/shift/attendance?shift_id=&date=` | `GET /api/v1/shift/trip?shift_id=&date=`. Attendance is in `stops[].passengers[]`. |
| `GET /api/v1/passenger/shift/attendance?shift_id=&date=` | `GET /api/v1/passenger/shift/trip?shift_id=&date=` |
| `GET /api/v1/passenger/shift/history` (travel history) | `GET /api/v1/passenger/shift/trips?status=completed` (and `missed`, or `all`). Field renames: `attendance` → `myAttendance`, `tripStatus` → `status`. The full `route` is no longer on list items; open the trip detail for it. |
| Notification type `shift_driver_update` | Gone. See section 6. |

Unchanged endpoints with changed behaviour:
- `PATCH /api/v1/passenger/shift/attendance` (mark absent or present) is now refused as soon as the driver starts the trip, even before its scheduled time. The refusal is `This trip has already started`.
- `GET /api/v1/shift/detail` and `GET /api/v1/passenger/shift/detail` now also return `announcements` and `announcementPages`.
- `POST /api/v1/passenger/shift/rating` is accepted as soon as the driver starts the trip. Before, it was only accepted from the scheduled start time.

---

## 3. Conventions (unchanged, for reference)

- Base path `{{base-url}}/api/v1`. Auth header: `Authorization: Bearer <sessionId>`.
- Every response is `{ "code": 200, "message": "...", "data": { ... } }`.
- A refused action is HTTP **400** with a human-readable `message`, for example `{ "code": 400, "message": "This trip is already under way", "data": null }`. **Show `message` to the user as it is.** HTTP 401 means the session is invalid; HTTP 403 means the wrong role, or a bad `X-Sub-Account`.
- Lists take `page` (1-based) and return `totalPages`, which is at least 1 even when the list is empty. The page size is 10.
- **Pakistan time (UTC+5) everywhere.** `date` is `YYYY-MM-DD`. `startTime`, `endTime` and a stop's `time` are `HH:MM` in 24-hour PKT. Timestamps (`startedAt`, `completedAt`, `reachedAt`, `markedAt`, `createdAt`) are RFC 3339 with offset, for example `2026-10-14T10:55:14.29+05:00`.
- A shift's name is its vehicle number, so `shiftName` is a plate like `LEA-1234`.
- **Sub accounts:** every `/api/v1/passenger/...` endpoint below accepts `X-Sub-Account: <subAccountId>` so a parent acts as their child.

---

## 4. Data model

### 4.1 Trip status

| `status` | Meaning | Who changes it |
|---|---|---|
| `scheduled` | Upcoming, not started yet | Created by the server ahead of the day |
| `in_transit` | The driver started it and is marking stops | Driver: Start |
| `completed` | The driver reached the last stop, or the system closed it (`autoCompleted: true`) | Driver: last stop, or the system |
| `missed` | Nobody started it by 2 hours after its scheduled end | System |

Stop status (per stop of a trip): `pending` (not reached yet), `reached`, or `skipped` (the driver went past it with nobody travelling from it).

Attendance (per passenger per trip): `present` (the default) or `absent`.

### 4.2 `TripSummary`: list items, and `trip` inside the trip detail

| Field | Type | Notes |
|---|---|---|
| `occurrenceId` | string | The trip's id |
| `shiftId` | string | A trip is addressed by `shiftId` + `date` |
| `shiftName` | string | Vehicle number |
| `serviceId`, `serviceName` | string | |
| `date` | `YYYY-MM-DD` | |
| `startTime`, `endTime` | `HH:MM` | Scheduled times |
| `driverId`, `driverName`, `driverMobile` | string | `driverMobile` is visible to passengers too, so you can show a call button |
| `vehicleNumber` | string | |
| `status` | string | See 4.1 |
| `startedAt`, `completedAt` | timestamp or `null` | |
| `autoCompleted` | bool | `true` when the system completed it |
| `stopCount` | int | Number of stops on the route |
| `reachedSequence` | int | The last stop the driver reached; `0` before the first |
| `reachedStop` | `RouteStop` or `null` | That stop |
| `nextStop` | `RouteStop` or `null` | Only while `scheduled`/`in_transit`. It is the next stop with a passenger travelling from it, or the last stop when nobody is left to pick up. |
| `presentCount`, `absentCount` | int | Attendance on this trip |
| `myStop` | object | **Passenger lists only.** Use `locationSequence`, `location` and `time`; ignore the empty `passengerId`/`passengerName`. |
| `myAttendance` | `present` or `absent` | Passenger lists only |
| `myRating` | int | Passenger lists only; `0` means not rated yet |

`RouteStop` = `{ "sequence": 1, "location": "Gulberg Greens", "lat": 33.618, "lng": 73.156, "time": "10:57" }`

### 4.3 `TripDetailResponse`

```json
{
  "trip": { "...TripSummary..." },
  "stops": [
    {
      "sequence": 1, "location": "Blue Area", "lat": 33.71, "lng": 73.06, "time": "10:59",
      "status": "reached", "reachedAt": "2026-10-14T10:55:14.42+05:00",
      "passengers": [
        { "passengerId": "001b…", "passengerName": "Bilal", "passengerMobile": "+923401055084",
          "locationSequence": 1, "location": "Blue Area", "time": "10:59",
          "status": "present", "markedAt": null }
      ]
    },
    { "sequence": 2, "location": "G-11 Markaz", "time": "11:00", "status": "skipped", "reachedAt": "…", "passengers": [] },
    { "sequence": 3, "location": "F-8 Markaz", "time": "11:01", "status": "reached", "reachedAt": "…", "passengers": [ "…" ] },
    { "sequence": 4, "location": "Roots School F-8", "time": "11:03", "status": "pending", "reachedAt": null, "passengers": [] }
  ],
  "announcements": [ "…AnnouncementItem, newest first, first page only…" ],
  "announcementPages": 1
}
```

- `stops` is always the whole route, in order. A stop's `passengers` are the people who travel from it that day, with their `status` (present or absent).
- `passengerMobile` is **only** in the owner and driver views. In the passenger view it is omitted, and the caller's own entry has `"isMe": true`.

### 4.4 `AnnouncementItem`

```json
{ "id": "87e2…", "message": "I will be five minutes late tomorrow",
  "authorId": "7791…", "authorName": "Second Driver", "authorRole": "driver",
  "createdAt": "2026-10-14T10:55:11.01+05:00" }
```
`authorRole` is `owner` or `driver`. When the owner drives their own shift, it is `owner`.

---

## 5. Endpoints

### 5.1 Driver: drive a trip (driver token)

**Start the trip.** `POST /api/v1/shift/trip/start`
```json
{ "shiftId": "af0a64b1-…" }
```
- Starts the shift's trip that is due now. Send only `shiftId`; the server finds the trip, even tomorrow's when it starts just after midnight.
- The trip can be started from **60 minutes before** its start time until it is closed, 2 hours after its end time.
- The response is a full **`TripDetailResponse`** (message `Trip started successfully`). Render it directly; there is no need to fetch again.

**Mark a stop reached.** `POST /api/v1/shift/trip/reached`
```json
{ "shiftId": "af0a64b1-…", "sequence": 1 }
```
- Stops are marked in route order. A stop where nobody is travelling that day may be gone past; it becomes `skipped`. A stop where a passenger is `present` must be reached before any later stop.
- Reaching the **last** stop completes the trip.
- The response is a full **`TripDetailResponse`** (message `Stop reached successfully`).

**Trip detail.** `GET /api/v1/shift/trip?shift_id=…&date=YYYY-MM-DD`
- Readable by the service owner, the driver of that trip, and the owner of the vehicle (a member who joined with vehicles only).
- `date` can be any past day with a trip, or up to 90 days ahead.

**My trips (the ones I drive).** `GET /api/v1/shift/trips?status=&date=&shift_id=&page=1` → `{ "totalPages": 1, "trips": [TripSummary…] }`

### 5.2 Owner: follow the service (driver token, service owner)

**Trips by day.** `GET /api/v1/shift/service/trips?date=YYYY-MM-DD&status=&shift_id=&service_id=&page=1` → `{ "totalPages", "trips": [TripSummary…] }`
- Pass `date` for a day view; the trips come in the order they run. Use `status` for the filter chips.
- Without `service_id` it reads the owner's active service, or the last one they ran if it has been disabled. Use `service_id` for an older service (its id is in `pastServices` on `GET /api/v1/pickdrop`).
- Trip detail: `GET /api/v1/shift/trip` (5.1). The owner reads it but cannot start or mark a trip unless they are its driver.
- An owner cannot delete a shift while one of its trips is under way (`400 This shift has a trip under way, it can be deleted once the trip ends`). Show the message; the delete works once the driver finishes the trip.

### 5.3 Passenger (passenger token, `X-Sub-Account` allowed)

**My trips.** `GET /api/v1/passenger/shift/trips?status=&date=&shift_id=&page=1` → `{ "totalPages", "trips": [TripSummary + myStop, myAttendance, myRating] }`
- This is also the passenger's **travel history**. It survives leaving a service and the shift being deleted.

**Trip detail.** `GET /api/v1/passenger/shift/trip?shift_id=…&date=…` returns `TripDetailResponse`. Other passengers are shown by name only, and the caller's own entry has `isMe: true`.

**Mark absent or present (unchanged).** `PATCH /api/v1/passenger/shift/attendance` `{ "shiftId", "date", "status": "absent" | "present" }`. Allowed until the trip starts, meaning the driver starts it or its start time passes, whichever comes first, and at most 90 days ahead.

### 5.4 Trip list parameters (all three lists)

| Param | Values | Default |
|---|---|---|
| `status` | `scheduled`, `in_transit`, `completed`, `missed`, `all` | `all` |
| `date` | `YYYY-MM-DD`, up to 90 days ahead; past days allowed | none |
| `shift_id` | a shift id | none |
| `page` | 1… | 1 |

Ordering:
- With `date`: the day in the order the trips run.
- Without `date`: `scheduled` and `in_transit` come soonest first; `completed`, `missed` and `all` come newest first.
- Without `date`, a list reaches at most one week ahead. Use `date` to look further.

### 5.5 Announcements

**Post.** `POST /api/v1/shift/announcement` (driver token) `{ "shiftId": "…", "message": "No service on Friday, the school is closed" }` → `{ "announcementId": "…", "recipients": 2 }`
- Allowed for the **service owner** and the **shift's driver**. The message is 1–500 characters with no `<` or `>`, and the shift must be active.
- It is pushed to every passenger on the shift (travelling that day or not). It also goes to the driver when the owner posts, or to the owner when the driver posts, and to nobody twice when they are the same person.

**Read.**
- Owner, driver or vehicle owner: `GET /api/v1/shift/announcements?shift_id=…&page=1`
- Passenger: `GET /api/v1/passenger/shift/announcements?shift_id=…&page=1`
- Both return `{ "totalPages", "announcements": [AnnouncementItem…] }`, newest first.
- The first page is also embedded in both shift detail endpoints and both trip detail endpoints (`announcements`, `announcementPages`). Use the list endpoint for **Load more**.

---

## 6. Push notifications

Each push has a title and a body (the `message`), plus `data`. **All `data` values are strings**, so parse `stopSequence` as an int.

| `data.type` | Title | Sent to | When | Extra `data` keys |
|---|---|---|---|---|
| `shift_trip_started` | Trip Started | Every passenger travelling (except those at the first stop with passengers, see the next row), and the owner | Driver starts the trip | `occurrenceDate` |
| `shift_stop_next` | Driver On The Way | Passengers of the next stop with someone travelling (on start: the first such stop) | Start, and each reached stop | `occurrenceDate`, `stopSequence` (their stop) |
| `shift_stop_reached` | Driver Has Arrived | Passengers of the stop just reached | Stop reached | `occurrenceDate`, `stopSequence` |
| `shift_trip_completed` | Trip Completed | Owner | Last stop reached, or the system completed it | `occurrenceDate` |
| `shift_trip_missed` | Trip Missed | Owner | The system closed a trip nobody started | `occurrenceDate` |
| `shift_announcement` | Shift Announcement | Passengers on the shift, plus the driver or owner (see 5.5) | Announcement posted | `announcementId` |

- Every row also carries `shiftId` and `serviceId`.
- The owner is never sent a trip push about a trip they drove themselves.
- Example bodies:
  - `Second Driver has reached your stop F-8 Markaz, shift PD-105508B, vehicle PD-105508B.`
  - `Second Driver has left Blue Area and is coming to your stop F-8 Markaz next, shift PD-105508B, vehicle PD-105508B.`
  - `Owner Driver, owner of Islamabad School Run, about the shift PD-105508A: No service on Friday, the school is closed`

`data.type` is now present on **every** Pick & Drop and shift notification, so route on it:
- Pick & Drop types: `pickdrop_request`, `pickdrop_decision`, `pickdrop_update`.
- Shift types: `shift_created`, `shift_updated`, `shift_deleted`, `shift_assigned`, `shift_passenger`, `shift_absence`, `shift_reminder`, plus the six above.

**Sub accounts:** a push for a parent's sub account has the sub account's name in front of the title (`Zainab: Driver Has Arrived`) and `data.subAccountId`. Switch to that sub account (send `X-Sub-Account`) before opening the screen.

**Inbox:** `GET /api/v1/user/notifications` returns the same items, `{ id, userId, userType, title, message, data, createdAt }`, with `data.type` filled in.

Suggested tap actions:
- Trip types → the trip screen for `shiftId` + `occurrenceDate` (driver, owner or passenger view by role).
- `shift_announcement` → the shift detail, scrolled to the Announcements section.
- `shift_trip_missed` and `shift_trip_completed` (owner) → the owner's trips-by-day for `occurrenceDate`.

---

## 7. Screens and behaviour

### 7.1 Driver app: driver

1. **Trips tab** using `GET /shift/trips`: segments **Upcoming** (`scheduled`), **Current** (`in_transit`), **Completed** and **Missed**. Each row shows the date, times, shift/vehicle, service, status chip, progress (`reachedSequence`/`stopCount`), next stop, and `presentCount` (with absences).
2. **Trip screen** using `GET /shift/trip`:
   - Header: shift/vehicle, service, date, scheduled times, status chip, and `startedAt`/`completedAt`.
   - **Start trip**, shown while `scheduled`. Call it and show the server's message on refusal. A friendly hint is fine (“available from 06:00”), but **don't block on the client clock**; the server decides.
   - **Stops timeline**: each stop shows its time, a status chip (pending/reached/skipped with `reachedAt`) and its passengers (name, present/absent, a call button from `passengerMobile`).
   - **Reached** button: on the stop `trip.nextStop` points to. Also allow it on any later stop when every stop in between has no `present` passenger; that is the skip. If the server refuses, show its message.
   - After each action, re-render from the returned `TripDetailResponse`.
   - When `status` becomes `completed`, show a done state and disable the actions.
3. **Shift detail**: the existing content, plus an **Announcements** section (list, Load more, and a composer for shifts they drive).

### 7.2 Driver app: owner (a driver who owns the service)

1. **Trips by day** using `GET /shift/service/trips?date=`: a date picker (default today), status filter chips (All / Upcoming / Current / Completed / Missed), and rows like the driver's plus the driver's name.
   - Show `autoCompleted` as “closed automatically”.
   - Show `missed` as a warning.
2. **Trip screen** in read-only mode for trips they don't drive. If the owner is the trip's driver (`trip.driverId` equals their own id), show the driver actions.
3. **Shift detail**: an **Announcements** section with a composer, on every shift of the service.

Owners who drive see their own trips under the driver Trips tab too.

### 7.3 Passenger app

1. **My trips** using `GET /passenger/shift/trips`: **Upcoming** / **Current** / **Completed** / **Missed**. Each row shows date and times, shift/vehicle, driver, my stop (`myStop.location` at `myStop.time`), my attendance, and the status.
2. **Live trip screen** using `GET /passenger/shift/trip`, with a progress timeline of all stops, my stop highlighted (`isMe`) and banners:
   - `trip.status == scheduled`: “Trip starts at {startTime}; be at {myStop.location} by {myStop.time}”.
   - `in_transit` and `nextStop.sequence == myStop.locationSequence`: “Driver is coming to your stop next”.
   - `in_transit` and `reachedStop.sequence == myStop.locationSequence`: “Driver has arrived at your stop”.
   - `reachedSequence > myStop.locationSequence`: “Picked up / passed your stop”.
   - `completed` or `missed`: a final state.
3. **Mark absent / present** (existing PATCH): offer it only while the trip is `scheduled` and its start time has not passed, and still handle the refusal.
4. **Rate the driver** (existing `POST /passenger/shift/rating`): offer it on completed trips where `myAttendance == present` and `myRating == 0`.
5. **Shift detail**: a read-only **Announcements** section with Load more.
6. Everything works under a sub account with `X-Sub-Account`.

### 7.4 Keeping screens fresh

There is no live socket for trips. Use pushes as the trigger, plus light polling:
- When a trip push arrives for the trip on screen, refetch it.
- While a trip screen shows an `in_transit` trip and the app is in the foreground, poll its trip detail every 20–30 seconds.
- Refetch lists when a tab gains focus, and on pull-to-refresh.

---

## 8. Refusal messages you will see (shown as-is)

| Action | `message` |
|---|---|
| Start, not the driver | `You are not the driver of this shift` |
| Start, too early | `This trip can be started from Friday 2026-10-16 07:00` (or just `07:00` when it's today) |
| Start, already started | `This trip is already under way` |
| Start, driver busy | `You are still on the trip of the shift PD-105508B, finish it first` |
| Start, van busy | `Vehicle PD-105508B is still on the trip of the shift PD-105508A, it has to be finished first` |
| Start or reach, trip over | `This trip is already completed`, `This trip was never started and has been closed as missed` |
| Start, shift does not run today | `This shift does not run on 2026-10-14` |
| Reach, before start | `This trip has not been started, start it first` |
| Reach, skipping a waiting passenger | `Mark stop 1 (Gulberg Greens) first, 1 passenger(s) travel from it today` |
| Reach, going back | `Stop 1 has already been passed, a trip only moves forward` |
| Reach, bad stop | `sequence, the route has 2 stop(s) is invalid` |
| Trip detail, not allowed | `Operation is not permitted` (owner/driver side), `You are not a passenger of this shift` (passenger side) |
| Trip detail, no trip that day | `This shift does not run on 2026-10-15` |
| Lists, too far ahead | `Trips can be looked up at most 90 days ahead` |
| Lists, bad status | `status, use scheduled, in_transit, completed, missed or all is invalid` |
| Owner list, not an owner | `Only the owner of a Pick & Drop service can do this` |
| Announcement, not allowed | `Only the owner or the driver of this shift can make an announcement` |
| Announcement, empty or markup | `Message is missing`, `Message cannot contain < or >` |
| Announcements, passenger not on shift | `You are not a passenger of this shift` |
| Mark absent after the start | `This trip has already started` |
| Delete a shift, a trip under way | `This shift has a trip under way, it can be deleted once the trip ends` |

---

## 9. Postman collection

- **File:** `SathSawari-ShiftManagement.postman_collection.json` (collection **SathSawari API**), in the backend repository root. On the developer machine that is `/home/raotalha/Code/PersonalCode/sathsawaribackend/SathSawari-ShiftManagement.postman_collection.json`. It uses the same environment as before: `base-url` and `open_token`. Run the folders top to bottom; ids chain through test scripts.
- **5 · Shifts · Owner** (new and changed requests):
  - **Create Today's Shift**: its pre-request script sets `today`, `today_dow` and `trip_t1`–`trip_t3` (5, 10 and 20 minutes from now, PKT), and it saves `shift_today_id`.
  - **Make An Announcement**
  - **Trips By Day** (`/shift/service/trips`)
- **6 · Shifts · Driver**: **Make An Announcement**, **Announcements Of A Shift**, **Start Trip**, **Mark Stop Reached**, **Trip Detail**, **My Trips**.
- **7 · Shifts · Passenger**: **Shift Announcements**, **My Trips**, **Trip Detail**. The old Travel History and Trip Attendance requests are gone.
- **Live run:** to drive a trip live, run Create Today's Shift, then in folder 6 Start Trip, then Mark Stop Reached with `sequence` 1, 2 and 3. Open folder 7's Trip Detail as the passenger between steps.
- Each request lists the real recorded examples, success and refusals. Use them as fixtures.

---

## 10. Done when

- [ ] No call remains to `/shift/location`, `/shift/occurrences`, `GET /shift/attendance`, `GET /passenger/shift/attendance` or `/passenger/shift/history`.
- [ ] The driver can see Upcoming/Current/Completed/Missed trips, start a trip, mark stops (including skipping empty ones) and finish it, and refusals show the server message.
- [ ] The owner sees the service's trips by day with status filters, and opens any trip read-only.
- [ ] The passenger sees Upcoming/Current/Completed/Missed trips and a live trip screen that updates on push and while polling.
- [ ] Shift detail (all roles) has an Announcements section with Load more; the owner and the shift's driver can post.
- [ ] Notifications route on `data.type` (all types in section 6), including sub-account pushes.
- [ ] Mark absent is offered only on `scheduled` trips; rating is offered on completed trips with `myRating == 0`.
- [ ] Times are shown as PKT, and `stopSequence` is parsed as an int.

---

## 11. Part B: fees and driver payments, in one minute

- **Money is paid outside the app** (cash, bank transfer, a wallet). The app only keeps track of it, so an owner can see each month at a glance.
- **The owner sets each passenger's monthly fee** in whole rupees, for many passengers at once. A fee applies from a month on until it is set again from a later month, so changing it never rewrites an earlier month. A fee is optional.
- **A passenger says what they paid** toward a month: amount, when it was paid, and an optional note (up to 200 characters). A parent does this for a sub account with `X-Sub-Account`. **A payment can never be edited or deleted.** Paying in parts means sending one payment per part.
- **The owner confirms or disputes each claim**, many at once. A disputed payment can still be confirmed later, when the money turns up. A confirmed payment is final. The owner can also record cash handed to them; it is confirmed at once.
- **The owner sees each month**: who paid, who paid part, who owes, and whose claims are waiting, with totals. One action reminds everyone still owing, at most once a day per month.
- **Driver payments.** The owner records what they paid a driver, on any date, not tied to a month. The driver sees every payment from every owner and says **received** or **not received**. Not received can still change to received; received is final.

---

## 12. Data model (fees and driver payments)

### 12.1 Conventions

- `month` is `YYYY-MM`, for example `2026-10`.
- Amounts are **integers in whole rupees**, from 1 to 10,000,000. A fee may be 0, which removes it.
- `paidAt` in a request is optional, `YYYY-MM-DD HH:MM` in PKT, and cannot be in the future. When it is left out, the server uses the current time. In responses it is an RFC 3339 timestamp like the others.
- `note` is optional, at most 200 characters, with no `<` or `>`.

### 12.2 A fee payment's `status`

| `status` | Meaning | Who sets it |
|---|---|---|
| `claimed` | The passenger says they paid; the owner hasn't decided yet | Passenger (or parent) |
| `confirmed` | The owner received it. Final. | Owner, or set at once when the owner records the payment |
| `disputed` | The owner says it never arrived (with an optional note). It can still be confirmed later. | Owner |

`recordedBy` is `passenger` or `owner`, and `recorderName` is the person who recorded it: the parent when a parent paid for a sub account.

### 12.3 Where a month stands (`FeeAmounts`, on every month and every roster row)

| Field | Meaning |
|---|---|
| `fee` | The fee in force that month; `0` when none is set |
| `paid` | Every payment that is not disputed, confirmed or not |
| `confirmed` | The confirmed part of `paid` |
| `unconfirmed` | The part of `paid` still `claimed` |
| `disputed` | Disputed payments, not counted in `paid` |
| `outstanding` | `fee - paid` when above zero, else `0` |
| `status` | `no_fee` when no fee is set (`fee` 0) and nothing is paid. `pending` when a fee is set and nothing is paid. `partial` when `0 < paid < fee`. `paid` when `paid >= fee` (with no fee set, any payment counts as paid). Only `pending` and `partial` ever have `outstanding > 0`. |

**Which months are listed:** every month the passenger belonged to the service at any point (worked out in PKT), up to the current month, plus any month with a payment. A current member may pay **one month ahead**. Someone who left can still pay the months they belonged to the service.

### 12.4 `FeePaymentItem`

```json
{ "paymentId": "b6a1…", "month": "2026-10", "amount": 3000,
  "paidAt": "2026-10-16T10:19:00+05:00", "note": "Bank transfer, reference 4471",
  "status": "confirmed", "recordedBy": "passenger", "recorderName": "Ayesha",
  "decidedAt": "2026-10-16T11:19:38+05:00", "decisionNote": "",
  "createdAt": "2026-10-16T11:19:37+05:00" }
```
`decisionNote` is the note the owner added to their latest decision; it explains a dispute.

### 12.5 `DriverPaymentItem`

```json
{ "paymentId": "4c5f…", "serviceId": "7384…", "serviceName": "Islamabad School Run",
  "driverId": "cbac…", "driverName": "Second Driver", "driverMobile": "+92340…",
  "amount": 25000, "paidAt": "2026-10-16T10:19:00+05:00", "note": "October salary",
  "acknowledgement": "pending", "acknowledgedAt": null, "acknowledgementNote": "",
  "createdAt": "2026-10-16T11:19:38+05:00" }
```
`acknowledgement` is `pending`, `received` or `not_received`.

---

## 13. Endpoints (fees and driver payments)

### 13.1 Passenger (passenger token, `X-Sub-Account` allowed)

**Say a payment was made.** `POST /api/v1/passenger/pickdrop/fee/payment`
```json
{ "serviceId": "7384…", "month": "2026-10", "amount": 3000, "paidAt": "2026-10-16 10:19", "note": "Bank transfer, reference 4471" }
```
→ `{ "paymentId": "…" }`. The new payment is `claimed`, and the owner gets a push. The service must still be enabled.

**My fees in one service.** `GET /api/v1/passenger/pickdrop/fees?service_id=…&page=1`
```json
{ "totalPages": 1, "serviceId": "7384…", "serviceName": "Islamabad School Run",
  "passengerId": "7e08…", "passengerName": "Ayesha",
  "summary": { "months": 2, "pendingMonths": 1, "paidAmount": 10000, "outstandingAmount": 1000 },
  "months": [
    { "month": "2026-11", "fee": 6000, "paid": 5000, "confirmed": 0, "unconfirmed": 5000, "disputed": 0,
      "outstanding": 1000, "status": "partial", "payments": [ FeePaymentItem… ] },
    { "month": "2026-10", "fee": 5000, "paid": 5000, "confirmed": 5000, "unconfirmed": 0, "disputed": 0,
      "outstanding": 0, "status": "paid", "payments": [ FeePaymentItem… ] } ] }
```
- Months come newest first. `summary` covers every month, not only the current page.
- It still works after the passenger has left the service, or after the service is disabled. The service ids are in `GET /api/v1/passenger/pickdrop`.

### 13.2 Owner: fees (driver token, service owner)

| Call | Body or query | Returns |
|---|---|---|
| `PUT /api/v1/pickdrop/fees` | `{ "fromMonth": "2026-10", "fees": [{ "passengerId": "…", "amount": 5000 }] }` (up to 100 passengers; `fromMonth` defaults to this month; all or none) | `{ "fromMonth", "updated" }` |
| `GET /api/v1/pickdrop/fees` | `month` (default this month), `status` = `paid`/`partial`/`pending`/`no_fee`/`unconfirmed`/`all`, `search` (name), `service_id` (an older service), `page` | the month, below |
| `GET /api/v1/pickdrop/fees/passenger` | `passenger_id`, `service_id`, `page` | the same shape as 13.1 "My fees" |
| `POST /api/v1/pickdrop/fee/payment` | `{ "passengerId", "month", "amount", "paidAt"?, "note"? }`: cash handed to the owner | `{ "paymentId" }`, already `confirmed` |
| `PATCH /api/v1/pickdrop/fee/payments` | `{ "decisions": [{ "paymentId", "action": "confirm" \| "dispute", "note"? }] }` (up to 100) | `{ "applied": [...], "skipped": [{ "paymentId", "action", "applied": false, "reason" }] }` |
| `POST /api/v1/pickdrop/fees/remind` | `{ "month": "2026-10" }` (this month or earlier) | `{ "month", "reminded": 3 }` |

The month (`GET /pickdrop/fees`):
```json
{ "totalPages": 1, "serviceId": "7384…", "month": "2026-10",
  "summary": { "passengers": 5, "paid": 2, "partial": 0, "pending": 3, "noFee": 0, "unconfirmed": 2,
               "expectedAmount": 9000, "confirmedAmount": 0, "unconfirmedAmount": 8500, "outstandingAmount": 4000 },
  "passengers": [
    { "passengerId": "5665…", "passengerName": "Bilal", "passengerMobile": "+92340…", "isDeleted": false,
      "fee": 4000, "paid": 0, "confirmed": 0, "unconfirmed": 0, "disputed": 0, "outstanding": 4000, "status": "pending",
      "awaitingConfirmation": 0, "lastPaidAt": null, "payments": [] } ] }
```
- The list includes everyone who belonged to the service at any point in the month, sorted by name. A passenger whose account was deleted keeps their name and has `isDeleted: true`; show them greyed out.
- `summary` counts the whole month, whatever the filter. `unconfirmed` (the count) is how many passengers have claims waiting.
- A sub account appears under its own name, reachable on its parent's number.
- `skipped` lines in the decide call are not errors: show each `reason`, for example `This payment is already confirmed`.

### 13.3 Owner: driver payments (driver token, service owner)

| Call | Body or query | Returns |
|---|---|---|
| `POST /api/v1/pickdrop/driver/payment` | `{ "driverId", "amount", "paidAt"?, "note"? }` | `{ "paymentId" }` |
| `GET /api/v1/pickdrop/driver/payments` | `driver_id`, `status` = `pending`/`received`/`not_received`/`all`, `start_date`, `end_date` (`YYYY-MM-DD`, both included, filter on the paid date), `service_id`, `page` | `{ "totalPages", "summary", "payments": [DriverPaymentItem…] }` |

`summary` = `{ "payments": 2, "totalAmount": 30000, "receivedAmount": 0, "notReceivedAmount": 0, "pendingAmount": 30000 }`, covering everything the filter leaves.

The driver must be, or must have been, a driver of the service. That includes members who joined with vehicles only, so for the picker use `GET /api/v1/pickdrop/requests?type=driver&status=approved` (or `status=all` to include former drivers who may still be owed). Don't use `/pickdrop/drivers/available`: it leaves out vehicles-only members.

### 13.4 Driver (driver token)

- **My payments.** `GET /api/v1/pickdrop/payments/mine?status=&start_date=&end_date=&page=1` returns the same shape as 13.3, across every owner they drove for, newest first.
- **Acknowledge a payment.** `PATCH /api/v1/pickdrop/payment/acknowledge` `{ "paymentId", "acknowledgement": "received" | "not_received", "note"? }`. The owner gets a push.

---

## 14. Push notifications (fees and driver payments)

| `data.type` | Title | Sent to | When | Extra `data` keys |
|---|---|---|---|---|
| `pickdrop_fee` | Fee Paid | Owner | A passenger says they paid | `month`, `paymentId` |
| `pickdrop_fee` | Fee Confirmed | Passenger | The owner confirms | `month`, `paymentId` |
| `pickdrop_fee` | Fee Not Received | Passenger | The owner disputes (their note is appended to the body) | `month`, `paymentId` |
| `pickdrop_fee` | Fee Recorded | Passenger | The owner records a payment for them | `month`, `paymentId` |
| `pickdrop_fee` | Fee Reminder | Passengers still owing | The owner sends a reminder | `month` |
| `pickdrop_driver_payment` | Payment Recorded | Driver | The owner records a payment to them | `paymentId` |
| `pickdrop_driver_payment` | Payment Received / Payment Not Received | Owner | The driver acknowledges (their note is appended) | `paymentId` |

- Every row also carries `serviceId`. A sub account's push goes to its parent's phone with the name in front, as in section 6.
- Example bodies:
  - `Ayesha says they paid Rs 3,000 for October 2026.`
  - `Islamabad School Run says your payment of Rs 2,000 for October 2026 was not received. Not in my account yet`
  - `Rs 2,500 of your Islamabad School Run fee for October 2026 is still due.`
  - `Islamabad School Run recorded a payment of Rs 25,000 to you on 16 Oct 2026.`
  - `Second Driver says they did not receive the Rs 5,000 you paid on 16 Oct 2026. Nothing in my account`

Suggested tap actions:
- `pickdrop_fee` for the owner → the month (`data.month`) in the owner's Fees screen, filtered to `unconfirmed`.
- `pickdrop_fee` for a passenger → that service's fees, scrolled to `data.month`.
- `pickdrop_driver_payment` → the driver's payments (driver) or the service's driver payments (owner).

---

## 15. Screens and behaviour (fees and driver payments)

### 15.1 Passenger app

1. **Fees**, opened per service from the memberships list (former services too):
   - A summary header: paid amount, amount outstanding, months pending.
   - A month list with a status chip (paid / partial / pending / no fee set), and fee, paid and outstanding amounts.
   - Each month expands to show its payments, each with a status chip (claimed / confirmed / disputed). Show `decisionNote` on a disputed payment.
2. **"I've paid" form**:
   - Month (any listed month, plus next month while a member), amount, paid at (defaults to now) and note (with a 200-character counter).
   - Before sending, warn: "This can't be changed after you send it."
   - On a refusal, show the server's message.
3. There is no edit or delete action anywhere. To correct a mistake, the passenger asks the owner to dispute the payment, then sends a new one.
4. Everything works under a sub account with `X-Sub-Account`.

### 15.2 Driver app: owner, Fees

1. **The month** using `GET /pickdrop/fees`:
   - A month picker (default this month) and a summary header with counts and amounts.
   - Filter chips (All / Paid / Partial / Pending / No fee set = `no_fee` / Waiting for me = `unconfirmed`) and a name search.
   - Each row shows the name and mobile (with a call button), a status chip, the fee, paid and outstanding amounts, and a "waiting" badge when `awaitingConfirmation > 0`.
2. **Confirm or dispute**: select one or many `claimed` payments. Dispute asks for an optional note. A disputed payment can be confirmed later. Use one PATCH call for the whole selection, then show any `skipped` reasons.
3. **Record cash** for a passenger and month, which is confirmed at once.
4. **Set fees**: a bulk editor (passenger, amount) with a "from month" picker. Explain that earlier months keep their old fee.
5. **Remind everyone owing** for the selected month. Show the `reminded` count, and the server's message if it was already sent today.
6. Tapping a passenger opens their months (`GET /pickdrop/fees/passenger`).

### 15.3 Driver app: owner, Driver payments

- A list with filters for driver, status (Pending / Received / Not received) and a date range, with the totals from `summary`.
- A **Pay driver** form (driver picker as in 13.3, amount, paid at, note).
- Highlight `not_received` rows with the driver's note.

### 15.4 Driver app: driver, My payments

- A list across services with the totals.
- On a `pending` payment, show **Received** and **Not received** (with an optional note).
- On `not_received`, still offer **Received**.
- A `received` payment is final; hide the buttons.

### 15.5 Keeping screens fresh

Refetch the open fees or payments screen when a `pickdrop_fee` or `pickdrop_driver_payment` push arrives. Also refetch on focus and on pull-to-refresh.

---

## 16. Refusal messages (fees and driver payments)

| Action | `message` |
|---|---|
| Pay or record for a month the passenger wasn't a member | `Ayesha was not a passenger of this Pick & Drop service in September 2026` |
| Pay more than one month ahead | `A fee can be paid at most one month ahead, for November 2026` |
| `paidAt` in the future | `paidAt cannot be in the future` |
| Bad amount | `amount should be between 1 and 10000000 rupees` |
| Bad month | `month, use YYYY-MM is invalid` |
| Note too long | `length of the note should not be more than 200 characters` |
| Service disabled since | `Pick & Drop service not found` |
| Fees of a service never joined | `You have never been a passenger of this Pick & Drop service` |
| Set a fee for someone never a member | `Sana has never been a passenger of your Pick & Drop service` |
| Owner-only call by a non-owner | `Only the owner of a Pick & Drop service can do this` |
| Decide (as a `skipped` reason) | `This payment is already confirmed`, `This payment is already disputed`, `Payment not found` |
| Remind twice in a day | `Passengers were already reminded about October 2026 in the last 24 hours` |
| Remind a future month | `Reminders can only be sent for this month or a month before it` |
| Pay yourself | `You cannot record a payment to yourself` |
| Pay someone who never drove for you | `This driver has never been a driver of your Pick & Drop service` |
| Acknowledge twice | `You have already said you received this payment`, `You have already said this payment did not reach you` |
| Acknowledge someone else's payment | `Payment not found` |
| Bad filters | `status, use paid, partial, pending, no_fee, unconfirmed or all is invalid`, `end date, it cannot be before the start date is invalid` |

---

## 17. Postman collection: folder 11

**11 · Fees & Driver Payments**: Set Monthly Fees (its pre-request script sets `this_month`, `next_month` and `an_hour_ago`), Passenger Says They Paid (saves `fee_payment_id`), Parent Pays For A Sub Account, My Fees, Fees Of A Month, Confirm Or Dispute Payments, Record A Passenger's Payment, One Passenger's Months, Remind Who Still Owes, Pay A Driver (saves `driver_payment_id`), Driver Payments Of The Service, My Payments As A Driver, Acknowledge A Payment. Run it after folders 1–10. Each request carries real recorded examples of the success and every refusal.

---

## 18. Done when (Part B)

- [ ] A passenger (and a parent, for each sub account) can see each service's months and say a payment was made, with amount, time and note. Nothing lets them edit or delete one.
- [ ] The owner sees any month with the summary, status filters and search; can confirm or dispute many claims at once (with a note on disputes); can record cash; can set fees in bulk from a month; and can remind everyone owing.
- [ ] Deleted passengers show greyed out (`isDeleted`), and sub accounts show by name.
- [ ] The owner can record driver payments and filter them by driver, status and dates, with totals.
- [ ] A driver sees every payment received and can mark it received or not received. Not received can still become received; received is final.
- [ ] Pushes of type `pickdrop_fee` and `pickdrop_driver_payment` open the right screen.
- [ ] Amounts show as whole rupees (`Rs 12,500`), months as names (`October 2026`), and times in PKT.

---

## 19. Part C: fixes after the QA pass, in one minute

Parts A and B are already built. Part C changes no endpoint path and no response shape. It adds refusals, one push type, and fixes three ride share responses the app may have worked around. Everything here is on `feature/shift-management`.

- **A driver who can't drive has their rides hidden.** This happens when an admin suspends the driver, or when the driver switches driving off themselves (`PATCH /api/v1/user/role/status`).
  - Their rides drop out of search, their ride links stop opening, and nobody can book them.
  - When the driver is active again, the rides come back exactly as they were, bookings included.
- **Riders who booked are told.** A rider whose booking number belongs to a SathSawari account gets a new `ride_on_hold` push. A number with no account is not told.
- **Booked seats are protected.** While a ride still to come has seats booked, its vehicle cannot be retired and its driver's account cannot be deleted. This is the same rule that already stops a booked ride from being cancelled.
- **A shift with a trip under way cannot be deleted** until that trip ends.
- **Rides and ride requests refuse `<` and `>`** in their places and route details. Each route point is at most 50 characters, like the start and the end.
- **Ride requests are read in Pakistan time.** A request starting in the past (PKT) is refused.
- **Responses that changed:**
  - `GET /api/v1/ride` now returns `400 ride not found` for a ride that is missing, closed, cancelled or hidden. Before, it returned `200` with an empty ride.
  - `GET /api/v1/driver/ride/requests` now returns the real `totalPages`. Before, it was always `1`.
  - A refused booking now says why. Before, it said `Failed to book the seat`.
- **Paged lists are stable.** Pages no longer repeat some rows and skip others when rows share a time (for example a ride series). Nothing to change; any de-duplication by id can stay.

---

## 20. New refusals and changed responses

Show `message` as it is, like every other refusal. Each one below is a recorded example in the Postman collection.

| Call | When | `message` (HTTP 400) |
|---|---|---|
| `POST /api/v1/ride/create` | `<` or `>` in a place, a route point or the route details | `Start location cannot contain < or >`, or the same with `End location`, `Route point` or `Route details` |
| `POST /api/v1/ride/create` | A route point longer than 50 characters | `length of each route point should be at most 50 characters` |
| `POST /api/v1/passenger/ride/request` | Starts in the past, Pakistan time | `start date cannot be in the past` |
| `POST /api/v1/passenger/ride/request` | `<` or `>` in a place or the route details | `Start location cannot contain < or >` (or `End location`, `Route details`) |
| `GET /api/v1/ride?ride_id=` (id or short code) | The ride is missing, closed or cancelled, or its driver cannot drive right now | `ride not found` |
| `POST /api/v1/passenger/seat/book` | Wrong code, the ride is full, or the ride is not available (including hidden) | `This ride cannot be booked, it is full, no longer available or the code is wrong` |
| `POST /api/v1/driver/seat/book` (`isBook: true`) | The ride is full or not available | `This ride cannot be booked, it is full or no longer available` |
| `DELETE /api/v1/ride/template?ride_template_id=` | The template is not yours | `Ride template not found` |
| `PATCH /api/v1/vehicle/update` with `"status": "inactive"` | A ride of the vehicle still to come has seats booked | `This vehicle has 1 upcoming ride(s) with seats booked, unbook those riders or let the rides finish first` |
| `DELETE /api/v1/driver/delete` (pin in body) | A ride still to come has seats booked | `This driver has 1 upcoming ride(s) with seats booked, unbook those riders or let the rides finish first` |
| `DELETE /api/v1/shift?shift_id=` | One of its trips is `in_transit` | `This shift has a trip under way, it can be deleted once the trip ends` |

`GET /api/v1/driver/ride/requests` keeps its shape, `{ "totalPages": 2, "rides": [ … ] }`. Only `totalPages` is now correct. Page with it.

---

## 21. New push: `ride_on_hold`

| `data.type` | Title | Sent to | When | Extra `data` keys |
|---|---|---|---|---|
| `ride_on_hold` | Ride On Hold | Each rider holding a seat on the driver's rides still to come or under way, when the booking number belongs to a passenger account | An admin suspends the driver, or the driver switches driving off | `rideId` |

- Example body: `Your ride from gulberg greens to blue area on 26 Oct 04:00 PM is on hold, its driver cannot drive on SathSawari at the moment`. Ride places come back in lower case, as everywhere in ride share.
- The notification is also in the passenger's inbox (`GET /api/v1/user/notifications`), with `data.type` and `data.rideId`.
- One per ride per rider. Nothing is sent when the driver drives again; the ride simply opens again.

---

## 22. Screens and behaviour

### 22.1 Passenger app: ride share

1. **Ride screen** (`GET /api/v1/ride`, opened from a link, from search, from a push or from the inbox):
   - On `400 ride not found`, show a "This ride isn't available" state with the server message, and a **Check again** button that refetches.
   - Never render an empty ride.
2. **Book a seat:** show the refusal message as it is; it now says why.
3. **`ride_on_hold`:** route on `data.type`. A tap opens the ride screen for `data.rideId`. While the ride is on hold, that screen shows the unavailable state from step 1.
4. **Post a ride request:**
   - Send Pakistan wall-clock times (`YYYY-MM-DD HH:MM:SS`), even when the phone is set to another time zone.
   - Block `<` and `>` in the place and route fields, and show server refusals.

### 22.2 Driver app: ride share

1. **Create a ride:**
   - Cap each route point input at 50 characters.
   - Block `<` and `>` in places, route points and route details.
   - Show the server message on refusal.
2. **Ride requests list** (`GET /api/v1/driver/ride/requests`): page with `totalPages`. If the app worked around the old value of 1 (for example, by loading until a page came back empty), switch to `totalPages`.
3. **Switch driving off** (the role toggle):
   - First read `GET /api/v1/driver/rides?status=active&page=…` and count the rides with `seatsTaken > 0`. `seatsTaken` is left out when it is 0.
   - If there are any, ask for confirmation: "N of your upcoming rides have booked seats. They will be hidden, and riders with a SathSawari account will be told they are on hold. They come back when you switch driving on again."
4. **Retire a vehicle / delete the driver account:**
   - Show the new refusal.
   - Offer a shortcut to the driver's rides, so they can unbook riders (`POST /api/v1/driver/seat/book` with `"isBook": false`) or wait until those rides are over.
5. **Delete a ride template:** only your own templates are listed, so nothing changes; show the message if it is refused.

### 22.3 Driver app: owner (Pick & Drop)

1. **Delete shift:**
   - Show the refusal message.
   - While the shift's trip of today is `in_transit` (from `GET /api/v1/shift/service/trips?date=<today>` or the trip screen), disable Delete with a hint: "Available once today's trip ends".
   - Still handle the refusal: the server decides.

---

## 23. Postman collection: what's new

No requests were added. New recorded examples, all on existing requests:
- **1 · Accounts → Update Vehicle (seats / number)**: retiring a vehicle whose ride has a booked seat (refused).
- **5 · Shifts · Owner → Delete Shift**: deleting a shift while its trip is under way (refused).
- **8 · Ride Share:**
  - **Create Ride**: markup in a place; a route point over 50 characters.
  - **Get One Ride**: a ride that does not exist; a ride whose driver stopped driving.
  - **Delete Ride Template**: another driver's template.
  - **Passenger Ride Request**: a time already passed; markup.
  - **Passenger Books A Seat Directly**: a ride whose driver stopped driving.
- **9 · Account Lifecycle & Support:**
  - **Switch A Role Off Or Back On**: the driver's ride is not found while driving is off, and booking it is refused.
  - **Driver · Give Up Driving**: a rider holds a seat (refused).

---

## 24. Done when (Part C)

- [ ] A ride that is not found shows an unavailable state, never an empty ride: from a link, search, a push and the inbox.
- [ ] `ride_on_hold` pushes and inbox items route on `data.type` to the ride screen for `data.rideId`.
- [ ] Booking refusals (rider and driver) show the server's message.
- [ ] Ride creation caps route points at 50 characters and blocks `<` and `>`. Ride requests block `<` and `>`, and send Pakistan times.
- [ ] The driver's ride requests list pages by `totalPages`.
- [ ] Switching driving off warns when upcoming rides have booked seats. Retiring a vehicle and deleting the account show the new refusals, with a way to the rides.
- [ ] The owner sees why a shift can't be deleted during a trip, and Delete is disabled while today's trip is under way.

---

## 25. Part D: take back anything sent for approval, in one minute

Parts A–C are already built. The rule is now the same everywhere: **whoever sends something for approval can take it back until it is decided.** Two new endpoints and one changed response, nothing removed.

| What was sent | Who decides | Take it back with | Until |
|---|---|---|---|
| Driver's request to join a service | Owner | `DELETE /api/v1/pickdrop/leave` (unchanged) | The owner approves or rejects it |
| Vehicle offer | Owner | `DELETE /api/v1/pickdrop/vehicle/offer?vehicle_id=` (changed, see below) | The owner approves or rejects it |
| Passenger's request to join a service | Owner | `DELETE /api/v1/passenger/pickdrop/leave?service_id=` (unchanged) | The owner approves or rejects it |
| Passenger's fee payment | Owner confirms | **New:** `DELETE /api/v1/passenger/pickdrop/fee/payment?payment_id=` | The owner confirms or disputes it (only `claimed` can be taken back) |
| Owner's payment to a driver | Driver acknowledges | **New:** `DELETE /api/v1/pickdrop/driver/payment?payment_id=` | The driver answers, received or not (only `pending` can be taken back) |

- **The bug this fixes.** A driver who asked to join with `joinType: "vehicles"` and offered one vehicle could not take the request back. Withdrawing that vehicle was refused with "You joined with vehicles only, so your last vehicle cannot be taken out…". Now withdrawing the last vehicle of a request that is **still pending** withdraws the whole request.
- **A member who is already approved** and joined with vehicles only still cannot take their last vehicle out. They leave the service instead. That refusal is unchanged.
- **This changes one Part B rule.** A passenger's payment still can never be edited, but it can now be withdrawn until the owner answers it.
- **A withdrawn payment counts nowhere.** It disappears from every list and total: the month roster, My Fees, a passenger's months, both driver payment lists and their summaries. It cannot be confirmed or acknowledged any more.

---

## 26. Endpoints

**Withdraw a vehicle (changed response).** `DELETE /api/v1/pickdrop/vehicle/offer?vehicle_id=`. `data` is new:
```json
{ "code": 200, "message": "Vehicle and join request withdrawn successfully", "data": { "requestWithdrawn": true } }
```
`requestWithdrawn` is `false` (message `Vehicle withdrawn successfully`) when only the vehicle went.

**Passenger withdraws a fee payment (new).** `DELETE /api/v1/passenger/pickdrop/fee/payment?payment_id=<paymentId>`. No body.
- Response: `{ "code": 200, "message": "Payment withdrawn successfully", "data": null }`.
- A parent withdraws a sub account's payment by sending the `X-Sub-Account` header, as for paying.
- `paymentId` is in `payments[].paymentId` of `GET /api/v1/passenger/pickdrop/fees`.

**Owner withdraws a driver payment (new).** `DELETE /api/v1/pickdrop/driver/payment?payment_id=<paymentId>`. No body.
- Response: `{ "code": 200, "message": "Payment withdrawn successfully", "data": null }`.
- Only the owner who recorded it can withdraw it.

---

## 27. Push notifications

| `data.type` | Title | Sent to | When | Extra `data` keys |
|---|---|---|---|---|
| `pickdrop_update` | Pick & Drop Update | Owner | A pending vehicles-only request is withdrawn with its last vehicle (body: `<name> has withdrawn their request to join <service>`) | — |
| `pickdrop_fee` | Fee Payment Withdrawn | Owner | A passenger withdraws a payment (body: `<name> withdrew the payment of Rs 700 they said they made for October 2026.`) | `month`, `paymentId` |
| `pickdrop_driver_payment` | Payment Withdrawn | Driver | The owner withdraws a payment (body: `<service> withdrew the payment of Rs 1,234 they recorded to you on 19 Oct 2026.`) | `paymentId` |

The rupee and date formats are the ones the existing fee pushes already use. A push that opens a withdrawn payment should just refresh the list, because the payment is no longer in it.

---

## 28. Screens and behaviour

1. **Driver: my request to join** (`GET /api/v1/pickdrop`, `membership.status == "pending"`):
   - Show **Withdraw request** (`DELETE /api/v1/pickdrop/leave`). This works for every join type.
   - Each offered vehicle keeps its own **Withdraw**. When `joinType` is `vehicles` and only one vehicle is left, confirm first: "This is the only vehicle in your request. Withdrawing it withdraws the request too."
   - After a withdrawal with `requestWithdrawn: true`, refetch `GET /api/v1/pickdrop`. The driver now has `role: "none"` and can ask again straight away; withdrawing starts no cooldown.
2. **Passenger: My Fees** (`GET /api/v1/passenger/pickdrop/fees`). On each payment with `status` `claimed`, show **Withdraw**, with a confirmation. Hide it for `confirmed` and `disputed`, and for payments `recordedBy: "owner"`. Afterwards refetch; the payment is gone and the month's amounts are recomputed.
3. **Owner: driver payments** (`GET /api/v1/pickdrop/driver/payments`). On each payment whose `acknowledgement` is `pending`, show **Withdraw**, with a confirmation. Hide it for `received` and `not_received`. Afterwards refetch.
4. **Owner: confirm/dispute and the driver's acknowledge.** A payment withdrawn in the meantime comes back skipped or refused with `This payment was withdrawn`. Show that message and refetch.

---

## 29. Refusals and done when (Part D)

| Call | When | `message` (HTTP 400) |
|---|---|---|
| `DELETE /pickdrop/vehicle/offer` | An **approved** vehicles-only member takes out their last vehicle | `You joined with vehicles only, so your last vehicle cannot be taken out, leave the service instead` |
| `DELETE /passenger/pickdrop/fee/payment` | The owner confirmed or disputed it | `This payment is already confirmed, so it can no longer be withdrawn`, `This payment is already disputed, so it can no longer be withdrawn` |
| `DELETE /pickdrop/driver/payment` | The driver said received, or not received | `This payment is already received, so it can no longer be withdrawn`, `This payment is already marked not received, so it can no longer be withdrawn` |
| Either withdraw, `PATCH /pickdrop/fee/payments`, `PATCH /pickdrop/payment/acknowledge` | Already withdrawn | `This payment was withdrawn` (in `skipped[].reason` for the bulk confirm/dispute) |
| Either withdraw | Not yours, or no such payment | `Payment not found` |

Postman (folder 11): new requests **Withdraw My Payment** and **Withdraw A Driver Payment**. Each has a pre-request script that records a fresh payment to withdraw, so the folder still runs top to bottom. **Withdraw A Vehicle** (folder 3) has the new `requestWithdrawn` example.

- [ ] A driver can withdraw a pending request of any join type, including through its last offered vehicle, and the screen refreshes to "not in a service".
- [ ] Passengers can withdraw a `claimed` payment; owners can withdraw a `pending` driver payment; neither button shows once the other side has answered.
- [ ] The three new pushes route on `data.type` and refresh the matching list.
- [ ] `This payment was withdrawn` is shown and the list refetched when an owner or driver acts on a stale screen.

---

## 30. Part E: the Dashboard tab, in one minute

This part stands on its own; you can paste it without Parts A–D. You are adding a **Dashboard** tab to the SathSawari driver app (Android, Kotlin). Every driver gets the tab, and the owner of a Pick & Drop service sees an extra owner section in it. The backend is on the `feature/shift-management` branch.

- **Two calls fill the tab:**
  - `GET /api/v1/driver/dashboard` for every driver;
  - `GET /api/v1/pickdrop/dashboard` for the owner of an active Pick & Drop service.
- **Every item tells the app what can be done about it.** Each alert, plus the next ride, the next trip and each trip on the road, carries `actions`: ready requests the app sends exactly as given.
- **No endpoint needs to be hard-coded for these actions.** Render a button per action, and send its `method` and `path` with its `body`. Building the screen a `list` action opens is the only per-type work (see 34).
- **Two new endpoints** back the driver's bookings:
  - `GET /api/v1/driver/bookings/pending`
  - `PATCH /api/v1/driver/bookings/reserve`

Conventions, for this part:
- Base URL `{{base-url}}`, and every path below starts with `/api/v1`. Auth: `Authorization: Bearer <sessionId>` of the signed-in driver.
- Responses are `{ "code", "message", "data" }`. A refusal is HTTP **400** with a `message` to show as it is. HTTP **403** means the wrong role (a passenger token on a driver route); **401** means the session ended.
- All dates and times are Pakistan time: `YYYY-MM-DD`, `HH:MM`, and ride times as `YYYY-MM-DD HH:MM:SS`.
- Amounts are whole rupees; show them as `Rs 12,500`. Months are `YYYY-MM`; show them as `October 2026`.

---

## 31. Actions: the one thing to build generically

An action looks like this:
```json
{ "kind": "request", "label": "Reserve all", "method": "PATCH", "path": "/api/v1/driver/bookings/reserve",
  "body": { "bookingIds": ["SS-4dff896b-47e7-4827-9632-f7f544a165c5"] } }
```

| `kind` | What the app does |
|---|---|
| `request` | Ask the reader to confirm (`label` + item `message`), then send `method` `path` with `body` as JSON. Show the response `message` as a snackbar, then refetch the dashboard. On 400, show the `message`. |
| `list` | Open the screen for that list: `GET path` (its query is already in it) and render the items. Each item is then acted on with that screen's own calls (34). |
| `form` | Open a small form that sends `method` `path`. `body` holds what is already known; merge in what the form collects (for example `message` for an announcement, `numberOfSeats` for a ride). |

Rules:
- Send `path` exactly as given. Never rebuild it from fields, and never drop its query.
- Show actions in the order given; the first is the main one.
- Actions can be empty. Show the item without buttons.
- An action can be refused if things changed after the dashboard loaded (another device already did it). Show the server's `message` and refetch.

One Kotlin model covers it: `data class DashboardAction(val kind: String, val label: String, val method: String, val path: String, val body: JsonObject?)`.

Retrofit cannot take the HTTP method as a parameter, so give the API one function per method with `@Url`, and pick one by `method`:
```kotlin
@GET suspend fun get(@Url url: String): ApiResponse<JsonElement>
@POST suspend fun post(@Url url: String, @Body body: JsonObject): ApiResponse<JsonElement>
@PATCH suspend fun patch(@Url url: String, @Body body: JsonObject): ApiResponse<JsonElement>
@DELETE suspend fun delete(@Url url: String): ApiResponse<JsonElement>

suspend fun send(a: DashboardAction) = when (a.method) {
    "GET" -> api.get(a.path)
    "POST" -> api.post(a.path, a.body ?: JsonObject())
    "PATCH" -> api.patch(a.path, a.body ?: JsonObject())
    else -> api.delete(a.path)
}
```
A `@Url` that starts with `/` resolves against the host of the base URL, so `/api/v1/…` works whatever path your base URL has.

---

## 32. Driver dashboard: `GET /api/v1/driver/dashboard`

Driver token, no parameters. An example from recorded test runs:
```json
{ "date": "2026-10-20", "month": "2026-10", "activeVehicles": 3,
  "rides": { "inProgress": 0, "upcoming": 2, "today": 0, "seatsOffered": 3, "seatsBooked": 1,
             "bookingsToConfirm": 1, "openRideRequests": 3,
             "nextRide": { "rideId": "2ba5…", "inProgress": false, "startDatetime": "2026-10-30 12:00:00",
                           "estimatedEndDatetime": "2026-10-30 13:00:00", "startLocation": "location a",
                           "endLocation": "location b", "numberOfSeats": 2, "seatsTaken": 1, "fare": 20.5,
                           "vehicleNumber": "PD-130450R",
                           "actions": [
                             { "kind": "list", "label": "See bookings", "method": "GET", "path": "/api/v1/driver/bookings?ride_id=2ba5…" },
                             { "kind": "form", "label": "Change seats", "method": "PATCH",
                               "path": "/api/v1/driver/ride/update?ride_id=2ba5…", "body": { "numberOfSeats": 2 } } ] },
             "thisMonth": { "completed": 0, "cancelled": 2, "seatsSold": 0, "estimatedFares": 0 } },
  "shifts": { "activeShifts": 2, "tripsToday": 0, "completedToday": 0, "inTransit": 0,
              "completedThisMonth": 0, "missedThisMonth": 0,
              "nextTrip": { "shiftId": "db81…", "shiftName": "PD-130450R", "serviceName": "Islamabad School Run",
                            "date": "2026-10-22", "startTime": "06:55", "endTime": "07:55", "status": "scheduled",
                            "vehicleNumber": "PD-130450R", "canStart": false,
                            "actions": [
                              { "kind": "list", "label": "Open trip", "method": "GET", "path": "/api/v1/shift/trip?date=2026-10-22&shift_id=db81…" },
                              { "kind": "form", "label": "Tell passengers", "method": "POST", "path": "/api/v1/shift/announcement",
                                "body": { "shiftId": "db81…" } } ] } },
  "payments": { "toAcknowledge": 0, "toAcknowledgeAmount": 0, "receivedThisMonth": 0 },
  "rating": { "average": "5.00", "votes": 1, "recentAverage": 0, "recentCount": 0, "latestReviews": [] },
  "attention": [
    { "type": "bookings_to_confirm", "count": 1,
      "message": "1 booking(s) on your rides are waiting for you to reserve the seats",
      "actions": [
        { "kind": "request", "label": "Reserve all", "method": "PATCH", "path": "/api/v1/driver/bookings/reserve",
          "body": { "bookingIds": ["SS-4dff896b-47e7-4827-9632-f7f544a165c5"] } },
        { "kind": "list", "label": "Review bookings", "method": "GET", "path": "/api/v1/driver/bookings/pending?page=1" } ] } ] }
```

| Field | Meaning |
|---|---|
| `rides.nextRide` | The ride under way (`inProgress: true`), or else the next one; `null` when none. Its actions: **See bookings** (when seats are taken), **Change seats** (form, `numberOfSeats`), and **Cancel ride** (request, only while nobody has booked and it has not started). |
| `rides.upcoming`, `seatsOffered`, `seatsBooked` | Active rides still to start, and their seats |
| `rides.bookingsToConfirm` | Bookings on active rides not reserved yet |
| `rides.openRideRequests` | Passengers' ride requests still to come (`GET /api/v1/driver/ride/requests`) |
| `rides.thisMonth` | Rides that started this month: `completed`, `cancelled`, `seatsSold`, and `estimatedFares` (fare × seats booked). Fares are paid outside the app, so label it "estimated". |
| `shifts.nextTrip` | The Pick & Drop trip under way (`status: in_transit`), or else the next to drive; `null` for a driver with no shift. Its actions: **Start trip** (request, only when `canStart`, from an hour before it is due), **Open trip**, and **Tell passengers** (form; add `message`, 1–500 characters). |
| `shifts` counts | `activeShifts`, `tripsToday`, `completedToday`, `inTransit`, `completedThisMonth`, `missedThisMonth` |
| `payments` | Owner payments waiting for the driver's answer (`toAcknowledge`, `toAcknowledgeAmount`), and `receivedThisMonth` |
| `rating` | `average` and `votes` overall (`average` is `""` until the first rating), the last 30 days (`recentAverage`, `recentCount`), and up to 3 `latestReviews` `{ id, source, rating, comment, tripName, tripDate, createdAt }`. Votes from the old anonymous rating link count toward `average` but leave no review. |

Driver `attention` types:

| `type` | When | `actions` |
|---|---|---|
| `no_vehicle` | No active vehicle | **Register a vehicle**: a form for `POST /api/v1/vehicle/register` `{ vehicleNumber, vehicleInfo, numberOfSeats, hasAC, hasHeating, pin }` |
| `trip_to_start` | The next trip can be started now | **Start trip** (request), **Open trip** |
| `bookings_to_confirm` | `count` bookings not reserved | **Reserve all** (request; reserves up to 100 at once), **Review bookings** (list) |
| `payments_to_acknowledge` | `count` owner payments, `amount` rupees in all, waiting for an answer | **Review payments** (list of `GET /api/v1/pickdrop/payments/mine?status=pending`) |

---

## 33. Owner dashboard: `GET /api/v1/pickdrop/dashboard`

Driver token of the owner of an active service, no parameters. A driver who owns no active service gets `400 Only the owner of a Pick & Drop service can do this`; show only the driver section then. An example from recorded test runs, cut down:
```json
{ "date": "2026-10-20", "month": "2026-10", "serviceId": "0c9f…", "serviceName": "Islamabad School Run",
  "members": { "drivers": 1, "vehicleOwners": 1, "vehicles": 6, "passengers": 2, "activeShifts": 6,
               "seatCapacity": 34, "occupiedSeats": 6, "freeSeats": 28 },
  "requests": { "drivers": 0, "vehicles": 0, "passengers": 0, "total": 0 },
  "today": { "trips": { "total": 2, "scheduled": 1, "notStarted": 1, "inTransit": 0, "completed": 1, "missed": 0 },
             "passengersTravelling": 2, "passengersAbsent": 0,
             "onTheRoad": [],
             "lateTrips": [ { "shiftId": "d1f1…", "shiftName": "PD-130450B", "driverName": "Second Driver",
                              "driverMobile": "+923401304502", "vehicleNumber": "PD-130450B", "date": "2026-10-20",
                              "startTime": "12:56",
                              "actions": [
                                { "kind": "list", "label": "Open trip", "method": "GET", "path": "/api/v1/shift/trip?date=2026-10-20&shift_id=d1f1…" },
                                { "kind": "form", "label": "Tell passengers", "method": "POST", "path": "/api/v1/shift/announcement",
                                  "body": { "shiftId": "d1f1…" } } ] } ] },
  "nextTrip": { "shiftId": "cb22…", "shiftName": "PD-130450R", "driverName": "Owner Driver", "vehicleNumber": "PD-130450R",
                "date": "2026-10-22", "startTime": "06:55", "endTime": "07:55", "actions": [ "…Open trip, Tell passengers…" ] },
  "lastDays": { "days": 7, "completed": 2, "autoCompleted": 0, "missed": 0, "completionRate": 100 },
  "fees": { "expectedAmount": 9000, "confirmedAmount": 6500, "unconfirmedAmount": 3500, "outstandingAmount": 2500,
            "passengersPaid": 2, "passengersPartial": 1, "passengersPending": 2, "passengersNoFee": 0, "passengersOwing": 1, "passengersWithClaims": 1 },
  "driverPayments": { "payments": 3, "paidAmount": 32000, "receivedAmount": 30000, "notReceivedAmount": 2000,
                      "pendingAmount": 0, "openNotReceived": 1 },
  "rating": { "days": 30, "average": 0, "count": 0 },
  "attention": [
    { "type": "trips_not_started", "count": 1, "message": "1 of today's trips should have started by now and have not",
      "actions": [ { "kind": "list", "label": "See today's trips", "method": "GET",
                     "path": "/api/v1/shift/service/trips?date=2026-10-20&page=1&status=scheduled" } ] },
    { "type": "fee_claims", "count": 1, "amount": 3500,
      "message": "1 passenger(s) say they paid toward October 2026, confirm or dispute what they sent",
      "actions": [ { "kind": "list", "label": "Confirm or dispute", "method": "GET",
                     "path": "/api/v1/pickdrop/fees?month=2026-10&page=1&status=unconfirmed" } ] },
    { "type": "fees_outstanding", "count": 1, "amount": 2500,
      "message": "Rs 2,500 of the fees for October 2026 is still owed by 1 passenger(s)",
      "actions": [ { "kind": "list", "label": "See who owes", "method": "GET",
                     "path": "/api/v1/pickdrop/fees?month=2026-10&page=1&status=all" } ] },
    { "type": "payments_not_received", "count": 1,
      "message": "1 payment(s) you recorded to drivers were marked not received",
      "actions": [ { "kind": "list", "label": "Review payments", "method": "GET",
                     "path": "/api/v1/pickdrop/driver/payments?page=1&status=not_received" } ] } ] }
```

| Field | Meaning |
|---|---|
| `members` | Approved members now; `freeSeats` = `seatCapacity − occupiedSeats` across active shifts |
| `requests` | Join requests waiting, by kind, and `total` |
| `today.trips` | Today's trips by status. `notStarted` counts trips whose time has come that nobody started; they are also counted in `scheduled`. |
| `today.passengersTravelling`, `passengersAbsent` | Distinct passengers on today's trips, present or marked absent |
| `today.onTheRoad` | Trips under way: driver, mobile (call button), `reachedSequence` of `stopCount` (a progress bar), `startedAt`, and an **Open trip** action |
| `today.lateTrips` | Today's trips due already that nobody started: driver and mobile (call button), `startTime`, **Open trip**, and **Tell passengers** |
| `nextTrip` | The next trip still to start, today or later (`null` when none), with **Open trip** and **Tell passengers** |
| `lastDays` | The last 7 days, today included: `completed`, `autoCompleted`, `missed`, and `completionRate` in percent |
| `fees` | This month, exactly as the Fees screen (`GET /api/v1/pickdrop/fees`) adds it up. `passengersOwing` counts those who still owe; `passengersWithClaims` counts those whose claims wait on the owner. |
| `driverPayments` | Payments to drivers dated this month, split by the driver's answer. `openNotReceived` counts payments still marked not received, whatever their date. Withdrawn payments never count. |
| `rating` | Average passenger rating of the service's trips over the last 30 days; `0` with `count: 0` when there is none |

Owner `attention` types, sent most urgent first:

| `type` | When | `actions` |
|---|---|---|
| `trips_not_started` | Today's trips late to start (also listed in `today.lateTrips`) | **See today's trips** (list) |
| `join_requests` | Requests waiting | One list per kind with requests: **Review driver requests**, **Review vehicle offers**, **Review passenger requests** |
| `fee_claims` | Claims waiting; `amount` is their total | **Confirm or dispute** (list) |
| `fees_outstanding` | Fees still owed this month; `amount` is the total | **Remind everyone owing** (request, `POST /api/v1/pickdrop/fees/remind {month}`, left out while a reminder sent within the day still holds), **See who owes** (list) |
| `payments_not_received` | Driver payments marked not received | **Review payments** (list) |
| `missed_trips` | Trips missed in the last 7 days | **See missed trips** (list) |

---

## 34. What each list opens, and how its items are acted on

A `list` action's `path` is the GET to load. Build each screen once; it is also reachable from elsewhere in the app.

| List path | Screen | Acting on an item |
|---|---|---|
| `/api/v1/driver/bookings/pending` | **Bookings to reserve**: name, mobile (call), seats, and ride (`startDatetime`, from → to, vehicle). Paged by `totalPages`. | Select some or all, then `PATCH /api/v1/driver/bookings/reserve` `{ "bookingIds": [...] }` |
| `/api/v1/driver/bookings?ride_id=` | **Bookings of one ride**: `{ id, bookingId, name, mobileNumber, seats, reserved }` | Reserve: the same bulk call with that `bookingId` |
| `/api/v1/pickdrop/payments/mine?status=pending` | **My payments**, waiting for an answer | `PATCH /api/v1/pickdrop/payment/acknowledge` `{ paymentId, acknowledgement: "received" or "not_received", note? }` |
| `/api/v1/shift/trip?shift_id=&date=` | **Trip screen** | The driver starts it (`POST /api/v1/shift/trip/start {shiftId}`) and marks stops (`POST /api/v1/shift/trip/reached {shiftId, sequence}`). The owner reads it. |
| `/api/v1/shift/service/trips?date=&status=` | **Trips by day** (owner) | Open a trip; call its driver |
| `/api/v1/pickdrop/requests?type=driver|vehicle|passenger` | **Join requests** | `PATCH /api/v1/pickdrop/requests` `{ "decisions": [{ type, requestId, action: "approve" or "reject" }] }`, many at once |
| `/api/v1/pickdrop/fees?month=&status=unconfirmed` (or `all`) | **Fees of a month**: passengers, each with `payments` | `PATCH /api/v1/pickdrop/fee/payments` `{ "decisions": [{ paymentId, action: "confirm" or "dispute", note? }] }`. Remind: `POST /api/v1/pickdrop/fees/remind {month}`. Record cash: `POST /api/v1/pickdrop/fee/payment`. |
| `/api/v1/pickdrop/driver/payments?status=not_received` | **Driver payments** | Pay again: `POST /api/v1/pickdrop/driver/payment {driverId, amount, note?}`. Call the driver: `driverMobile`. |

Bulk calls answer `{ "applied": [...], "skipped": [{ …, "reason" }] }`. Skipped lines are not errors: show each `reason`, for example `This booking is already reserved`.

**New endpoints, in full:**
- `GET /api/v1/driver/bookings/pending?page=1` returns `{ "totalPages": 1, "bookings": [{ "bookingId": "SS-4dff…", "name": "Direct Rider", "mobileNumber": "+923001112244", "seats": 1, "rideId": "2ba5…", "startDatetime": "2026-10-30 12:00:00", "startLocation": "location a", "endLocation": "location b", "vehicleNumber": "PD-130450R" }] }`. Only active rides; the soonest ride comes first.
- `PATCH /api/v1/driver/bookings/reserve` `{ "bookingIds": ["SS-4dff…"] }` takes 1–100 distinct ids. It answers `{ "applied": [{ "bookingId", "applied": true }], "skipped": [{ "bookingId", "applied": false, "reason" }] }`.
  - Skip reasons: `This booking is already reserved`, and `Booking not found` (unknown, or not on one of your active rides).
  - Refusals (400): `bookingIds is missing`, `bookingIds, <id> is sent twice is invalid`, and over 100 ids.

---

## 35. Screens and behaviour

1. **Load:**
   - On opening the tab, call `GET /api/v1/driver/dashboard`.
   - If the driver owns a service (`GET /api/v1/pickdrop` says `role == "owner"`), also call `GET /api/v1/pickdrop/dashboard`, in parallel.
   - Refetch on pull-to-refresh, when the tab gains focus, after any action, and when a push of type `shift_*`, `pickdrop_*` or `ride_*` arrives.
2. **"Needs your attention" card**, at the top:
   - Merge the owner's `attention` (first) with the driver's.
   - Each row shows the `message`, a count badge, the `amount` as rupees when present, and one button per action, the first one primary.
   - With nothing to show, display "All caught up".
3. **Owner section:**
   - **Today**: a status strip, the **Late** list (`lateTrips`, with a call button and **Tell passengers**), and **On the road** (`onTheRoad`, with a stop progress bar, call button and **Open trip**).
   - **Next trip** card with its actions.
   - **Members and free seats**.
   - **This month**: a fees bar of confirmed + unconfirmed against expected, and payouts.
   - **Last 7 days**: completion rate.
   - **Rating** chip.
4. **Driver section:**
   - **Next ride** card, labelled "Now" when `inProgress`, with its actions. **Cancel ride** must ask for confirmation.
   - **Next trip** card with **Start trip** prominent when present.
   - **This month**: rides, seats sold, estimated fares.
   - **Payments** waiting for an answer.
   - **Rating** with up to 3 reviews.
5. **Forms:**
   - **Change seats**: a number picker prefilled from `body.numberOfSeats`.
   - **Tell passengers**: a text field of 1–500 characters with no `<` or `>`, merged into `body` as `message`.
   - **Register a vehicle**: the existing vehicle form.
6. **Empty states:** a new driver has zeros, `null` next ride and next trip, and `no_vehicle`. Hide the shift card when `activeShifts` is 0 and `nextTrip` is `null`.

---

## 36. Postman and done when (Part E)

Use the collection **SathSawari API**, folder **12 · Dashboards**:

| Request | What it shows |
|---|---|
| **Driver Dashboard** | A ride share driver, a shift driver, a driver with no vehicle, the same driver after reserving, and a passenger refused |
| **Pending Bookings** | Saves `pending_booking_id` |
| **Reserve Bookings** | **Reserve all** sent from the dashboard, plus every skip and refusal |
| **Tell Passengers From The Dashboard** | A form action as sent |
| **Owner Dashboard** | The owner's dashboard |
| **Open A List From The Dashboard** | A list action as sent |

The environment needs `base-url` and `open_token`. The dashboards read what folders 1–11 create (accounts, the service, shifts and trips, rides and bookings, fees and payments), so run those top to bottom first. Folder 0 · Admin Console needs `admin_username` and `admin_password`; skip it if you have no admin account. Every request also carries real recorded responses, so you can build against those without running anything.

- [ ] `DashboardAction` is one generic model, and one generic request sends any action exactly as given.
- [ ] `request` actions confirm and then send; `list` actions open the screens in 34; `form` actions merge the collected fields into `body`.
- [ ] The attention card merges both lists, shows messages as they are, shows amounts as `Rs`, and shows "All caught up" when empty.
- [ ] Bookings to reserve is a screen with select-all and bulk reserve, and it shows skipped reasons.
- [ ] The next ride and next trip cards show their actions. **Start trip** appears only when the server sends it.
- [ ] Owner fee and payout figures equal the Fees and Driver payments screens.
- [ ] After any action, and on focus, refresh or relevant pushes, the dashboard refetches.

---

## 37. Part F: four issues the app reported, in one minute

- **Ride code.** The ride code (`code`) now reaches only the ride's own driver, and guessing it is now limited: a ride takes 10 wrong codes an hour, then booking it with a code returns `429` for the rest of the hour. Before this, only `GET /api/v1/ride` (ride details) returned it to everyone. The search (`GET /api/v1/ride/filtered`) never selected it, and bookings, pushes and sockets never carried it. Your UI fix stays, and the data is gone too.
- **403 after adding a role.** `POST /api/v1/user/role` now returns a new `sessionId`. Replace the stored session with it, and the new role works at once without signing in again. `PATCH /api/v1/user/role/status` returns one too.
- **Place search.** Every search that sent `lat`/`long` failed on our side because the server built an invalid geo sort. That is fixed. No results is now `200` with `data: []`. A real failure is `503` with a readable message.
- **Fee month with no fee.** There is a new month status, `no_fee`. It is never `pending` when nothing is owed.

---

## 38. Ride code

| Call | Who sees `code` |
|---|---|
| `GET /api/v1/ride?ride_id=` | Only the ride's driver, signed in with their own `sessionId` as the Bearer token. Otherwise the field is left out. |
| `GET /api/v1/ride/filtered` | Nobody |
| `GET /api/v1/driver/rides` | The driver, for their own rides (as before) |

- Both public ride calls now accept **either** the open token **or** a signed in `sessionId`. To show the driver their own code on the ride detail screen, send the driver's `sessionId` on `GET /ride`. Passengers and signed out users can keep sending the open token.
- When `code` is not for the caller, the key is **left out**, never `null` or `""`. Treat a missing key as "not shown".
- Booking still needs the `code`, which the passenger gets from the driver, on `POST /api/v1/passenger/seat/book`.

**Guessing the code is limited.** The code is six digits, so each ride takes **10 wrong codes an hour**. They are counted per ride, whoever sends them and whatever number they give.
- A wrong code gets the usual `400 "This ride cannot be booked, it is full, no longer available or the code is wrong"`. The response never says which part was wrong.
- After the tenth wrong code, **every** booking with a code on that ride is refused, the right code included, until an hour has passed since the first wrong code:
```json
{ "code": 429, "message": "Too many wrong codes were tried on this ride, so booking it with a code is paused for a while. Ask the driver to book your seat, or try again later", "data": null }
```
- A right code, a full ride and a repeat booking never count toward the 10.
- The driver gets one push, `data.type` = `ride_code_locked`, title `Ride Code Paused`, `data.rideId`, body `10 wrong codes were tried on your ride with vehicle LEA-1234, so riders cannot book it with the code for up to 60 minutes. You can still book riders yourself`. It is also in the inbox. The driver can still book riders with `POST /api/v1/driver/seat/book`, which never counts against the code.

---

## 39. A new session after a role change

`POST /api/v1/user/role` with `{ "role": "passenger" }`:
```json
{ "code": 200, "message": "the passenger role added successfully",
  "data": { "roles": [ { "role": "driver", "status": "active" }, { "role": "passenger", "status": "active" } ],
            "sessionId": "eyJ…" } }
```
- **Save `data.sessionId` in place of the stored session and use it for every call after this.** It lists every active role, the new one included, and is not narrowed to one role.
- The old session keeps working for the roles it already listed. On the new role's routes it is refused with `403 "Operation is not permitted"`. That was the 403 you saw.
- `PATCH /api/v1/user/role/status` now returns the same shape: `{ "roles": [...], "sessionId": "…" }`, instead of a message only. Replace the session after it as well, so a role switched back on works straight away.
- If `sessionId` is ever missing from the response, the role change still happened. Fall back to signing in again.

---

## 40. Place search over the socket

The contract you sent is right. All field names and types match:
```json
{ "type": "PLACE_SEARCH", "place": "<query>", "device_id": "<id>", "token": "<socketToken>", "lat": 31.52, "long": 74.35 }
```
- `lat` and `long` are optional. Send `null` or leave them out when unknown. With both set, results come nearest first.
- Responses:

| Case | Response |
|---|---|
| Results | `{ "code": 200, "message": "Success", "data": [ { "id", "name", "district", "lat", "lng", "category" } ] }` (up to 10). Note: results use `lng`, not `long`. |
| No results | `{ "code": 200, "message": "Success", "data": [] }` |
| Search engine down or failing | `{ "code": 503, "message": "Place search is not available right now, please try again shortly" }` |
| Bad or expired token | `{ "code": 401, "message": "Operation is not permitted" }` |
| Not JSON, or unknown `type` | `400` |

- **Why every search failed:** with `lat`/`long` set, the server asked the search engine to sort by `_geoDistance(...)`. The engine rejects that keyword (the correct one is `_geoPoint`), so every such search ended in `400 "Failed to get location"`. With `lat`/`long` left out the sort is skipped. So if searches still failed while you were not sending them, the search engine on the production server was down or had no data. We are checking that on the server.
- **`socketToken`:** a bad or expired token gives `401`, never `400`. So the token was not the cause of the 400s. We cannot see Firebase Remote Config from the backend. Please check that `socketToken` is published for production, and tell us if searches now come back `401`.

---

## 41. Fee month status `no_fee`

Month status values, everywhere a month appears (`status` on `GET /api/v1/pickdrop/fees` rows and on `months[]` from `GET /api/v1/passenger/pickdrop/fees` and `GET /api/v1/pickdrop/fees/passenger`):

| `status` | When | `outstanding` |
|---|---|---|
| `no_fee` | No fee is set for the month and nothing is paid | always 0 |
| `pending` | A fee is set and nothing is paid | the fee |
| `partial` | Something is paid, less than the fee | above 0 |
| `paid` | Paid reaches the fee, or something is paid with no fee set | 0 |

- Show "Owing" only for `pending` and `partial`. Map `no_fee` to something like "No fee set".
- New counters: `summary.noFee` on `GET /pickdrop/fees`, and `fees.passengersNoFee` on `GET /pickdrop/dashboard`. `summary.pendingMonths` on a passenger's fees no longer counts `no_fee` months.
- The owner's month list takes `status=no_fee` as a filter. Reminders (`POST /pickdrop/fees/remind`) skip `no_fee` passengers, since they owe nothing.

---

## 42. Postman and done when (Part F)

Use the collection **SathSawari API**: **Passenger Books A Seat Directly** (a wrong code, a right code after nine wrong ones, and the 429 pause), **Get One Ride** (the driver's own read with `code`, an anonymous read, another driver and a passenger without it), **Add A Role To My Account** (the new `sessionId`, the old session refused with 403, the new one accepted), **Switch A Role Off Or Back On**, **Fees Of A Month** and **My Fees** (examples before any fee is set). Postman cannot save WebSocket requests in a collection, so place search is documented only in section 40.

- [ ] The driver's ride detail sends the driver's `sessionId` and shows `code`. No other screen expects it.
- [ ] Booking shows the server `message` on `429` (not a generic error) and offers calling the driver. The driver app routes `ride_code_locked` to that ride, with a "Book a rider" action.
- [ ] After `POST /user/role` and `PATCH /user/role/status`, the stored session is replaced with `data.sessionId`.
- [ ] Place search sends `lat`/`long` when known, shows an empty state on `data: []`, and shows the server message on `503`.
- [ ] Fee chips and filters handle `no_fee`. "Owing" appears only for `pending` and `partial`.

---

## 43. Part G: the verified badge, in one minute

This part stands on its own; you can paste it without Parts A–F. You are adding a **Verified** badge to the SathSawari apps. A driver asks to be verified, an admin approves the request, and from then on the driver carries a badge that riders see next to their name. The backend is on the `feature/shift-management` branch.

- **Today** the admin approves by hand. Later the same flow becomes KYC, with documents attached to the request. The endpoints below will not move when that happens, so build the screens around a *request with a status*, not around a one-tap "get verified" button.
- **Driver app:** a **Get verified** screen (apply, see where the request stands, withdraw it) and the badge on the driver's own profile.
- **Rider app:** the badge next to the driver's name wherever a ride shows its driver.
- **Admin console:** a list of requests with approve, reject and revoke.
- Nothing existing was removed or renamed. Every new field is additive.

---

## 44. Data model

**Request status** (`request.status`):

| `status` | Meaning | What the driver can do |
|---|---|---|
| `pending` | Waiting for an admin | Withdraw it. Cannot apply again meanwhile |
| `approved` | The driver is verified | Nothing. Cannot apply again |
| `rejected` | The admin said no; `reviewNote` is the reason | Apply again |
| `withdrawn` | The driver took it back before an answer | Apply again |
| `revoked` | The badge was taken away after being granted; `reviewNote` is the reason | Apply again |

**`VerificationStatus`**: the body of `GET`, `POST` and `DELETE /api/v1/driver/verification` (in `data`):
```json
{
  "verified": true,
  "verifiedAt": "2026-10-27T12:17:52.122905+05:00",
  "canApply": false,
  "request": {
    "id": "154daea6-16a7-4ade-a18f-036419baf36e",
    "kind": "identity",
    "status": "approved",
    "message": "",
    "reviewNote": "",
    "reviewedAt": "2026-10-27T12:17:52.123148+05:00",
    "createdAt": "2026-10-27T12:17:52.120102+05:00"
  }
}
```
- `verified` is the badge. `verifiedAt` is present only while `verified` is true.
- `canApply` is the single flag that decides whether to show **Apply**. Do not work it out from `status` yourself.
- `request` is the driver's **latest** request, whatever became of it. It is absent if they never asked. `reviewNote` and `reviewedAt` are present only once an admin has answered.
- `kind` is `identity` today. Show it as a label if you want, but do not branch on it yet.

**Where the badge appears.** Treat a missing field as `false`:

| Where | Field |
|---|---|
| `GET /api/v1/driver/info` | `data.driverDetails.verified` |
| `GET /api/v1/user/info` | `data.user.driver.verified` (present only while the account holds the driver role) |
| `GET /api/v1/ride?ride_id=`, `GET /api/v1/ride/filtered`, `GET /api/v1/driver/rides`, and each of a ride's `childRides` | `driverVerified`. **It is left out entirely when the driver is not verified**, so read it as `ride.driverVerified === true` |
| `GET /api/v1/admin/drivers` | `details[].verified` |

Rides carry only the flag, not the request. A rider never learns when or why somebody was (not) verified.

---

## 45. Endpoints

### 45.1 Driver (driver token)

**Where do I stand.** `GET /api/v1/driver/verification`. Returns `VerificationStatus`. A driver who never asked gets `{ "verified": false, "canApply": true }` with no `request`.

**Apply.** `POST /api/v1/driver/verification`. The body is **optional**:
```json
{ "message": "Please verify me" }
```
- `message` is optional, at most 300 characters, no `<` or `>`. `kind` is optional and defaults to `identity`; do not send it today.
- Returns `VerificationStatus` with `message: "Verification requested"`, `request.status: "pending"` and `canApply: false`.
- Refused while a request is waiting and for somebody already verified (see section 47).

**Withdraw.** `DELETE /api/v1/driver/verification?request_id=<request.id>`. No body.
- Only a `pending` request can be taken back. Returns `VerificationStatus` with `message: "Verification request withdrawn"`, `request.status: "withdrawn"` and `canApply: true`.

### 45.2 Admin console (admin token)

**List.** `GET /api/v1/admin/verifications?status=pending&kind=identity&page=1`
- `status`: `pending` (the default), `approved`, `rejected`, `withdrawn`, `revoked` or `all`. `kind` is optional. `page` starts at 1; a bad page falls back to 1, like every list.
- Newest first. Response:
```json
{ "code": 200, "message": "Success", "data": { "totalPages": 1, "verifications": [ {
    "id": "582880bb-bb86-4917-b31e-48e9666b861c",
    "userId": "dfe60346-0248-41da-a731-d5cd4f56b1c8",
    "userName": "Owner Driver", "userMobile": "+923401217441",
    "role": "driver", "kind": "identity", "status": "pending",
    "message": "Please verify me",
    "rating": "5.00", "numberOfVotes": "1",
    "verified": false,
    "documents": [],
    "createdAt": "2026-10-27T12:17:52.075981+05:00"
} ] } }
```
- `reviewNote`, `reviewedBy` (the admin's id) and `reviewedAt` appear once answered. `verified` is whether the driver holds the badge **now**, which can differ from `status` (a driver with an old `approved` request who was later revoked on another request).
- `documents` is always `[]` today. It is where uploaded KYC documents will be listed; render nothing for an empty list.

**Decide.** `PATCH /api/v1/admin/verification?request_id=<id>` with
```json
{ "action": "approve" }
```
or `{ "action": "reject", "note": "The photo is not clear, please apply again" }`, or `{ "action": "revoke", "note": "The licence on file has expired" }`.
- `approve` and `reject` work on a `pending` request; `revoke` works on an `approved` one.
- `note` is **required** for `reject` and `revoke` (at most 300 characters). The driver is shown it as it is. It is optional for `approve`.
- Response: `{ "code": 200, "message": "Verification updated successfully", "data": null }`. Refetch the list.
- An answered request cannot be answered again. A request the driver withdrew in the meantime is refused with `This verification request was not found or has already been answered`.

---

## 46. Push notification

| `data.type` | Title | Sent to | When |
|---|---|---|---|
| `verification_decision` | Verification Update | The driver | An admin approves, rejects or revokes |

Bodies: `You are now a verified driver. The verified badge shows next to your name.`, `Your verification request was not approved: <note>`, `Your verified badge was removed: <note>`. `data` carries `requestId` and `status` (`approved`, `rejected` or `revoked`).

Route the push to the **Get verified** screen and refetch `GET /api/v1/driver/verification`. Also refetch `GET /api/v1/driver/info` so the profile badge updates without a restart.

---

## 47. Screens and behaviour

1. **Driver app: Get verified** (a row in the profile or settings; show the badge on the profile header when `verified`). Build it from `GET /api/v1/driver/verification`:
   - `verified: true`: a "Verified" state with `verifiedAt`. No buttons.
   - `request.status == "pending"`: "Waiting for review", submitted date, and **Withdraw request** with a confirmation.
   - `request.status == "rejected"` or `"revoked"`: show `reviewNote` as the reason, and **Apply again** (when `canApply`).
   - `request.status == "withdrawn"`, or no `request`: **Apply**, with an optional message field.
   - Show **Apply** only when `canApply` is true. After any call, replace the screen state with the returned `VerificationStatus`; every one of them returns it.
2. **Rider app.** Show a small verified tick next to the driver's name on ride cards, search results and the ride detail, when `ride.driverVerified === true`. Show nothing when it is absent. Do not show "not verified".
3. **Admin console: Verifications.** Tabs for `pending` (the default), `approved`, `rejected`, `revoked`, `withdrawn`, each a call to the list with that `status`. A pending row has **Approve** and **Reject**; an approved row has **Revoke**. Reject and Revoke open a required note field. Disable Approve on a row whose `verified` is already true.
4. **Keeping fresh.** Refetch the status when the screen opens and on the `verification_decision` push. A stale button is safe: it comes back as a refusal with a message, never as a wrong change.

---

## 48. Refusals, Postman and done when (Part G)

Show `message` as it is. HTTP 400 unless noted.

| Call | When | `message` |
|---|---|---|
| `POST /driver/verification` | A request is already waiting | `You already have a verification request waiting for an answer` |
| `POST /driver/verification` | The driver is already verified | `You are already verified` |
| `POST /driver/verification` | `kind` is not one this driver can ask for | `kind is invalid` |
| `POST /driver/verification` | `message` over 300 characters, or contains `<` or `>` | a message naming the field |
| `DELETE /driver/verification` | The request is not theirs, is already answered, or does not exist | `This verification request was not found or has already been answered` |
| `PATCH /admin/verification` | `reject` or `revoke` without a `note` | `A reason is needed to reject or revoke a verification` |
| `PATCH /admin/verification` | The request is already answered or withdrawn, or does not exist | `This verification request was not found or has already been answered` |
| `PATCH /admin/verification` | `revoke` on a request that is not `approved` | `Only an approved verification can be revoked` |
| `PATCH /admin/verification` | `action` is not `approve`, `reject` or `revoke` | `action is invalid` |
| `GET /admin/verifications` | `status` or `kind` is unknown | `status is invalid`, `kind is invalid` |
| Any `/driver/verification` call | The token is not a driver's (`403`) | `Operation is not permitted` |
| Any `/admin/verification*` call | The token is not an admin's (`403`) | `Operation is not permitted` |

**A driver who gives up driving** loses their requests and their badge. If they take driving up again later they start unverified with no history, so treat "no `request`" as normal after a role change.

**Postman.** The collection **SathSawari API** has a new folder **13 · Verified Badge**: *Driver · Verification Status*, *Driver · Apply For Verification*, *Driver · Withdraw Verification Request*, *Admin · Verification Requests*, *Admin · Decide A Verification Request* and *Where The Badge Shows*. Each carries the recorded success and every refusal in the table above. The apply request saves `verification_request_id`, which the withdraw and decide requests use, so the folder runs top to bottom.

- [ ] The driver's Get verified screen is built from `VerificationStatus` and shows Apply only when `canApply` is true.
- [ ] Pending requests can be withdrawn; rejected and revoked ones show their `reviewNote`.
- [ ] The profile shows the badge from `driverDetails.verified` / `user.driver.verified`.
- [ ] Ride cards, search results and the ride detail show the tick for `driverVerified === true` and nothing otherwise.
- [ ] `verification_decision` pushes open the Get verified screen and refresh the status and the profile.
- [ ] The admin console lists requests by status and offers Approve, Reject and Revoke, with a required note for the last two.

---

## 49. Part H: share links, in one minute

Rides and ride requests already have a share link (`openUrl`). Shifts, shift requests and Pick & Drop services get one too, and every one of them is the same thing to the app: a URL on the public site that redirects into the app.

| Thing | Link | Opens the app at | How long it works |
|---|---|---|---|
| Shift | `https://sathsawari.com/s/<code>` | `?page=shift&shift_id=<id>` | While the shift is active. Temporary: it stops when the shift is deleted or its end date passes. |
| Shift request | `https://sathsawari.com/sr/<code>` | `?page=shiftrequests&request_id=<id>` | While the request stands. Temporary: it stops when the passenger takes it back or their account goes. |
| Pick & Drop service | `https://sathsawari.com/p/<code>` | `?page=pickdrop&service_id=<id>` | **Persistent.** The same link for the service's whole life, until the owner stops offering it. |
| Pick & Drop advertisement | `https://sathsawari.com/ad/<code>` | `?page=advertisement&advertisement_id=<id>` | **Persistent.** The advertisement's own link while it exists and its service is offered; expired after the owner deletes it or disables the service. |

A link that no longer works redirects to `?page=expired`, the page rides already use. The server only redirects, it never returns data from a link: when the app opens on `shift_id`, `request_id` or `service_id` it reads the thing with the signed-in user's own token, so who may see what does not change.

## 50. Where `openUrl` comes from

Always use the string as given, never build a link from an id.

| Call | Field |
|---|---|
| `POST /shift` | `data.openUrl` |
| `GET /shift`, `/shift/mine`, `/shift/detail`, `/passenger/shifts`, `/passenger/shift/detail` | `shift.openUrl` / each row's `openUrl`. **Left out when the shift is not active**, so hide the Share button when it is missing. |
| `POST /passenger/shift/request` | `data.openUrl` |
| `GET /passenger/shift/requests`, `GET /shift/requests` | each request's `openUrl` |
| `POST /pickdrop` | `data.openUrl` |
| `POST /pickdrop/advertisement` | `data.openUrl` |
| `GET /pickdrop/advertisements` (owner), `GET /pickdrop/advertisements/search` | each advertisement's `openUrl` |
| `GET /pickdrop`, `GET /passenger/pickdrop` and the service searches | `service.openUrl` / each row's `openUrl`. **Left out for a disabled service.** |

## 51. The persistent service link

- Put a Share button on the owner's service screen and on a service's detail. It sends `openUrl` through the system share sheet.
- The link survives the owner renaming the service. It stops opening anything the moment they disable it, and a disabled service shows no `openUrl`.
- A driver who disables the service and later enables a new one gets a **new** service with a **new** link. The old link keeps landing on the expired page, so on that screen say "This service is no longer offered".
- Anybody who opens it, member or not, lands on the service page. What the page shows depends on `myStatus`, as it already does for search results.

## 52. Handling an opened link

1. Parse `page`. For `shift`, `shiftrequests`, `pickdrop` and `advertisement` (open the advertisement's service page from the search item's `serviceId`, highlighting the advertisement), route to that screen with the id and fetch it with the existing detail call (`GET /shift/detail`, `/passenger/shift/detail`, the request lists, `GET /pickdrop` or the search).
2. Not signed in: go through sign in, then continue to the same screen with the same id.
3. The detail call refusing (the person has no access to that shift, say) is shown as its `message`. A shift link gives nobody access to a shift they are not on.
4. `?page=expired` shows the existing expired screen.

## 53. Postman and done when (Part H)

The collection has a new folder **14 · Share Links** with *Open A Shift Link*, *Open A Shift Request Link* and *Open A Pick & Drop Service Link*, each with the recorded 302. These are not under `/api/v1`. The create requests of folders 2, 5 and 6 save `service_code`, `shift_code` and `shift_request_code`, which the folder uses, so it runs after them. Newly created shifts, requests and services in the other folders now show `openUrl` in their recorded responses.

- [ ] A Share button on the shift, the shift request and the service screens, using `openUrl` as given, hidden when it is missing.
- [ ] Opening `?page=shift`, `?page=shiftrequests` and `?page=pickdrop` routes to the right screen, through sign in when needed.
- [ ] `?page=expired` is shown for a finished shift, a request taken back and a disabled service.
- [ ] Nothing is cached about a link: a service's link is fixed, but whether it works depends on the owner.

## 54. Part I: the admin console backend, in one minute

These are the screens that looked finished but had nothing behind them, plus the missing team features. Everything is under `/api/v1/admin` unless it says otherwise, with the admin's `sessionId`.

| Screen | Now backed by |
|---|---|
| Users → Admins tab, Add Admin | `GET/POST/PATCH/DELETE` admin accounts (section 55) |
| Roles and what each can do | a fixed role per admin, `permissions` on login and `GET /admin/me` (section 55) |
| Password change / reset | `POST /admin/password`, `POST /admin/password/reset` |
| Audit log | `GET /admin/audit` (section 56) |
| Complaint reply (the 404) and workflow | complaints list, detail, assign, status, note, reply (section 57) |
| Broadcast history, editing, scheduling | `GET /admin/broadcasts` and friends (section 58) |
| Settings → Save Settings | `GET/PUT /admin/settings` (section 59) |

**Not built, so keep them disabled or "not connected":** Settings → Danger Zone (Suspend All Drivers, Clear Trip History: deliberately not offered, they are irreversible bulk actions), Add Driver, the OTP screen, edit driver, vehicle status, ride detail, payments, live map, document expiry. Hard-coded credentials in `sign_in_screen.dart` are a frontend change: remove them and change that admin password.

## 55. Roles, permissions and admin accounts

Every admin holds exactly one **fixed** role. The login response's `data.admin` is now `{ id, username, name, role, permissions: [...] }`, and `GET /admin/me` returns the same any time. **Show and hide menus by `permissions`, never by the role name**, so a role can gain a permission later without an app release.

| Role | Can |
|---|---|
| `super_admin` | everything; the only role that opens the audit log and manages admins |
| `operations` | overview, users (view, suspend, delete), verifications, rides and shifts, broadcasts, complaints (view) |
| `support` | overview, users (view), rides, broadcasts (view, send), complaints (view and manage) |
| `finance` | overview, users (view), rides, settings (view and edit) |

Permissions: `overview.view`, `users.view`, `users.manage`, `verifications.manage`, `rides.view`, `broadcast.view`, `broadcast.send`, `complaints.view`, `complaints.manage`, `settings.view`, `settings.manage`, `admins.manage`, `audit.view`.

- A request the role may not make answers **403** with `Your admin role is not allowed to do this`. Show it as given. Do not treat it like an expired session (401).
- The role is read on every request. When a super admin changes someone's role or suspends them, that admin's session **ends** (their next call is 401): send them to sign in again, where the new permissions arrive.
- Existing admins became `super_admin`.

| Call | Body / query | Notes |
|---|---|---|
| `GET /admin/admins` | `page`, `search`, `role`, `status` | `admins[]: { id, username, name, mobile, role, status, createdAt }`, `totalPages` |
| `POST /admin/admin` | `{ username, name, password, role }` | `data` is the new admin. 400 if the username is taken (any case), the password is weak (upper, lower, digit, special) or the role is unknown |
| `PATCH /admin/admin?admin_id=` | any of `{ name, role, status }` (`active`/`inactive`) | Nobody changes their **own** role or status (400): ask another super admin |
| `POST /admin/password/reset?admin_id=` | `{ newPassword }` | Signs that admin out everywhere |
| `DELETE /admin/admin?admin_id=` | | Not yourself. Their audit entries stay |
| `POST /admin/password` | `{ currentPassword, newPassword }` | Any admin, own account. Other sessions end, this one stays |

All need `admins.manage` except the last, which any admin may call.

## 56. Audit log

`GET /admin/audit` (`audit.view`, super admin only). Query: `page`, `admin_id`, `action` (a **prefix**: `driver.` finds every driver action, `admin.login` only logins), `target_type`, `target_id`, `from`, `to` (`YYYY-MM-DD`, both days included). Newest first.

`entries[]: { id, adminId, adminUsername, adminName, action, targetType, targetId, detail, ip, createdAt }`, plus `totalPages`.

Actions you will see: `admin.login`, `admin.create`, `admin.update`, `admin.delete`, `admin.password.change`, `admin.password.reset`, `driver.status`, `driver.delete`, `passenger.status`, `passenger.delete`, `verification.approve`, `verification.reject`, `verification.revoke`, `broadcast.send`, `broadcast.cancel`, `announcement.create`, `announcement.update`, `announcement.delete`, `complaint.update`, `complaint.note`, `complaint.reply`, `settings.update` (its `detail` is `key: old -> new` for each setting changed). Show unknown actions as their raw string rather than failing. Verifications already show `reviewedBy`; a per-record history is `?target_type=...&target_id=...` on this call.

## 57. Complaints

**The driver and passenger apps** (any signed-in user, `/api/v1/user/...`):

| Call | Notes |
|---|---|
| `POST /user/complaint` `{ category, subject, message, rideId? }` | `category`: `ride`, `payment`, `driver`, `passenger`, `safety`, `app`, `other`. Subject up to 120, message up to 2000 characters, no `<` or `>`. **Five** complaints may wait for an answer at once, the sixth is 400. `data.id` |
| `GET /user/complaints?page=` | their own, newest first |
| `GET /user/complaint?complaint_id=` | the complaint and `thread[]: { id, fromAdmin, body, createdAt }`. Internal notes are never included |
| `POST /user/complaint/message?complaint_id=` `{ body }` | a follow-up; a resolved complaint reopens |

A reply pushes `complaint_reply` with `complaintId` in the data: open that complaint's thread.

**The console:**

| Call | Permission | Notes |
|---|---|---|
| `GET /admin/complaints` | `complaints.view` | `page`, `status` (`open`, `in_progress`, `resolved`, `all`), `category`, `assigned` (`me`, `none` or an admin id), `search` (subject, message, name, mobile) |
| `GET /admin/complaint?complaint_id=` | `complaints.view` | `complaint` and `thread[]: { id, kind, authorId, authorName, body, createdAt }`, `kind` is `user`, `reply` or `note` (internal, style it differently) |
| `PATCH /admin/complaint?complaint_id=` | `complaints.manage` | any of `{ status, assignedTo }`; `assignedTo: ""` unassigns, anything else must be an active admin (400 otherwise). `resolved` sets `resolvedAt` |
| `POST /admin/complaint/note?complaint_id=` `{ body }` | `complaints.manage` | admins only |
| `POST /admin/complaint/reply?complaint_id=` `{ body }` | `complaints.manage` | the user sees it and is pushed. Moves an open complaint to `in_progress` and assigns it to the replier if nobody owns it |

Hide the manage actions when `complaints.manage` is missing: `operations` can look but not touch.

## 58. Broadcast history, scheduling and editing

- `GET /admin/broadcasts` (`broadcast.view`): `page`, `kind` (`notification` or `announcement`, omit for both). `messages[]: { id, kind, audience, type, title, message, link, sent, scheduledAt, sentBy, sentByName, createdAt }`. `sent` is false while a message is scheduled or a push is waiting to go out. Older messages have no sender.
- `POST /admin/broadcast` and `POST /admin/announcement` take an optional `scheduleAt` (ISO time, in the future, at most 90 days out; 400 otherwise). A scheduled announcement stays off the public board until then; a scheduled push goes out at the next worker tick after it.
- `PATCH /admin/announcement?announcement_id=` with any of `{ title, message, link, type, scheduleAt }`; `DELETE /admin/announcement?announcement_id=`. Both need `broadcast.send` and take effect on the public board at once.
- `DELETE /admin/broadcast?broadcast_id=` cancels a push that has **not gone out**; one already sent answers 400 "already gone out". A sent push cannot be recalled, so offer Cancel only where `sent` is false.

## 59. Settings

`GET /admin/settings` (`settings.view`) returns `{ settings: { key: value }, definitions: [{ key, kind, default, min, max }] }`. Build the form from `definitions` (`kind`: `number`, `int`, `bool`, `text`, `list`), so a new setting needs no app release. `PUT /admin/settings` (`settings.manage`) takes `{ settings: { ... } }` with **only the keys that changed**; every value is checked and one bad value refuses the whole save (400 names the key). It answers with all settings, which replaces the form's state.

Keys: `farePerKm`, `baseFare`, `commissionPercent` (0–100), `serviceAreas` (list of names), `otpExpirySeconds` (30–900), `otpMaxAttempts` (1–10), `minAppVersion`, `latestAppVersion`, `maintenanceMode`, `maintenanceMessage`.

Be clear on screen about what each does today: the apps read **`GET /api/v1/app/config`** (open token), which returns only `maintenanceMode`, `maintenanceMessage`, `minAppVersion`, `latestAppVersion` and `serviceAreas`; the **driver and passenger apps must check it on launch** and show a maintenance screen or an update prompt. Fares, commission and the OTP rules are stored for the console and reports but the server does not yet apply them to rides or to OTP sending, so label them as such rather than implying a live effect.

## 60. Postman and done when (Part I)

The collection has a new folder **15 · Admin Console: Roles, Audit, Complaints, Settings** run with the super admin (`admin_session`) and the passenger of folder 3, plus *Who Am I* saving `admin_id`. Requests carry real recorded responses, including the 403 a `support` admin gets on the admin list and a `finance` admin on a broadcast. Folder 0's *Broadcast A Notification* and *Post An Announcement* now show `scheduleAt`.

- [ ] Menus, buttons and routes follow `permissions`; a 403 shows its message and does not sign the admin out.
- [ ] A 401 after a role change or suspension sends the admin to sign in, where the new permissions arrive.
- [ ] Admins tab lists, adds, changes role or status, resets passwords and deletes, and refuses self changes with the server's message.
- [ ] Audit log screen with the filters; super admin only.
- [ ] Complaint workflow in the console and the complaint screens in both apps, with the `complaint_reply` push opening the thread.
- [ ] Broadcast history with scheduled messages, edit and delete for announcements, cancel only for unsent pushes.
- [ ] Settings form built from `definitions`, saving only changed keys; both apps read `/app/config` on launch.
- [ ] Nothing wired to Danger Zone, Add Driver or OTP: they stay marked "not connected".

## 61. Part J: pictures, ride edits, basic info, mobile change, in one minute

| Need | Call |
|---|---|
| Profile picture, upload or replace | `POST /user/picture` (multipart, field `picture`) |
| Remove it | `DELETE /user/picture` |
| Car picture when adding a car | `POST /vehicle/register` as **multipart** with the file in `picture` |
| Car picture afterwards | `POST /vehicle/picture?vehicle_id=` (multipart: `picture` and `pin`) |
| Change a ride's time or places | `PATCH /driver/ride/update?ride_id=` (new body fields) |
| Edit name and gender | `PATCH /user/info` |
| Change the mobile number | `POST /user/mobile`, then `POST /otp/verify` with `UPDATE_MOBILE` |

## 62. Pictures

- **Upload**: `multipart/form-data`, the file in the field **`picture`**. JPEG, PNG or WebP only, at most **5 MB** and 8000 px on a side. The server checks the file's content, not its name or the `Content-Type` you send, so compress and resize on the phone before sending and show the server's `message` when it refuses (400).
- **Address**: the response and later reads give a full URL (`profilePicture` on `GET /user/info` and `PATCH /user/info`, `picture` on each vehicle from `GET /vehicle/` and the admin lists, and in the register and replace answers). Use it as given, never build one from an id. It is empty (`""`) when there is none, so show your placeholder.
- **The file never changes at an address**: a replaced picture gets a **new** URL and the old one stops working. Cached images are therefore safe forever, and the app must read the new URL from the response rather than keep the old one.
- A refused upload leaves the current picture exactly as it was.

| Call | Notes |
|---|---|
| `POST /user/picture` | any signed in user. Answers `{ profilePicture }` |
| `DELETE /user/picture` | removes it. Reading `/user/info` then gives `""` |
| `POST /vehicle/register` | **JSON still works**, no picture. To send the photo, switch the whole request to multipart: `vehicleNumber`, `vehicleInfo`, `numberOfSeats`, `hasAC`, `hasHeating` (`true`/`false` as text), `pin` and the file `picture`. The answer adds `picture`. A bad picture, wrong pin or taken plate refuses the **whole** registration and nothing is kept, so the plate is not used up |
| `POST /vehicle/picture?vehicle_id=` | the vehicle's own driver, multipart with `pin` and `picture`. Adds or replaces. 400 for a wrong pin or a vehicle that is not theirs |

The picture on registration is optional on the server. If the product wants the photo mandatory, enforce it in the app before sending.

## 63. Editing a ride before it starts

`PATCH /driver/ride/update?ride_id=` already took `numberOfSeats` and `status`. It now also takes, all optional and only what is sent changes:

`startDatetime`, `estimatedEndDatetime` (`YYYY-MM-DD HH:MM:SS`, Pakistan time, same as creating), `startLocation`, `endLocation`, `routePoints` (the **whole** new list), `routeDetails`.

- **Window**: allowed until **30 minutes before the ride starts** (by its current start). After that the answer is 400 `A ride can only be changed until 30 minutes before it starts`. Hide or disable the edit action from 30 minutes out, but still handle the 400, the clock may differ. Seats can still be changed after that, as before.
- The creation rules apply to the result: nothing in the past, start at most 30 days ahead, end not before start, at most 2 days long, two different places, no `<` or `>`. A time that overlaps another ride of the same driver or vehicle is refused with the same message creating gives.
- A closed ride cannot be edited (400 `A closed ride cannot be changed`). Only the ride's own driver may edit (400 otherwise).
- The answer is a plain success: read the ride again for the new values. Riders with an account holding a seat get a push of type **`ride_updated`** (`rideId` in the data, title "Your ride was changed"): open that ride. Riders who booked by phone number alone are not notified, so tell the driver to call them.
- Editing one ride of a recurring series changes only that ride.

## 64. Editing basic info

`PATCH /user/info` with any of `{ name, gender }` (`male` or `female`). The name is trimmed and spaces collapsed, 2 to 50 characters, no `<` or `>`. The answer is the whole profile (same as `GET /user/info`), so replace the app's cached user with it. Sending nothing to change is 400. The mobile number and status cannot be changed here.

## 65. Changing the mobile number

Two steps, nothing changes until the second succeeds.

1. `POST /user/mobile` with `{ newMobileNumber, password }`. The password proves it is the owner. The number must be Pakistani (`+92...`), valid, not the current one, and not registered to anybody. A code is sent to the **new** number; `data.tempOTP` is present only where the server allows it (test servers). Asking again sends a fresh code, within the normal limit (too many sends is 429).
2. `POST /otp/verify` (open token) with `{ mobile: <the NEW number>, otp, operation: "UPDATE_MOBILE" }`. Success is `Your mobile number was updated successfully`.

After it: the user **signs in with the new number**, the old number stops working at login, and the **current session stays valid** (no need to sign in again). Refresh `/user/info` to show the new number. A wrong or used code, or a number somebody registered in the meantime, is 400 and the account stays where it was. A request nobody confirms expires with the code. Sub accounts cannot change a number (they use their parent's): hide the action for them.

Rides booked earlier **by the old number** keep that number, so such a rider may stop seeing those bookings as theirs. Say so on the confirmation screen if that matters to the product.

## 66. Postman and done when (Part J)

New folder **16 · Profile, Pictures, Ride Edits** with real recorded responses, including the multipart requests (choose a file for `picture`), the refusals, and a *Change Mobile* pair that carries `mobile_otp` from the first call to the second. *Update Ride* in folder 8 documents the new fields and shows the 30 minute refusal. *Register Vehicle (7 seats)* points to the multipart form.

- [ ] Profile screen: choose or take a photo, upload, show `profilePicture`, remove; refusals shown by `message`.
- [ ] Add-car flow: photograph the car and send it with the registration as multipart; JSON path kept when there is no photo. Car screens show `picture`, with a placeholder when empty.
- [ ] A way to replace a car's picture later.
- [ ] Ride screen: edit time, places and route up to 30 minutes before the start; the 400 for too late is handled; riders see the `ride_updated` push.
- [ ] Edit profile screen for name and gender.
- [ ] Mobile change: password, code to the new number, resend, confirm; signs in with the new number afterwards; hidden for sub accounts.

## 67. Part K: seeing a service's shifts, editing running shifts, term shifts, in one minute

Four things, all on endpoints that already exist or sit next to them:

1. A passenger sees **every shift of the services they belong to**, not only the ones they ride.
2. The owner may change a shift **after it has started** (driver, vehicle, route, days, passengers). Everybody involved gets a push. This needed no new endpoint, only that the app stops hiding the edit screens once `startDate` is behind us.
3. A **term shift** (`term: true`) is the long running kind, monthly or whatever dates the owner picks. It always has an `endDate`. The owner is warned a week before it ends and can **extend** it.
4. A passenger can **ask for a seat** on a term shift. The owner approves or rejects.

## 68. Seeing a service's shifts (passenger)

| Call | What |
|---|---|
| `GET /passenger/pickdrop/shifts?page=` | Every shift of every service the passenger belongs to. Optional `service_id` (one service, refused if they are not in it), `term=true\|false`, and the same `status`, `day_of_week`, `search`, `start_time`, `end_time` as the other shift lists. |
| `GET /passenger/shift/detail?shift_id=` | Now works for any shift of a service they belong to. |

Every shift row (this list, `/passenger/shifts`, the detail) gained:

| Field | Meaning |
|---|---|
| `term` | long running shift |
| `endingSoon` | a term shift within seven days of its end (the owner sees this, riders do not need it) |
| `myStatus` | `on_shift`, `request_pending`, or missing |
| `canRequestSeat` | show the *Ask for a seat* button: a term shift, active, a free seat, and not already on it or waiting |

What a passenger who is **not** riding does not get: the driver's mobile number, the list of riders, the shift's announcements. The route, seats and driver name are shown. A passenger who is not in the service gets a 400 on both calls.

## 69. Changing a running shift (owner)

`PATCH /shift` and `PUT /shift/passengers` are unchanged. They were never blocked once a shift started, only once it was completed or deleted. A trip still ahead follows the edit completely. A trip already under way keeps its route and times, but **its driver and vehicle can be replaced** (section 73). Pushes: `shift_updated` to the riders, the driver and the vehicle's owner (the old and the new driver, and the old and the new vehicle's owner, when those change), `shift_passenger` to a passenger added, moved or removed.

## 70. Term shifts and extending them

- `POST /shift` takes `term: true`. It then needs `endDate`, at most 366 days from today, otherwise 400. A term shift cannot be made open ended later.
- `PATCH /shift/extend` with `{shiftId, endDate}`. Owner only, term shifts only, active only, and the new date must be later than the current one. It runs the clash checks over the longer run, so it can be refused because the driver, vehicle or a rider is busy. The response is the shift detail. Riders, the driver and the vehicle's owner get a `shift_updated` push titled *Shift Extended*.
- Seven days before the end the **owner** gets a `shift_ending` push ("ends on … with N passenger(s) on it"). Once per end date: extending moves the end date and arms it again. Nobody else is pushed. On the owner's list use `endingSoon` to flag the row and offer *Extend*.
- When the end date passes the shift becomes `completed` as before and can no longer be extended. The owner builds a new one.
- `term=true|false` narrows `GET /shift`, `/shift/mine`, `/passenger/shifts`.

## 71. Seat requests

Passenger:

| Call | Body / query | Notes |
|---|---|---|
| `POST /passenger/shift/join` | `{shiftId, locationSequence, note}` | `locationSequence` is the stop they board at, 1 to the route length. Only a term shift of a service they belong to, active, with a free seat, one waiting request per shift. Returns `{requestId}`. |
| `DELETE /passenger/shift/join?request_id=` | | Withdraw until it is decided. |
| `GET /passenger/shift/joins?status=&page=` | | `status`: `pending`, `approved`, `rejected`, `withdrawn`, `cancelled`, `all` (default). Each row has the shift, the stop and time, the seats left, `decisionNote`. |

Owner:

| Call | Body / query | Notes |
|---|---|---|
| `GET /shift/joins?status=&shift_id=&page=` | | Waiting by default, oldest first. Rows carry the passenger's name and mobile. |
| `PATCH /shift/joins` | `{decisions: [{requestId, approve, reason}]}` | Up to 80, each its own transaction. Response `{applied: [], skipped: []}`; a skipped row has `reason` (shift full, a clash, already decided, the passenger left). A skipped request stays waiting unless it was already decided. |

Approving puts the passenger on the shift exactly as the owner's own add does, so seat counts, clashes and the "driver cannot ride their own shift" rule all still apply. Pushes: `shift_join_request` to the owner on a new request; `shift_passenger` ("You have been added…") to the passenger on approval, `shift_join_decision` with the reason on rejection. Waiting requests become `cancelled` when the shift is deleted or ends, or the passenger leaves the service or stops riding.

## 72. Postman and done when (Part K)

New folder **17 · Term Shifts, Seat Requests & Browsing** with recorded responses for every call above, including the refusals. *Create Shift* in folder 5 mentions `term`.

- [ ] Passenger home: a tab or section listing the service's shifts (`/passenger/pickdrop/shifts`), with a *Term* filter, using `myStatus` and `canRequestSeat`.
- [ ] Shift detail for a shift the passenger is not on: route, seats, driver; no rider list.
- [ ] *Ask for a seat*: pick a stop from the route, optional note; pending state; withdraw; list of my requests with the decision and its reason.
- [ ] Owner: create a shift as *term* (end date required, 366 days at most); `endingSoon` badge and an *Extend* action; handle the 400 for a clash.
- [ ] Owner: a seat requests screen (waiting by default) with approve/reject in bulk; show `skipped` reasons.
- [ ] Edit screens stay available on a running shift.
- [ ] Handle the new push types `shift_ending`, `shift_join_request`, `shift_join_decision`, each carrying `shift_id` and `service_id`.

## 73. Handing over a trip that is under way

A car breaks down and another is sent, or a driver cannot go on: the owner replaces the driver and/or the vehicle **while the trip is `in_transit`**. It is the same call as any other edit, `PATCH /shift` with `driverId` and/or `vehicleId` (section 69). Nothing new to call.

What happens to the trip under way:

- It keeps its route, its times, the stops already reached and the passengers on it. Only its driver and vehicle (name, mobile, number) change.
- From that moment **only the new driver** can `POST /shift/trip/reached` for it. The old driver gets a 400 `You are not the driver of this shift`. The new driver sees it under `GET /shift/trips?status=in_transit` and `GET /shift/trip`.
- A trip that is due but whose driver never started it goes to the replacement the same way.
- The replacement must not be on another trip that is under way (their own, or the vehicle's). The call is refused with `... is on another trip that is under way, so it cannot take over this one`. Show it as is.
- Seats, clashes and eligibility are checked as for any driver or vehicle change, so a vehicle that cannot seat the shift's passengers is refused.

Pushes (all carry `shift_id` and `service_id`):

| To | Type | Title | Meaning |
|---|---|---|---|
| New driver | `shift_assigned` | *Take Over A Trip* | open the trip and carry on marking stops |
| Old driver | `shift_assigned` | *Shift Assigned* | "You are no longer driving the trip ..." |
| Each passenger travelling on that trip (not those marked absent) | `shift_updated` | *Your Trip Has A New Driver* | the driver's name, mobile and the vehicle number |
| The shift's other parties | `shift_updated` | *Shift Updated* | as for any edit |

App work:

- [ ] Owner: the shift edit screen stays available for a shift whose trip is under way; on it, offer *Replace driver* and *Replace vehicle* and say plainly that the trip carries on with the replacement.
- [ ] Driver: when the push *Take Over A Trip* arrives, deep link to the trip detail (`GET /shift/trip?shift_id=&date=` with today's date). When the old driver opens a trip that is no longer theirs, handle the 400 by leaving the trip screen.
- [ ] Passenger: on *Your Trip Has A New Driver* refresh the live trip and show the new driver and vehicle number.
- [ ] Postman: folder **17**, request *Hand Over A Trip Under Way*, with the handover, the old driver's refusal and the hand back.

## 74. Part L: the driver marks passengers absent

Until now only a passenger could mark themselves absent. Now **the driver of a trip** can mark passengers absent, or present again, either ahead of the day (a passenger phoned to say so) or during the trip (a no show at their stop). The owner and the driver see everybody who is absent, and who marked them. Nothing existing changes shape. Only fields are added.

**Mark passengers.** `PATCH /api/v1/shift/trip/attendance` (driver token)
```json
{ "shiftId": "af0a64b1-…", "date": "2026-12-01", "passengerIds": ["3d00af50-…", "…"], "status": "absent" }
```
- `status` is `absent` or `present`. 1 to 100 passengers, each once.
- **Who:** only the driver of that day's trip. The owner, another driver or a passenger gets 400 `You are not the driver of this shift`.
- **When:** while the trip is `scheduled` (any day up to 90 days ahead, even one not written yet) or `in_transit`. A `completed` or `missed` trip is refused (`This trip is already completed` / `...closed as missed`).
- **All or nothing:** a passenger who is not on that trip refuses the whole call, `Not travelling on this trip: <ids>`. Nobody is marked.
- **During the trip:** a stop whose passengers are all absent can then be gone past (it becomes `skipped`), so the flow for a no show is *mark absent → mark the next stop reached*. A passenger whose stop was already **skipped** cannot be marked present again (`Stop N (place) was gone past without them, ...`). A passenger at a stop already **reached** can be, for a late arrival or a wrong tap.
- Marking someone what they already are changes nothing and sends no push.
- The response is a full **`TripDetailResponse`** (message `Attendance updated successfully`). Render it directly.

**New fields on `TripDetailResponse`** (owner, driver and passenger views of `GET /shift/trip` and `GET /passenger/shift/trip`, and the responses of start, reached and this call):
- `absent`: everybody not travelling that day, in route order, the same entries as in `stops[].passengers`. Always present, `[]` when nobody is absent.
- Every attendance entry has `markedBy`: `"passenger"` (they marked themselves), `"driver"` (the driver did), or `""` (nobody changed it, so present by default). It reflects the **last** change.
- `trip.absentCount` / `trip.presentCount` already existed and now include the driver's marks. So do the absent counts in the owner's trip list, the dashboards and passenger history.

```json
"absent": [
  { "passengerId": "3d00af50-…", "passengerName": "Ayesha", "passengerMobile": "+923401055084",
    "locationSequence": 1, "location": "Blue Area", "time": "10:59",
    "status": "absent", "markedAt": "2026-12-01T10:58:02+05:00", "markedBy": "driver" }
]
```
`passengerMobile` stays owner and driver only, as before.

The passenger can still mark themselves present after the driver marked them absent, until the trip starts (`PATCH /passenger/shift/attendance`, unchanged). `markedBy` then becomes `passenger`.

**Pushes** (type `shift_absence`, title *Passenger Attendance*, data `shiftId`, `serviceId`, `occurrenceDate`):

| To | When | Message |
|---|---|---|
| Each passenger whose attendance changed | always | "Your driver X marked you absent from the shift …" / "… marked you as travelling on the shift …" |
| The owner, once per call | unless the owner is the driver | "Driver X marked N passenger(s) absent from the shift … : names" |

App work:

- [ ] Driver, trip detail: on each passenger row, *Mark absent* / *Mark present*, and a multi-select to mark several at once. While the trip is under way, offer *No show* on the passengers of the stop just reached or the next one, then let the driver mark the next stop reached.
- [ ] Driver, an upcoming trip: the same actions, so a call from a passenger can be recorded ahead of the day.
- [ ] Owner and driver, trip detail: an **Absent** section from `absent`, each with a badge *by driver* / *by passenger* from `markedBy`; keep the counts on the trip lists.
- [ ] Passenger: on a `shift_absence` push, refresh the trip; show "Marked absent by your driver" when their own entry has `markedBy: "driver"`, with the existing *I'm travelling* action while the trip has not started.
- [ ] Show the new refusals as is.
- [ ] Postman: folder **6 · Shifts · Driver**, request *Mark Passengers Absent* (the no show, someone not on the trip, the owner refused, a completed trip refused), and *Trip Detail* → *Owner sees who is absent on a trip*.

---

## Part M (15 Dec): registering a number that is still waiting on its code

## 75. A new refusal from `POST /user/register/{role}`

While a registration is waiting on its code, only the password that started it can start it again, for 15 minutes. Any other password gets `400` with:

> A code has already been sent to this number. Enter it, sign in with the password you registered with, or try again in 15 minutes

Show `message` as it is and offer **Sign in** and **Enter code**. Nothing changes for the same password, for `POST /otp/resend`, or for a number that is not waiting on a code. No request or response fields change.
