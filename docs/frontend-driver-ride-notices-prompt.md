# Backend change: recurring-ride ending notices and the weekly "post a ride" tip

You are updating the SathSawari mobile app (Android, Kotlin), **driver side**. The backend is on the `feature/shift-management` branch. **The app is in production.** Nothing existing changes shape: two new push types arrive, and two new endpoints exist for one settings switch. Confirm with whoever gave you this prompt that the backend is deployed before releasing.

Source of truth for shapes: Postman collection **SathSawari API** (`SathSawari-ShiftManagement.postman_collection.json`, regenerated), requests *Driver Weekly Tips Switch* and *Driver Weekly Tips Setting* (same folder as *Driver Follows Places*). They have no recorded example responses; the shapes are below.

Conventions as before: `{{base-url}}/api/v1`, `Authorization: Bearer <sessionId>`, envelope `{code, message, data}`, refusal = HTTP 400 with `message` shown as is.

## 1. What the backend now does

1. **Recurring ride ending.** When the last ride of a driver's recurring series is tomorrow, the driver gets a push; if it is today and they still have not posted any ride starting after it, they get a second push. Nothing is sent if they already posted a later ride. Sent from 09:00 Pakistan time. Always sent, **cannot be turned off**.
2. **Weekly tip.** A driver with no active ride and no ride posted in the last 7 days gets at most one push a week saying that posting rides brings more passengers and saves money. Sent from 09:00 Pakistan time. **On by default, the driver can turn it off.**

Both pushes are also saved in the driver's notification list (`GET /driver/notifications`) like other notifications.

## 2. Push types to handle

Push data always carries `type`, `title`, `body` (as for every user notification).

| `type` | Extra data | Tap should open |
|---|---|---|
| `ride_series_ending` | `rideId` = the last ride of the series | The **Create ride** screen, ideally prefilled from that ride (start, end, route, vehicle, fare). Fall back to the ride's detail screen |
| `driver_weekly_tip` | none | The **Create ride** screen |

Titles and bodies come from the server, show them as is: "Recurring Ride Ending" and "Fill Your Empty Seats". Add both types to the notification list's icon/route mapping, and make sure an unknown `type` still opens the list rather than crashing.

## 3. New settings switch

Put one toggle in the driver's notification settings screen, next to the followed-places setting: **"Weekly tips to post rides"**. Do not offer a switch for the ending notices.

| Call | Notes |
|---|---|
| `GET /driver/notification/weekly-tips` | `data: {"enabled": true}`. `true` unless the driver turned it off, so a driver who never touched it is `true` |
| `PUT /driver/notification/weekly-tips` `{"enabled": false}` | Saves and returns `data: {"enabled": false}`. Send the whole boolean, it replaces what was saved |

Driver token required. Both are independent of `/driver/notification/settings` (followed places): saving one never changes the other.

```json
PUT /api/v1/driver/notification/weekly-tips
{ "enabled": false }

{ "code": 200, "message": "Success", "data": { "enabled": false } }
```

A non-driver account gets HTTP 400 with `message: "Unknown driver"`; show it as is.

## 4. Checklist

- Read the toggle with GET when the settings screen opens; update it optimistically on tap and revert with the server's `message` if the PUT is refused.
- Handle both push types in foreground and background, and from the notification list.
- A driver who turns the tip off still receives `ride_series_ending`: that is intended.
- Sub accounts: pushes for a sub account arrive on the parent's phone with the sub account's name prefixed to the title and `subAccountId` in the data, as for other notifications. Nothing special to do.
