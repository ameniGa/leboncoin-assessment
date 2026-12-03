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