# chat-backend

Go auth service for the Flutter chat app, backed by Neon (serverless Postgres).
This is phase 1: authentication only. Messaging endpoints come next.

## What's implemented

- Access token (JWT, 15 min) + refresh token (random 256-bit, 7 days) split
- Refresh token rotation: every `/refresh` call burns the old token and issues a new one
- Reuse detection: replaying an already-rotated token revokes the entire token family
- Refresh tokens stored as SHA-256 hashes — a DB leak exposes no usable tokens
- bcrypt password hashing (cost 12), generic auth errors, constant-time compare on unknown emails
- Rate limiting on `/login` (5 attempts / 15 min / IP)
- Parameterized queries throughout (no string-built SQL)
- Security headers (helmet equivalent), CORS allowlist, trust-proxy aware IP extraction

## One deliberate deviation from a typical web setup

The refresh token is returned in the **JSON response body**, not an httpOnly cookie.
httpOnly cookies exist to defend against browser XSS — Flutter mobile has no such
attack surface, and cookie handling in Dart HTTP clients is extra friction for no
benefit there. Store the refresh token client-side with `flutter_secure_storage`
(iOS Keychain / Android Keystore) instead — that's the mobile-native equivalent.

If you add Flutter Web later, you can add cookie-based delivery alongside this
without touching the rotation/reuse-detection logic — only the transport changes.

## Setup

1. **Create a Neon project** at neon.tech, grab the connection string (make sure
   `sslmode=require` is in it).

2. **Run the migration** against your Neon database:
   ```bash
   psql "$DATABASE_URL" -f migrations/0001_init.sql
   ```

3. **Copy the env file and fill it in:**
   ```bash
   cp .env.example .env
   # set DATABASE_URL to your Neon connection string
   # generate JWT_ACCESS_SECRET with: openssl rand -base64 48
   ```

4. **Fetch dependencies and run:**
   ```bash
   go mod tidy
   go run ./cmd/server
   ```

   The server starts on `:8080` by default. `GET /health` should return `ok`.

## Endpoints

| Method | Path                    | Auth required | Notes                                  |
|--------|-------------------------|---------------|-----------------------------------------|
| POST   | `/api/v1/auth/register` | no            | `{email, password, displayName}`        |
| POST   | `/api/v1/auth/login`    | no            | rate limited 5/15min/IP                 |
| POST   | `/api/v1/auth/refresh`  | no            | `{refreshToken}` → new token pair       |
| POST   | `/api/v1/auth/logout`   | no            | `{refreshToken}` → revokes token family |
| GET    | `/api/v1/me`            | yes (Bearer)  | example protected route                 |

Protected routes expect `Authorization: Bearer <accessToken>`.

## How the rotation/reuse detection actually works

Every login creates a `family_id` (a UUID grouping every token descended from
that session). Each call to `/refresh`:

1. Looks up the presented token by its hash.
2. If it's already `revoked` → someone is replaying a token that was already
   rotated away, which only happens if it was stolen. The **entire family** is
   revoked, forcing a fresh login everywhere that session was used.
3. Otherwise, the token is marked revoked and linked (`replaced_by`) to a newly
   issued token in the same family — so you can audit the full rotation chain
   later if needed.

## Next steps (not yet built)

- Messages/conversations tables + REST endpoints
- WebSocket hub for real-time delivery (replaces Firestore listeners)
- Typing indicators / presence
- Migrating the Flutter client off `firebase_auth`/`cloud_firestore` onto this API
