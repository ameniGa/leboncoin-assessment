# Instruction 3: Username in `GET /ads/{adID}`

`GET /ads/{adID}` returns the owner's `username`. The ads service only stores the owner's `user_id`: the nickname belongs to the users service, reached through the provided client (`users/pkg`), whose code is out of our scope. This endpoint is the most read one of the service, so how we get the username matters for its latency and availability.

## Approaches

### 1. Call the users service on every read
- **Why:** simplest; the nickname is always up to date.
- **Trade-offs:** every ad read adds a network round trip, and the users service receives as many requests as ad pages are viewed. When it is slow or down, every read waits for the timeout.

### 2. Same call, behind an in-memory cache (implemented)
- **Why:** removes almost all calls and their latency from the read path, and keeps usernames available during a users service outage, with no new infrastructure. Nicknames rarely change, so a few minutes of staleness is harmless.
- **Trade-offs:** a nickname change takes up to the TTL (5 minutes by default) to show up, longer during an outage. Each instance has its own cache: it starts empty after a deploy, and N replicas make up to N times the calls.

### 3. Shared cache in Redis
- **Why:** one cache for every instance: better hit rate with many replicas, and it survives deploys.
- **Trade-offs:** new infrastructure to run and monitor, a network hop on every read (close to the cost of calling the users service), and a new dependency that can fail.
- **When:** many replicas with a low hit rate, or the users service rate-limits us.

### 4. Users table in the ads database, fed by events
The ads service keeps its own `users (user_id, nickname)` table, updated from a "user updated" event published by the users service.

- **Why:** no call on the read path at all; changes show up within the event delay; the users service being down does not affect reads.
- **Trade-offs:** requires the users service to publish events (it does not today, and we cannot change it); adds an event consumer to run, and backfill and replay to handle.

## Choice
**Approach 2.** It fits the constraints: use the provided client, a read-heavy endpoint, and no change to the users service. The usecase only depends on `UserGetter`, so moving to approach 3 or 4 means writing a new `UserGetter` implementation and changing one line in `main.go`, without touching the usecase. Approach 4 would change the usecase.

## Failure behaviour
- If the username cannot be resolved (users service down, slow, or unknown user), the endpoint still answers `200` with `"username": null`. The ad is what the client asked for; a dependency serving secondary data must not turn it into an error.
- `username` is always present (`null` rather than omitted), so clients can rely on the field.
- Calls to the users service are bounded by `IDENTITY_TIMEOUT` (300ms by default).
- 
# Instruction 4:
- Renaming is a breaking change, I would:
  - keep the old field `price_cents`.
  - add the new field `price` alongside it.
  - mark `price_cents` as deprecated.
  - notify customers.
  - remove it once no client uses it anymore or add a new API version.
- Float type is fine for display but floats coming back into the API as input or clients doing arithmetic on them may introduce inaccuracy due to rounding errors. 
- We should keep the int64 cents in the domain and database layer, and the conversion happens in the http layer. We better send the amount as a decimal string coupled with currency.

# Instruction 5: Bulk import fails, and a retry duplicates ads

## Cause
- The handler created the ads one by one, without a transaction: when one failed (or the client timed out and the request was cancelled), the ads created before it were kept.
- Nothing told a retry apart from a new import, so retrying the same payload created those ads again.

## Fix
- **All or none:** the ads are created in one transaction. Any failure rolls everything back.
- **Idempotent retries:** the client sends an `Idempotency-Key` header, a UUID generated once per import and reused only when retrying it.
- **Backward compatibility:** the header is optional for now, so existing clients keep working. Without it the import is still all or none, but a retry creates the ads again, as before.
- **Shorter requests:** at most 100 ads per import, so the transaction and the request stay short and clients stop timing out.
- **Timeouts:** the import is bounded by a context timeout, which cancels the queries and rolls back.

# Instruction 6: Ads creation quota on `POST /ads`

A user can create at most 5 ads per rolling 24 hours through `POST /ads`. The bulk import is not limited.

## Solution

The `ads` table already records who published what and when, so it is the source of truth for the quota.
- Add new attribute `imported` to distinguish how ads were created. 
- In one transaction: take a lock on the user, list the creation times of the user's last 5 non-imported ads from the last 24h, insert if eligible and commit.
- Added an environment variable to enable or disable this feature. For the sake of simplicity, this approach is used for the assessment; in a production environment, we would typically use a dedicated feature flag service.
- The new database migration must be deployed before deploying these changes.

# Improvements
## Implemented
- Added request validations.
- Added explicit error message type.
- Removed direct dependency between http and dao layer.
- Added pagination to list Ads endpoint.

## Not implemented yet
- Add migration tool (goose, golang-migrate).
- Add integration test with real database connection.
- Add Makefile for common commands like formatting , testing...
- Enhance Dockerfile by using a multi-stage build.
  - Consistent error responses.