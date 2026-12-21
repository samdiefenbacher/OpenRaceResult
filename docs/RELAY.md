# Relaying results

## Why webhooks (and not WebSockets) for the cloud

The timing laptop sits on a hillside, usually behind cellular NAT with an unreliable signal. That decides the design:

| | Outbound **webhooks** (what we use) | WebSocket server on the laptop | WebSocket client to the cloud |
|---|---|---|---|
| Works behind NAT / 4G | ✅ outbound HTTPS only | ❌ nothing can reach the laptop | ✅ |
| Survives signal drops | ✅ outbox + retry, in order | ❌ lost while disconnected | ⚠️ needs its own ack/replay protocol |
| What the receiver must run | any HTTP endpoint (Lambda, Worker, Rails/Go/Node route) | a client that dials the laptop | a long-lived socket server |
| De-duplication | `Idempotency-Key` per batch | n/a | custom |

So **webhooks carry results to remote services**, and the **local WebSocket (`/ws`)** drives live screens on the same network (the UI, an announcer laptop, a TV at the finish).

## The outbox

1. A passing is written to SQLite.
2. A delivery row is queued for every enabled destination, **before** any network call.
3. One worker per destination sends due rows in passing order (batched for webhooks, one at a time for templates).
4. Results:
   - **2xx**: delivered.
   - **Network error, 5xx, 408, 429**: retried with exponential backoff, 2 s up to a 2 min cap, until it succeeds.
   - **Other 4xx**: parked as failed (the server rejected the data; retrying won't help). **Retry failed** on the Relay page requeues them.
5. **Resend everything** requeues every stored passing for a destination. Use it when an endpoint is added mid-race or the remote lost data.

Close the laptop, lose signal for an hour, quit the app: everything still queued is sent, in order, on the next start.

## Webhook destination

`POST` (or `PUT`) JSON:

```json
{
  "type": "passings",
  "delivery_id": "d1-p41-42",
  "sent_at": "2026-06-14T10:00:48.100Z",
  "event_name": "Hill Bomb 2026",
  "timing_point": "Finish",
  "passings": [
    {
      "id": 41,
      "transponder": "KCBKM93",
      "timestamp": "2026-06-14T10:00:00.000Z",
      "date": "0000-00-00",
      "time": "10:00:00.000",
      "bib": "12",
      "participant": { "id": 3, "bib": "12", "first_name": "Ada", "last_name": "Lovelace", "category": "Open", "transponder": "KCBKM93" },
      "timing_point": "Start",
      "hits": 1, "rssi": 0, "device": "A-4476", "passing_no": 41, "is_active": true, "battery": 2.97,
      "source": "serial COM4 @ 115200"
    },
    {
      "id": 42,
      "transponder": "KCBKM93",
      "timestamp": "2026-06-14T10:00:47.312Z",
      "timing_point": "Finish",
      "bib": "12",
      "participant": { "...": "..." },
      "run": { "transponder": "KCBKM93", "start_id": 41, "finish_id": 42,
               "start": "2026-06-14T10:00:00Z", "finish": "2026-06-14T10:00:47.312Z",
               "elapsed_ms": 47312, "run_no": 1 }
    }
  ]
}
```

- `type` is `"test"` for the Relay page's **Test** button.
- `participant` and `bib` are `null`/`""` for chips not linked to a rider. Tick **Only send chips assigned to a rider** to skip them.
- `run` is present on the passing that completes a start→finish run. That's normally the finish, or the start when its stored read reaches the box just after the finish read. It includes `splits` (one per split point, with `elapsed_ms` from the start and `sector_ms` from the previous point) and the `session_id` of the race-day session it was filed under.

### Headers

| Header | Value |
|---|---|
| `Idempotency-Key`, `X-ORR-Delivery` | stable per batch: the same value on every retry |
| `X-ORR-Timestamp` | unix seconds (when a secret is set) |
| `X-ORR-Signature` | `sha256=` + hex HMAC-SHA256 of `timestamp + "." + raw body` using the destination secret |
| custom | anything set in the destination's Headers field (e.g. `Authorization: Bearer …`) |

### Verifying a signature

Node:

```js
import crypto from 'node:crypto';

function verify(req, rawBody, secret) {
  const ts = req.headers['x-orr-timestamp'];
  const expected = 'sha256=' + crypto.createHmac('sha256', secret).update(`${ts}.${rawBody}`).digest('hex');
  const ok = crypto.timingSafeEqual(Buffer.from(expected), Buffer.from(req.headers['x-orr-signature'] ?? ''));
  return ok && Math.abs(Date.now() / 1000 - Number(ts)) < 300; // reject stale replays
}
```

Go:

```go
mac := hmac.New(sha256.New, []byte(secret))
mac.Write([]byte(r.Header.Get("X-ORR-Timestamp") + "." + string(body)))
ok := hmac.Equal([]byte("sha256="+hex.EncodeToString(mac.Sum(nil))), []byte(r.Header.Get("X-ORR-Signature")))
```

## URL-template destination

For services that take simple per-result calls instead of a JSON batch: one request per passing, with placeholders URL-encoded into the URL (and JSON-escaped into an optional body for POST/PUT).

```
GET https://results.example.com/api/save?bib={bib}&point={timing_point}&time={elapsed}
```

| Placeholder | Value |
|---|---|
| `{bib}` `{first_name}` `{last_name}` `{category}` | rider (empty when the chip isn't assigned) |
| `{transponder}` `{device}` `{passing_id}` | chip, box ID, local passing id |
| `{time}` `{date}` | as reported by the box |
| `{timestamp}` `{unix_ms}` | resolved wall-clock time (RFC 3339 / ms) |
| `{timing_point}` `{event_name}` | names from Settings |
| `{elapsed}` `{elapsed_ms}` `{start_time}` `{run_no}` | run info on the passing that completes a run (empty otherwise) |

## Local live feed

`ws://127.0.0.1:8360/ws` streams JSON events:

```json
{ "type": "passing", "at": "…", "data": { "passing": { … }, "run": { … } } }
{ "type": "status",  "at": "…", "data": { "state": "connected", "device": { "loop_power": "76", … } } }
{ "type": "raw",     "at": "…", "data": { "dir": "rx", "line": "#P;12;…" } }
{ "type": "assign",  "at": "…", "data": { "participant": { … }, "transponder": "KCBKM93" } }
{ "type": "delivery","at": "…", "data": { "destination_id": 1, "stats": { "pending": 0, … } } }
```

The server binds to `127.0.0.1` by default. Start it with `-listen 0.0.0.0:8360` to let a finish-line screen on the same Wi-Fi connect. **There's no login, so only do this on a network you trust.**
