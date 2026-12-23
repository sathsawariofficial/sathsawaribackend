# Frontend prompt: SathSawari admin portal API

Written for: the Flutter admin portal agent. Everything below is live on the backend.
Postman: `SathSawari-ShiftManagement.postman_collection.json`, folder **20 · Admin Portal API**
(every request carries a recorded example), plus the updated folders 0 and 15.
Run it with the `admin_session` variable (the super admin login).

## Rules for every admin endpoint

- Envelope `{code, message, data}`. Errors have `data: null` and a human `message`.
- Status codes: 400 bad input, **401 invalid or expired session only**, **403 missing permission**,
  404 not found, 409 conflict (taken username/mobile/number, already done), 422 cannot be done in the
  current state.
- The **open token** works only for `POST /admin/login` and the public endpoints. Every other
  `/admin/*` route answers 401 to it. Log in, then send the returned `sessionId` as the bearer token.
- Every list takes `page`, `limit` (default **20**, max 100) and `search`, and returns
  `{<items>, totalPages, totalCount, page, limit}`. An empty result is `200` with an empty list
  (it is no longer 400/204).
- camelCase keys, ISO-8601 timestamps (with offset). Ride `startDatetime` is the local
  `YYYY-MM-DD HH:MM:SS` string the app already knows.

## Permissions (read them from `/admin/me`, never hard-code a role)

New: `finance.view`, `reports.view`, `pickdrop.view`, `shifts.view`, `vehicles.view`.

| role | gets |
|---|---|
| super_admin | everything |
| operations | + reports, pickdrop, shifts, vehicles |
| support | + pickdrop, shifts, vehicles |
| finance | + finance, reports, pickdrop, shifts, vehicles |

Existing permissions are unchanged for every role. `GET /admin/roles` returns the same table as data.

## BREAKING shape changes (no compatibility alias, update your models)

| before | now |
|---|---|
| `GET /admin/me` → `data` is the admin | `data.admin` = `{id,name,username,mobile,role,status,permissions,lastLoginAt}` |
| drivers list `data.details` | `data.drivers` |
| vehicles list `data.vehicle` | `data.vehicles` |
| rides list snake_case | camelCase (`startLocation`, `startDatetime`, `numberOfSeats`, `status`…) |
| get-in-touch `approches` | `approaches` (path `/admin/approach`; `/admin/approch` still answers) |
| complaint detail `thread` | `messages[]` `{kind,body,internal,authorName,createdAt}` (the **user** side `/user/complaint` keeps `thread`) |
| broadcast history `kind: notification`, `scheduledAt` | `kind: broadcast` (or `announcement`), `scheduleAt`, `sent` |
| verification `documents` | `[{id,label,uploadedAt}]` (no paths) |
| create admin | unchanged flat object, now also `mobile`, `status`; duplicate username is **409** |

## Endpoints

### Session
- `POST /admin/login` (open token) → `{sessionId, admin:{…}}`.
- `GET /admin/me`, `POST /admin/logout` (any admin; the session answers 401 afterwards), `GET /admin/roles`.

```json
{"code":200,"message":"Success","data":{"admin":{"id":"f920…","name":"Sathsawari Testing","username":"sathsawariTesting","mobile":"","role":"super_admin","status":"active","permissions":["overview.view","users.view","…","vehicles.view"],"lastLoginAt":"2026-12-23T11:40:43+05:00"}}}
```

### Drivers (users.view / users.manage)
- `GET /admin/drivers?search&status=active|inactive&verified=true|false&page&limit` →
  `drivers[]` with `id,userId,driverName,driverMobile,status,verified,…`. `status` is the effective
  state (suspended → inactive). `search` matches name, mobile, vehicle number.
- `GET /admin/driver?driver_id` → `{driver, vehicles[], rating:{average,votes,recent[]}, verification, …counts}`; 404 if unknown.
- `PATCH /admin/driver?driver_id` body, all optional, at least one:
  `{driverName, driverMobile, vehicleId, vehicleNumber, vehicleInfo}` (vehicle fields apply to `vehicleId`,
  or the driver's only vehicle). 409 on a taken mobile or vehicle number, 400 on an empty body.
- `DELETE /admin/driver?driver_id` (`user_id` still accepted). `PATCH /admin/driver/status` unchanged.

### Vehicles (vehicles.view / users.manage)
- `GET /admin/vehicles?search&status=active|inactive|blocked|restricted&driver_id` →
  `vehicles[]` `{id,driverId,ownerName,ownerMobile,driverName,vehicleNumber,vehicleInfo,seats,hasAc,hasHeating,picture,status,createdAt,updatedAt}`.
- `PATCH /admin/vehicle/status?vehicle_id` `{status, note?}`. Anything but `active` keeps the vehicle off
  new rides and shifts and the driver cannot undo it. Existing rides are not cancelled (use cancel ride).

### Rides and bookings (rides.view; cancel needs users.manage)
- `GET /admin/rides?search&status=active|completed|cancelled&driver_id&start_date&end_date` (YYYY-MM-DD).
- `GET /admin/ride?ride_id` → `{ride:{…,status,seatsTaken,driverVerified}, bookings[]}`.
- `PATCH /admin/ride/cancel?ride_id` `{reason}` (required). Removes bookings, pushes `ride_cancelled`
  to riders and driver, archives the ride chat. Cancelling twice → 404/409.
- `GET /admin/ride/requests` → `requests[]` (what passengers asked for, nobody offered yet).
- `GET /admin/bookings?ride_id?` → `bookings[]` `{id,bookingId,rideId,name,mobile,seats,reserved,passengerId,startLocation,endLocation,startDatetime,driverId,driverName,rideStatus,createdAt}`.

### Get in touch (complaints.view / complaints.manage)
- `GET /admin/approach?type=contact|complain&handled=true|false&search` → `approaches[]`
  `{id,name,number,email,message,type,handled,handledBy,handledByName,handledAt,note,complaintId,createdAt}`.
- `PATCH /admin/approach?approch_id` `{handled, note?}`.
- `POST /admin/approach/convert?approch_id` → opens a complaint for the user whose mobile equals `number`;
  **422** when nobody has that number. The id is stored in `complaintId`.

### Reports and finance
- `GET /admin/reports?from&to&group_by=day|week|month&format=json|csv` (reports.view). Default last 30 days,
  max 366 (400/422 beyond). JSON: `{from,to,groupBy,periods:[{period,rides,trips,tripsCompleted,signups:{driver,passenger},fees:{confirmed,claimed,disputed},driverPayments}]}`. `format=csv` returns `text/csv` (download it, do not JSON-parse).
- `GET /admin/fees` → `{payments[], totals:{count,confirmed,claimed,disputed}}` and
  `GET /admin/driver/payments` (both finance.view; `status`, `search`, paging).

### Other detail pages
- `GET /admin/shift?shift_id` (shifts.view), `GET /admin/shifts` as before.
- `GET /admin/passenger?passenger_id` now adds `parent, memberships[], activeShifts[], subAccounts[], shiftRequests[], complaints[]`.
- `GET /admin/reviews?driver_id&hidden=true|false` → `reviews[]` `{id,driverId,driverName,passengerId,passengerName,source,tripId,rating,comment,hidden,createdAt}`;
  `PATCH /admin/review?review_id` `{hidden}` (users.manage). Hidden reviews leave the driver's public
  list but still count in their average.
- `GET /admin/user?user_id` → one account with every role it holds (`user.roles[]`, plus `driver` / `passenger` summaries).

### KYC documents
- Driver app: `POST /driver/verification/document?request_id` multipart `document` (JPEG/PNG/WebP, ≤5 MB) + `label`; max 5 per request.
- Console: verification requests (`GET /admin/verifications`) list `documents:[{id,label,uploadedAt}]`.
  `GET /admin/verification/document?id=<documentId>` (verifications.manage) → `{id,label,url,expiresAt}`.
  The `url` is signed and valid **5 minutes**: open it immediately, never store it, request a new one each time.
  Documents are never under `/media`.

### Broadcasts, settings, passwords
- `POST /admin/broadcast` `userType`: `driver | passenger | all | service:<serviceId>`, **or** omit it and send
  `userIds:[…]`. Unknown service → 404. Passenger broadcasts are now really delivered.
- Settings `definitions[]` now carry `label`, `description`, `maxLength`.
- `POST /admin/password/reset?admin_id` with an empty `newPassword` generates one and returns `{temporaryPassword}`
  (shown once). The target admin is signed out.
- Create/patch admin accept `mobile` (409 if taken). Nobody can reset their own password this way without
  being signed out; the reset ends that admin's session.

## Not built (do not wire UI for these)
- Admin OTP tools (exposing codes is an account-takeover risk).
- Pick & Drop moderation deletes (read-only; needs a product decision).

## Reply format when you are done
List which screens you wired, anything in the responses that did not match this document, and any field you
needed that is missing.
