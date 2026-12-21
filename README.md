<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/lockup-dark.png">
    <img src="docs/img/lockup-light.png" alt="OpenRaceResult" width="520">
  </picture>
</p>

<p align="center">
  <b>Open-source race timing for RFID transponder hardware.</b><br>
  Plug in the timing box, link chips to riders, get live run times, push results anywhere.<br>
  One small app for <b>macOS</b> and <b>Windows</b>. No vendor software, no account, no internet required.
</p>

<p align="center">
  <a href="https://github.com/samdiefenbacher/OpenRaceResult/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/samdiefenbacher/OpenRaceResult/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/samdiefenbacher/OpenRaceResult/releases"><img alt="Release" src="https://img.shields.io/github/v/release/samdiefenbacher/OpenRaceResult?color=3d5afe&label=download"></a>
  <img alt="Go" src="https://img.shields.io/badge/Go-single%20binary-00ADD8?logo=go&logoColor=white">
  <img alt="Platforms" src="https://img.shields.io/badge/macOS%20%C2%B7%20Windows%20%C2%B7%20Linux-supported-111">
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-MIT-111"></a>
</p>

---

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/live-dark.png">
    <img src="docs/img/live.png" alt="Live timing: latest finish, runs and leaderboard" width="100%">
  </picture>
</p>

## What it does

```
 top of the hill                                   bottom of the hill
 ┌────────────┐   rider crosses   ┌──────────┐     ┌──────────────┐  USB   ┌──────────────────┐   HTTPS   ┌─────────────┐
 │  loop box  │ ───────────────▶  │   chip   │ ──▶ │ USB timing   │ ─────▶ │  OpenRaceResult  │ ────────▶ │ your results│
 │ Store Mode │  time stored in   │ on rider │     │ box (finish) │ serial │  laptop app      │ webhooks  │ site / API  │
 └────────────┘  the transponder  └──────────┘     └──────────────┘        └──────────────────┘           └─────────────┘
                                                                              │  live UI + /ws feed
                                                                              ▼  for screens at the finish
```

- **Reads the box directly** over USB serial (virtual COM port) or the network (TCP 3601), using the decoder's ASCII protocol. You don't need the vendor software running, or even installed.
- **Understands Store Mode loops.** The start time stamped at the top-of-hill loop comes off the chip at the finish. OpenRaceResult tags it as `Start`, tags the live read as `Finish`, and **pairs them into runs with elapsed times**.
- **Shows the hardware's own status**: power, battery, antennas, Active Extension, **loop channel / ID / power / connected**, GPS, temperatures and error flags. It polls every 5 seconds.
- **Finds boxes for you.** **Search** probes every serial port (and optionally your LAN) and lists what answers.
- **Links chips to riders.** Import a CSV, type codes in, or press **Scan chip** and hold the tag to the box.
- **Never loses a passing.** Everything goes into SQLite first, then a per-destination **outbox** delivers it in order. If the hill has no signal, it retries until it gets through.
- **Relays anywhere**: signed JSON **webhooks**, or **URL templates** (`…?bib={bib}&time={elapsed}`) for platforms that take simple calls.
- **Works with no hardware.** A built-in simulator plays a USB box with a Store Mode loop, so you can build your integration at your desk.

## Quick start

1. **Download** the latest release for your OS from [Releases](https://github.com/samdiefenbacher/OpenRaceResult/releases).
   - **macOS:** unzip, drag `OpenRaceResult.app` to Applications. The first time, **right-click → Open** (the app isn't notarized yet).
   - **Windows:** unzip and run `OpenRaceResult.exe`. Closing the console window quits the app.
2. The app opens **http://127.0.0.1:8360** in your browser. That page is the whole UI.
3. **Settings:** set the event name and race day, pick **USB cable** and the box's port (or use **Timing box → Search**), then **Save and reconnect**.
4. **Riders:** import your start list and assign chips.
5. **Result sharing:** add the endpoint that should receive results and press **Send test**.

> No box handy? In **Settings** choose **Simulator**, save, and press **Connect**. A rider finishes every few seconds.

## Screens

| Timing box | Riders |
|---|---|
| <img src="docs/img/device.png" alt="Timing box status: power, loop power, antennas and raw data"> | <img src="docs/img/riders.png" alt="Rider list with scan-to-assign chips"> |

| Result sharing |
|---|
| <img src="docs/img/relay.png" alt="Result sharing destinations with delivery counts"> |

Light by default for reading in the sun at the finish line, with a dark theme for evenings (or follow the system).

## Course setup (downhill skate example)

| Where | Hardware | Setting | Becomes |
|---|---|---|---|
| Top of the hill | Loop box in **Store Mode**, loop ID **1** | Settings → Loops: `ID 1 → Start` | `Start` passing (stored in the chip) |
| Bottom of the hill | **USB timing box** → laptop | Settings → Reads at this timing box: `Finish` | `Finish` passing (live read) |
| Laptop | OpenRaceResult | Runs start at `Start`, end at `Finish`, between 5 s and 600 s | **Run** with elapsed time |

Runs are paired in the order the box receives them, so each stored start stays with its own finish even when riders overlap on the course. Both boxes must share a time base (GPS or the Active system's time sync), because the start time comes from the loop's clock and the finish from the USB box's.

## Sending results: how it works

Results leave the laptop as **outbound HTTPS webhooks**. The laptop is usually on 4G behind NAT, so nothing on the internet can reach *it*, and a WebSocket would lose data whenever the signal drops. Webhooks plus a persistent outbox give you:

- **in-order, at-least-once delivery** with a stable `Idempotency-Key` per batch, so your endpoint can de-duplicate retries;
- **HMAC-SHA256 signatures** (`X-ORR-Signature`) so your endpoint knows the data came from your laptop;
- **backoff retries** on network errors and 5xx, **parked failures** on 4xx (with a one-click retry), and **Resend everything** for late-added endpoints.

For live screens *at the venue*, connect to the local WebSocket at `ws://<laptop>:8360/ws`.

A finish passing looks like this on the wire:

```json
{
  "type": "passings",
  "event_name": "Hill Bomb 2026",
  "passings": [{
    "transponder": "KCBKM93", "timing_point": "Finish", "bib": "12",
    "participant": { "first_name": "Ada", "last_name": "Lovelace", "category": "Open" },
    "timestamp": "2026-06-14T10:00:47.312Z",
    "run": { "start": "2026-06-14T10:00:00Z", "elapsed_ms": 47312, "run_no": 1 }
  }]
}
```

The full spec, header list, signature-check snippets (Node and Go), template placeholders and WebSocket events are in **[docs/RELAY.md](docs/RELAY.md)**.

## How it's built

```
main.go                 single binary: HTTP server + embedded UI, opens your browser
internal/protocol       ASCII protocol: passing records, #P pushes, GETSTATUS decoding
internal/reader         serial / TCP / simulator sources, handshake, resume, keep-alive, auto-detect
internal/store          SQLite (pure Go, no cgo): riders, passings, runs, destinations, outbox
internal/relay          per-destination delivery workers: webhooks + URL templates, retries, signing
internal/hub            live event fan-out to WebSocket clients
internal/server         JSON API + /ws + embedded SvelteKit UI
web/                    SvelteKit 3 UI (static build, embedded with go:embed)
```

- **Go**, cross-compiled with no cgo: `modernc.org/sqlite`, `go.bug.st/serial`, `coder/websocket`.
- **SvelteKit** single-page app, served from inside the binary. IBM Plex is bundled, so it works fully offline.
- Data lives in your user config folder (`%AppData%\OpenRaceResult` / `~/Library/Application Support/OpenRaceResult`): `openraceresult.db`, plus `raw.log`, which holds every line the box sent, for audits and debugging.

Protocol details and what still needs checking on real hardware: **[docs/PROTOCOL.md](docs/PROTOCOL.md)**.

## Develop

```bash
# requirements: Go 1.26+, Node 22+
make web          # build the UI into internal/server/dist
go run . -data ./.data

# UI with hot reload (proxies /api and /ws to the Go app on :8360)
cd web && npm run dev

make test         # Go tests + svelte-check
```

Flags: `-listen 127.0.0.1:8360` · `-data <dir>` · `-no-browser` · `-version`.

Releases: push a `v*` tag. GitHub Actions builds the universal macOS `.app`, the Windows `.exe` (with icon) and a Linux binary, then attaches them to the release.

## API

Everything in the UI is plain JSON over HTTP, so you can script it:

| | |
|---|---|
| `GET /api/status` | reader state + decoded device status |
| `GET /api/passings` · `/api/passings.csv` | passings (newest first) · CSV export |
| `GET /api/runs` · `/api/runs.csv` | paired runs · CSV export |
| `POST /api/passings` | manual passing `{ "bib": "12" }` or `{ "transponder": "…", "start": true }` |
| `GET/POST/PUT/DELETE /api/participants` | riders; `POST /api/participants/import` takes CSV |
| `POST /api/assign` | `{ "participant_id": 3 }` arms tap-to-assign |
| `POST /api/detect` | `{ "lan": true }` probes serial ports and the local network |
| `POST /api/reader/command` | send a raw command, e.g. `{ "command": "GETTIME" }` |
| `GET/POST/PUT/DELETE /api/destinations` | relay endpoints; `/{id}/test`, `/{id}/retry`, `/{id}/backfill` |

## Status

Early and moving fast. The protocol layer follows the published record formats and is covered by tests, and the full pipeline runs end to end against the simulator. **First field test: a downhill skate race (USB box + Store Mode loop).** If your hardware prints something the parser doesn't recognise, open an issue with a few lines from `raw.log`.

## Disclaimer

OpenRaceResult is an independent open-source project. It is **not affiliated with, endorsed by, or supported by RACE RESULT AG** or any timing-hardware manufacturer. Product names are used only to describe compatibility. Use it at your own risk, and keep a backup timing method for events where results matter.

## License

[MIT](LICENSE)
