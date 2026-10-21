# Backend change: an actionable Dashboard tab for drivers and Pick & Drop owners

## 1. What you are building, in one minute

You are adding a **Dashboard** tab to the SathSawari driver app (Android, Kotlin). Every driver gets the tab, and the owner of a Pick & Drop service sees an extra owner section in it. The backend is on the `feature/shift-management` branch.

- **Two calls fill the tab:**
  - `GET /api/v1/driver/dashboard` for every driver;
  - `GET /api/v1/pickdrop/dashboard` for the owner of an active Pick & Drop service.
- **Every item tells the app what can be done about it.** Each alert, plus the next ride, the next trip and each trip on the road, carries `actions`: ready requests the app sends exactly as given.
- **No endpoint needs to be hard-coded for these actions.** Render a button per action, and send its `method` and `path` with its `body`. Building the screen a `list` action opens is the only per-type work (see 5).
- **Two new endpoints** back the driver's bookings:
  - `GET /api/v1/driver/bookings/pending`
  - `PATCH /api/v1/driver/bookings/reserve`

Conventions:
- Base URL `{{base-url}}`, and every path below starts with `/api/v1`. Auth: `Authorization: Bearer <sessionId>` of the signed-in driver.
- Responses are `{ "code", "message", "data" }`. A refusal is HTTP **400** with a `message` to show as it is. HTTP **403** means the wrong role (a passenger token on a driver route); **401** means the session ended.
- All dates and times are Pakistan time: `YYYY-MM-DD`, `HH:MM`, and ride times as `YYYY-MM-DD HH:MM:SS`.
- Amounts are whole rupees; show them as `Rs 12,500`. Months are `YYYY-MM`; show them as `October 2026`.

---

## 2. Actions: the one thing to build generically

An action looks like this:
```json
{ "kind": "request", "label": "Reserve all", "method": "PATCH", "path": "/api/v1/driver/bookings/reserve",
  "body": { "bookingIds": ["SS-4dff896b-47e7-4827-9632-f7f544a165c5"] } }
```

| `kind` | What the app does |
|---|---|
| `request` | Ask the reader to confirm (`label` + item `message`), then send `method` `path` with `body` as JSON. Show the response `message` as a snackbar, then refetch the dashboard. On 400, show the `message`. |
| `list` | Open the screen for that list: `GET path` (its query is already in it) and render the items. Each item is then acted on with that screen's own calls (5). |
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

## 3. Driver dashboard: `GET /api/v1/driver/dashboard`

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

## 4. Owner dashboard: `GET /api/v1/pickdrop/dashboard`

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
            "passengersPaid": 2, "passengersPartial": 1, "passengersPending": 2, "passengersOwing": 1, "passengersWithClaims": 1 },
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

## 5. What each list opens, and how its items are acted on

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

## 6. Screens and behaviour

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

## 7. Postman and done when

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
- [ ] `request` actions confirm and then send; `list` actions open the screens in 5; `form` actions merge the collected fields into `body`.
- [ ] The attention card merges both lists, shows messages as they are, shows amounts as `Rs`, and shows "All caught up" when empty.
- [ ] Bookings to reserve is a screen with select-all and bulk reserve, and it shows skipped reasons.
- [ ] The next ride and next trip cards show their actions. **Start trip** appears only when the server sends it.
- [ ] Owner fee and payout figures equal the Fees and Driver payments screens.
- [ ] After any action, and on focus, refresh or relevant pushes, the dashboard refetches.
