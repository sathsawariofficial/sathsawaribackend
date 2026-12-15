# Backend change: live location of the van during a shift trip

You are updating the SathSawari mobile app, built with **Kotlin Compose Multiplatform**. Both sides change: the driver side (including service owners) and the passenger side. The backend is on the `feature/shift-management` branch.

**The app is in production and in daily use.** Everything here is new. No existing endpoint, field or push type changes, so change current screens only to add the entry points described below. Confirm with whoever gave you this prompt that the backend has been deployed before releasing.

The source of truth for request and response shapes is the Postman collection **SathSawari API** (`SathSawari-ShiftManagement.postman_collection.json`): **Share Location** and **Trip Location** in folder `6 · Shifts · Driver`, and **Trip Location** in folder `7 · Shifts · Passenger`.

---

## 1. What you are building

While a shift trip is under way, the driver's phone sends its location to the backend, and everybody on the trip sees the van move on a map. Tracking starts when the driver starts the trip and ends when the trip ends.

| Who | Sends location | Sees the map |
|---|---|---|
| Driver of that trip | Yes | Their own position, optional |
| Service owner | No | Yes |
| Owner of the vehicle | No | Yes |
| Passenger on the trip, or the parent of one | No | Yes |

Passengers marked absent for the day can still see it. Nobody else can, and no other person's location is ever collected.

## 2. Do this first: a spike on Android

Before building any screens, prove that tracking works and can pass Google Play review.

The recommended library is the [Traccar Client SDK](https://github.com/traccar/traccar-client-sdk) (`org.traccar:traccar-client-sdk`, Apache 2.0, Kotlin Multiplatform; version 1.1.4 when this was written). It posts to our own backend. No Traccar server is involved.

Its Android manifest **adds permissions to the app**, among them `ACCESS_BACKGROUND_LOCATION`, `ACTIVITY_RECOGNITION` and `RECEIVE_BOOT_COMPLETED`, plus a boot receiver. They would apply to every install, passengers included, and Play requires a declaration and review for background location.

1. Add the SDK, then try removing those three permissions and the boot receiver in the app's manifest (`tools:node="remove"`).
2. Start tracking from a tap while the app is open, then lock the screen and move around for 20 minutes.
3. Check that points keep arriving, on the phone brands the drivers really use.

This has not been tested. **Report the result before going on.** If tracking breaks without the permissions, stop and ask which to take: keep them and go through Play's background location declaration, or write our own small location service (`expect`/`actual`: an Android foreground service of type `location`, and Core Location on iOS).

The SDK is new as a standalone library. Check the API names below against its source for the version you add.

## 3. Conventions

- Base path `https://sathsawari.com/api/v1`. Header `Authorization: Bearer <sessionId>`.
- Every response is `{ "code", "message", "data" }`. A refusal carries a `message` written for the user. **401** means the session ended.
- `shift_id` and `date` (`YYYY-MM-DD`, Pakistan time, today when omitted) identify a trip.
- Times are RFC 3339 with offset.
- A parent reads a child's trip with `X-Sub-Account: <childId>`, as on other passenger endpoints.

## 4. API

### 4.1 Send a point (driver)

`POST /shift/trip/location`

There is no shift id: the server applies the point to the trip the signed in driver is driving. It accepts `application/x-www-form-urlencoded`, which is what the SDK sends, or JSON with the same names.

| Field | Required | Meaning |
|---|---|---|
| `lat`, `lon` | yes | Degrees |
| `speed` | no | **Knots** |
| `bearing` | no | Degrees |
| `accuracy` | no | Metres |
| `timestamp` | no | Seconds since 1970 |

Other fields are ignored. A point older than the last one stored is dropped, still with a 200.

| Status | Meaning |
|---|---|
| 200 | Accepted. `data` is as in 4.2. |
| 409 | Nothing to share for: no trip under way, or sharing time is over. Stop tracking. |
| 400 | Bad point |

### 4.2 Read where the van is

- Owner, driver, vehicle owner: `GET /shift/trip/location?shift_id=&date=`
- Passenger or parent: `GET /passenger/shift/trip/location?shift_id=&date=`

```json
{
  "shiftId": "…",
  "date": "2026-12-14",
  "status": "in_transit",
  "sharing": true,
  "sharingUntil": "2026-12-14T13:34:00+05:00",
  "location": {
    "latitude": 33.6844,
    "longitude": 73.0479,
    "accuracy": 8,
    "speedKmh": 30,
    "bearing": 90,
    "recordedAt": "2026-12-14T13:01:44+05:00"
  }
}
```

- `status`: `scheduled`, `in_transit`, `completed` or `missed`.
- `sharing: false` means there is nothing to follow. `location` and `sharingUntil` are then `null`.
- `location` is also `null` while sharing is on and the driver's phone has not sent anything yet.
- Note `speedKmh` is km/h, although you send knots, and the names are `latitude`/`longitude`, not `lat`/`lon`.
- Only the latest point exists. There is no path history.

### 4.3 Live updates over `/ws/chat`

URL `wss://sathsawari.com/ws/chat`. The same socket carries group chat. If the app already holds a chat socket, **reuse it** and add handlers for these two types.

1. Connect.
2. Within 10 seconds send `{"type":"auth","token":"<sessionId>"}`.
3. Wait for `{"type":"ready","data":{"userId":"…"}}`. An `error` frame means the socket is closed: do not retry with the same session.

| `type` | `data` | What to do |
|---|---|---|
| `trip.location` | Same object as 4.2 | Move the marker, if `shiftId` and `date` match the map that is open |
| `trip.ended` | `shiftId`, `date`, `status`, `sharing: false` | Remove the marker and show that the trip is over |
| `pong` | | Reply to your `{"type":"ping"}` |

- Ignore unknown types.
- The server pings every 30 seconds. Reconnect with backoff (1, 2, 4 … 30 s), and after every reconnect call the `GET` again.
- Keep the socket only while the app is in the foreground.
- A parent's socket receives their children's trips. Reconnect after adding a sub account.
- `trip.ended` is sent when the driver marks the last stop. A trip the system closes later sends no event, so also stop showing it once `sharingUntil` has passed.

## 5. Driver side

### Start and stop

Start tracking after `POST /shift/trip/start` succeeds. Then call `GET /shift/trip/location` and keep `sharingUntil`.

```kotlin
val tracker = sharedTracker(
    Config(
        serverUrl = "https://sathsawari.com/api/v1/shift/trip/location",
        deviceId = userId,
        location = LocationConfig(distanceMeters = 20, intervalSeconds = 10, stopDetection = false),
        buffer = false,
        headers = mapOf("Authorization" to "Bearer $sessionId"),
        // notification text: "Trip in progress, sharing your location"
    )
)
tracker.start() // the SDK's docs show startTracking(activity) on Android, which also asks for permission
```

- `buffer = false` matters. With buffering on, a point the server keeps rejecting blocks every later one.
- The interval, distance and stop detection values are a starting point. Test them with the van waiting at a stop, and check battery use.
- `LocationConfig` also has an accuracy setting. Raise it from the default if the marker drifts.

**The SDK ignores the server's response, so a 409 will not stop it. The app must call `stop()` itself** when any of these happens:

1. The response to `POST /shift/trip/reached` shows the trip `completed`.
2. `sharingUntil` passes (30 minutes after the trip's end time, later if the trip started late).
3. `GET /shift/trips?status=in_transit&page=1` no longer lists the shift. Check about once a minute while tracking. This covers the system closing the trip and the owner handing it to another driver.
4. The driver logs out.

Also:
- On app start, if the driver has a trip under way and is not tracking, offer to resume. If there is none, make sure the tracker is stopped. The SDK saves its config.
- When `sessionId` changes (new login, role change), call `updateConfig` with the new header.
- A driver who was handed a trip already under way needs a **Start sharing location** button on the trip screen.

### Permission and disclosure

Before asking for the location permission, show a short screen: location is shared with the owner and passengers of this trip, only while the trip runs, also with the screen off. If permission is refused, the trip must still start and work as today, with a visible warning that others cannot see the van, and a way to turn it on.

### iOS

Add the `Info.plist` entries the SDK documents (location usage descriptions, motion usage, and the "Location updates" background mode) and check that tracking continues with the screen locked. Apple reviews background location, so the text must say why it is needed.

## 6. Map screen

Recommended: [MapLibre Compose](https://maplibre.org/maplibre-compose/) (`org.maplibre.compose:maplibre-compose`) with OpenFreeMap tiles, style `https://tiles.openfreemap.org/styles/liberty`. Both are free and need no key. The library is in beta, so pin the version. Keep the map's attribution visible.

- **Entry point:** a **Track van** button on trip detail and on any trip card, shown when the trip's status is `in_transit`.
- **On open:** call the `GET` and the trip detail (`GET /shift/trip` or `GET /passenger/shift/trip`), then listen on the socket.
- **Show:** the van (rotated by `bearing`), the trip's stops from `stops[]` (`lat`, `lng`, `status`), and for a passenger their own stop highlighted. Skip a stop whose coordinates are 0.
- **Camera:** fit the van and the next stop when the screen opens. After that do not move the camera if the user has panned. Offer a recentre button.
- **Animate** the marker between points so it does not jump.
- **States:** waiting for the driver's location (`location` is null), live, last seen (show the age once `recordedAt` is over a minute old), trip over (`sharing` is false).

Do not draw a route line or show an arrival time. The backend provides neither.

## 7. Done when

- [ ] The spike in section 2 is reported and the choice made
- [ ] With the driver's screen locked, a passenger's map keeps moving
- [ ] Tracking stops in all four cases in section 5, and the Android notification disappears
- [ ] A parent can follow a child's trip
- [ ] Refusing location permission does not block starting a trip
- [ ] Turning the network off and on recovers without restarting the app
- [ ] Android and iOS both checked on real phones
