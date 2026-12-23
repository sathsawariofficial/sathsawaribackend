# Backend change: the agent system (referral agents, their app tab and the admin console screens)

Two clients are affected: the **mobile app** (a new agent login and tab, a referral code field on sign up) and the **admin console** (an Agents section). The backend is on `feature/shift-management`. **Nothing existing changes shape.** Registration gains an optional `referralCode`, `GET /admin/user` gains an optional `referredBy`, and `/admin/me` permissions gain four new entries.

Source of truth for shapes: Postman collection **SathSawari API**, folder **21 · Agents**, every request with recorded responses.

Conventions as before: `{{base-url}}/api/v1`, `Authorization: Bearer <sessionId>`, envelope `{code, message, data}`, refusal = non-200 with `message` shown as is. Money is **whole rupees** (integers).

## 1. How it works

- An **admin makes agent accounts**. Nobody can register as an agent (`POST /user/register/agent` is a 400). The admin sends name, mobile (+92), address, the front and back of the ID card, and optionally a password. Without a password the server generates one and returns it **once** as `temporaryPassword`: show it to the admin to hand over.
- Each agent has a **code** (`AG` + 8 characters, e.g. `AGK7M3QX9P`), not their id, and a **referral link** `https://sathsawari.com/a/<code>`. The link redirects the browser to `https://sathsawari.com/?page=signup&referral=<code>` (or `?page=expired` for an unknown code). The website/app reads `referral` and puts it in the sign up form; also let a user type a code by hand.
- The agent **signs in with the ordinary `POST /user/login`**, send `"role": "agent"`, and the app shows the agent tab. A number that already had a driver/passenger account gets the agent role added and keeps its own password.
- A person signing up sends `"referralCode": "<code>"` in the normal `POST /user/register/<role>` body. An unknown code is a 400 (`This referral code is not valid`) and nothing is created: show the message and let them fix or clear it. `GET /referral?code=` (open token) checks a code before submitting and returns `{valid, code, agentName}`, 404 when unknown; the code is case insensitive.
- Only a **new account** can be referred, and a person keeps the first agent they were given. Somebody who already has an account adding a second role is not attributed.
- The referral is **pending until the number is proved** with the OTP. At that moment it counts, the registration bonus is paid, and the agent gets a push `type: "agent_referral"` (also in `GET /user/notifications`): that is the agent's proof.
- **Bonuses** are set by the admin per role (driver, passenger): `registrationBonus` once, `activityBonus` each time the referred driver posts a ride / the referred passenger books a seat, only for `periodDays` after they registered, at most `activityCap` times (0 = no cap). The admin can give one agent rates of their own. The agent sees their effective rates in `/agent/me` → `rates`.
- A **blocked agent** is refused on every route and login at once, earns nothing, but people who sign up through their code are still recorded as theirs.

## 2. Mobile app

| Call | Notes |
|---|---|
| `POST /user/login` `{mobile, password, role: "agent", fcm, deviceId}` | `data.user.roles` includes `agent`. Send `fcm` so the referral push arrives |
| `GET /agent/me` | `code`, `referralLink`, `name`, `mobile`, `address`, `referred`, `registered`, `pending`, `drivers`, `passengers`, `earned`, `paid`, `due`, `rates[]`, `unreadSupport`, `hasIdCard` |
| `GET /agent/referrals?role=&status=&page=&limit=` | the people brought: `name`, **masked** `mobile`, `role`, `status` (`pending` / `registered`), `earned` from them, `referredAt`, `registeredAt` |
| `GET /agent/earnings?kind=&page=` | entries: `kind` (`registration` / `activity` / `manual`), `role`, `amount`, `note`, `referredName`, `createdAt`; plus `earned` |
| `GET /agent/payments?page=` | `paid`, `due`, payments `{amount, note, paidOn, status}`; a `voided` payment counts for nothing |
| `GET /agent/support?page=` | the one conversation with support, each page oldest first, page 1 newest; opening it marks support's replies read. `read` on the agent's own message = support opened it |
| `POST /agent/support` `{message}` | max 1000 chars, markup refused, 30 an hour (429) |
| `GET /user/id-card` | `{available, hasCard}`; `available` is true for agents only for now |
| `POST /user/id-card` multipart `front`, `back` | either or both sides (the first card needs both); 403 when not available. The pictures are never returned |

All lists answer `totalPages`, `totalCount`, `page`, `limit`. Pull to refresh `/agent/me` for totals. Share button: share `referralLink` and show the `code`.

## 3. Admin console (new permissions `agents.view`, `agents.manage`, `agents.pay`, `agents.support`)

Super admin has all four, operations `view`+`manage`, support `view`+`support`, finance `view`+`pay`. Hide menus by `/admin/me` permissions as usual. Lists take `page`, `limit`, `search`.

| Call | Perm | Notes |
|---|---|---|
| `POST /admin/agent` multipart: `name`, `mobile`, `address`, `gender?`, `password?`, files `idFront`, `idBack` | manage | returns the agent + `temporaryPassword` (once) + `addedToExisting`. 409 when the number is already an agent |
| `GET /admin/agents?status=active\|inactive&search=` | view | rows with `referred`, `registered`, `earned`, `paid`, `due`, `unreadSupport` |
| `GET /admin/agent?agent_id=` | view | + `drivers`, `passengers`, `hasIdCard`, `rates[]` |
| `PATCH /admin/agent?agent_id=` `{name?, address?}` | manage | |
| `PATCH /admin/agent/status?agent_id=` `{status: "inactive"\|"active"}` | manage | block / restore |
| `GET /admin/agent/id-card?agent_id=&side=front\|back` | manage | `{url, expiresAt}`: open it within 5 minutes, it is audited. `PUT` the same path (multipart `idFront` / `idBack`) replaces sides |
| `GET /admin/agent/rates?agent_id=` | view | per role `default`, `custom` (null unless this agent has their own), `effective`. Without `agent_id` it is the default |
| `PUT /admin/agent/rates` `{agentId?, role, registrationBonus, activityBonus, periodDays, activityCap}` | pay | no `agentId` = everybody; an activity bonus needs `periodDays >= 1` |
| `DELETE /admin/agent/rates?agent_id=&role=` | pay | back to the default for that agent |
| `GET /admin/agent/referrals?agent_id=&role=&status=&search=` | view | **who got whom**: person, number, role, status, and the agent `agentId` / `agentCode` / `agentName` |
| `GET /admin/user?user_id=` | users.view | now has `referredBy: {agentId, agentCode, agentName, status, referredAs}` for somebody an agent brought |
| `GET /admin/agent/earnings?agent_id=&kind=` | view | with `earned`, `paid`, `due` |
| `POST /admin/agent/bonus` `{agentId, amount, note}` | pay | a one off bonus, note required |
| `GET /admin/agent/payments?agent_id=` | view | with totals |
| `POST /admin/agent/payment` `{agentId, amount, note?, paidOn?}` | pay | mark money as paid; more than `due` is a 409 (the message says how much is due). Returns `{paymentId, paid, due}` |
| `DELETE /admin/agent/payment?payment_id=` | pay | void a payment made by mistake (never edited) |
| `GET /admin/agent/support?status=unread\|all&search=` | support | inbox, unread first, `unreadTotal` for a badge |
| `GET /admin/agent/support/thread?agent_id=&peek=` | support | opens one conversation and marks the agent's messages read unless `peek=true` |
| `POST /admin/agent/support/reply` `{agentId, message}` | support | pushes the agent (`agent_support_reply`) |
| `PATCH /admin/agent/support/read` `{agentId, read: true\|false}` | support | `false` marks the newest agent message unread |

Suggested screens: Agents list (due and unread badges) → Agent detail with tabs Referrals, Earnings, Payments, Rates, ID card, Support, plus Block/Restore.

## 4. Things to know

- An activity bonus is paid for a **ride posted** (once per create request, however many rides a series lays down) and a **seat booked** by the referred passenger's number. A booking later cancelled is not clawed back.
- The ID card is private: never a `/media` url, only the signed link. The feature is stored per person and enabled per role in `constants.IDCard_Roles`; opening it to drivers or passengers later is a backend list change, the same two endpoints.
- Deploy: the private folder (`general.private_path`, default `./private`) must be on a persistent volume, as for KYC documents. New tables are created by the normal startup migration.
