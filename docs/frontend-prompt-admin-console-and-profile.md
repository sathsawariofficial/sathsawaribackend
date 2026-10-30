# Backend changes to build in the app and the admin console (29 Oct)

You are the frontend agent for SathSawari. The backend added the features below. Everything is already live on the API and recorded in the Postman collection `SathSawari-ShiftManagement.postman_collection.json` (use the same environment: `base-url`, `open_token`; run folders top to bottom). Folder **15** covers Part I (admin console) and folder **16** covers Part J (pictures, ride edits, profile, mobile change). Every request there carries real recorded responses, including the refusals, so copy shapes from them rather than guessing.

Work through Part I (admin console) and Part J (mobile apps). Build only what each section says is built; the items listed as "not built" must stay disabled. Show the server's `message` on every 400 and 403. Tick the checklist at the end of each part before reporting back.

Part I sections 54-60 are for the admin web console. Part J sections 61-66 are for the driver and passenger apps.

---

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
