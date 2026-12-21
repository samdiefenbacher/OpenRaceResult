<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/img/lockup-dark.png">
    <img src="docs/img/lockup-light.png" alt="OpenRaceResult" width="440">
  </picture>
</p>

<h3 align="center">Open-source race timing for RFID transponder systems</h3>

<p align="center">
  Read the timing box over USB, build the course and the race-day schedule,<br>
  and publish live results. One app for macOS and Windows that runs fully offline.
</p>

<p align="center">
  <a href="https://github.com/samdiefenbacher/OpenRaceResult/releases"><img alt="Download" src="https://img.shields.io/github/v/release/samdiefenbacher/OpenRaceResult?color=3046e8&label=download&style=flat-square"></a>
  <a href="https://github.com/samdiefenbacher/OpenRaceResult/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/samdiefenbacher/OpenRaceResult/ci.yml?branch=main&label=tests&style=flat-square"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux-single%20binary-14171c?style=flat-square">
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/license-MIT-14171c?style=flat-square"></a>
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> &nbsp;&middot;&nbsp;
  <a href="#set-up-a-race">Set up a race</a> &nbsp;&middot;&nbsp;
  <a href="#sending-results">Sending results</a> &nbsp;&middot;&nbsp;
  <a href="docs/PROTOCOL.md">Device protocol</a> &nbsp;&middot;&nbsp;
  <a href="docs/RELAY.md">Webhook reference</a>
</p>

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/live-dark.png">
  <img src="docs/img/live.png" alt="Live timing: the latest finish, split times and the running session's leaderboard">
</picture>

<br>

<table>
  <tr>
    <td width="33%" valign="top">
      <b>Reads the hardware directly</b><br>
      Talks to the timing box over USB or the network using its own ASCII protocol. No vendor software needs to be installed or running.
    </td>
    <td width="33%" valign="top">
      <b>Any course, any number of loops</b><br>
      Start, as many splits as you have loops, and a finish. Loops in Store Mode are read out of the chip at the box, so they need no cables.
    </td>
    <td width="33%" valign="top">
      <b>Practice to final, over several days</b><br>
      Plan practice, qualifying, heat rounds and finals for each day. Heats are seeded from qualifying, and riders who advance are marked automatically.
    </td>
  </tr>
  <tr>
    <td valign="top">
      <b>Never loses a read</b><br>
      Every read is saved to a local database before anything else happens, including repeats and chip assignments, and stays searchable as a record.
    </td>
    <td valign="top">
      <b>Results go out even with bad signal</b><br>
      Signed webhooks and URL calls are queued and sent in order. If the hill loses signal, they wait and retry until delivered.
    </td>
    <td valign="top">
      <b>Built for the finish line</b><br>
      A light theme you can read in the sun, a dark theme for evenings, and a built-in simulator so you can practise before race day.
    </td>
  </tr>
</table>

## Quick start

1. **Download** the latest build from [Releases](https://github.com/samdiefenbacher/OpenRaceResult/releases).
   - **macOS:** unzip and move `OpenRaceResult.app` to Applications. The first time, right-click it and choose **Open** (the app isn't notarized yet).
   - **Windows:** unzip and run `OpenRaceResult.exe`. Closing its window quits the app.
2. The app opens **http://127.0.0.1:8360** in your browser. That page is the whole interface.
3. Plug in the timing box, open **Timing box**, press **Search**, and choose **Connect** next to the box it finds.

No hardware yet? In **Settings**, set the connection to **Simulator**, save, and press **Connect**. Simulated riders come down your configured course every few seconds.

## Set up a race

<table>
  <tr>
    <td width="50%"><img src="docs/img/course.png" alt="Course page: timing points with loop IDs and distances"></td>
    <td width="50%"><img src="docs/img/race-qualifying.png" alt="Race day page: schedule and qualifying standings with splits"></td>
  </tr>
</table>

1. **Course:** add a timing point for each loop in the order riders pass them. The first point is the start, the last is the finish, and anything in between is a split. Each loop is matched by the **loop ID** set on the loop box. The finish is usually the box plugged into the laptop.
2. **Riders:** import a CSV start list (bib, first name, last name, category, chip), then press **Scan chip** beside each rider and hold their tag near the box.
3. **Race day:** set the number of days in **Settings**, then build each day's schedule, or start from the *practice, qualifying, heats and final* template.
4. **Run it:** press **Start** on a session when riders go out. Every finished run is filed under the running session. When qualifying is done, open the first heat round, choose **Seed heats**, and start it.
5. **Share results:** add your results website or scoreboard under **Result sharing** and press **Send test**.

<details>
<summary><b>Example: a downhill skate course with three loops</b></summary>
<br>

| Timing point | Hardware | Detected by | Distance |
|---|---|---|---|
| Start | Loop box in Store Mode at the top | Loop ID 1 | 0 m |
| Hairpin | Loop box in Store Mode | Loop ID 2 | 450 m |
| Speed trap | Loop box in Store Mode | Loop ID 3 | 980 m |
| Finish | USB timing box at the bottom, plugged into the laptop | The timing box's own reads | 1,400 m |

Each loop stamps its time into the rider's chip. At the finish, the box reads the stored times out along with the live finish read. OpenRaceResult pairs them into one run with two split times and three sector times. Every loop and the box need a shared time base (GPS or the system's time sync).

</details>

<details>
<summary><b>How sessions are ranked</b></summary>
<br>

| Session type | Ranking | Moving on |
|---|---|---|
| Practice | Best counted run | Optional: top N |
| Qualifying | Best counted run (e.g. best of the first 2 runs) | Top N overall |
| Heat round | Finish order within each heat | Top N from each heat |
| Final | Finish order | n/a |

Heats are seeded serpentine from an earlier session, so each heat gets a fair spread of fast qualifiers. With 8 riders in 2 heats, heat 1 gets seeds 1, 4, 5 and 8 and heat 2 gets 2, 3, 6 and 7. Riders can be moved between heats by hand, and any run can be moved to a different session if it was filed under the wrong one.

</details>

## Every screen

<table>
  <tr>
    <td width="50%"><img src="docs/img/race-heats.png" alt="Heat round with finish order and riders who advance"><p align="center"><sub>Heat rounds with finish order</sub></p></td>
    <td width="50%"><img src="docs/img/chip-reads.png" alt="Chip reads history with filters"><p align="center"><sub>Every chip read, searchable and exportable</sub></p></td>
  </tr>
  <tr>
    <td><img src="docs/img/timing-box.png" alt="Timing box status with loop power and antennas"><p align="center"><sub>Timing box health, loop power and raw data</sub></p></td>
    <td><img src="docs/img/riders.png" alt="Riders list with chip assignment"><p align="center"><sub>Riders and chip assignment</sub></p></td>
  </tr>
  <tr>
    <td><img src="docs/img/result-sharing.png" alt="Result sharing destinations"><p align="center"><sub>Result sharing with delivery status</sub></p></td>
    <td><img src="docs/img/live-dark.png" alt="Live timing in the dark theme"><p align="center"><sub>Dark theme</sub></p></td>
  </tr>
</table>

## Sending results

The timing laptop usually sits on a phone hotspot, so nothing on the internet can connect to it. Results therefore leave as **outbound HTTPS requests** through a local outbox:

- **In order, at least once.** Each batch carries a stable `Idempotency-Key`, so your server can ignore resends.
- **Signed.** `X-ORR-Signature` is an HMAC-SHA256 of the request, made with a secret you choose.
- **Retried.** Network errors and 5xx responses retry with backoff. 4xx responses wait for you to press **Retry failed**.
- **Two formats.** JSON webhooks with full detail, or one simple URL call per result, such as `https://example.com/save?bib={bib}&time={elapsed}`.

```json
{
  "type": "passings",
  "event_name": "Hill Bomb 2026",
  "passings": [{
    "transponder": "KCBKM93", "timing_point": "Finish", "bib": "12",
    "participant": { "first_name": "Ada", "last_name": "Lovelace", "category": "Open" },
    "timestamp": "2026-06-14T10:00:47.312Z",
    "run": {
      "elapsed_ms": 47312, "run_no": 1, "session_id": 2,
      "splits": [
        { "point": "Hairpin", "elapsed_ms": 15220, "sector_ms": 15220 },
        { "point": "Speed trap", "elapsed_ms": 31904, "sector_ms": 16684 }
      ]
    }
  }]
}
```

Screens at the venue can follow along live on the local WebSocket at `ws://<laptop>:8360/ws`. The full payload, headers, signature-check code and URL placeholders are in **[docs/RELAY.md](docs/RELAY.md)**.

## Reference

<details>
<summary><b>Supported hardware and protocol</b></summary>
<br>

OpenRaceResult speaks the decoder ASCII protocol used over TCP port 3601 and USB or RS232 serial. It handles pushed passings, resuming after a disconnect, the status of the box, loops and antennas, and Active transponders with Store Mode loops. It was built from the published record formats and has been tested against a simulator. The first field test is a downhill skate race. If your box sends something the app doesn't recognise, open an issue with a few lines from `raw.log`. Details and open questions are in **[docs/PROTOCOL.md](docs/PROTOCOL.md)**.

</details>

<details>
<summary><b>Local API</b></summary>
<br>

Everything in the interface is plain JSON over HTTP on `127.0.0.1:8360`, so it can be scripted.

| Endpoint | Purpose |
|---|---|
| `GET /api/status` | Connection and decoded box status |
| `GET /api/reads`, `/api/reads.csv` | Every chip read; filter with `q`, `kind`, `point`, `from`, `to` |
| `GET /api/runs`, `/api/runs.csv` | Runs with splits and their session |
| `GET /api/sessions`, `/api/sessions/{id}/results` | Race-day schedule, standings and heats |
| `POST /api/sessions/{id}/status`, `/seed` | Start or finish a session, seed heats |
| `POST /api/passings` | Record a missed read: `{ "bib": "12" }` |
| `GET/POST/PUT/DELETE /api/participants` | Riders; `POST /api/participants/import` takes CSV |
| `GET/POST/PUT/DELETE /api/destinations` | Result sharing; `/{id}/test`, `/{id}/retry`, `/{id}/backfill` |

</details>

<details>
<summary><b>How it's built</b></summary>
<br>

```
main.go                single binary: web server + embedded UI, opens the browser
internal/protocol      device protocol: passing records, pushes, GETSTATUS decoding
internal/reader        serial, TCP and simulator sources; handshake, resume, auto-detect
internal/store         SQLite: riders, reads, course, runs and splits, sessions, heats, outbox
internal/relay         delivery workers for webhooks and URL calls, with retries and signing
internal/server        JSON API, live WebSocket, embedded SvelteKit UI
web/                   SvelteKit interface, built into the binary
```

Go with no cgo (`modernc.org/sqlite`, `go.bug.st/serial`, `coder/websocket`), so it cross-compiles to every platform. Data lives in `%AppData%\OpenRaceResult` or `~/Library/Application Support/OpenRaceResult`, along with `raw.log`, which keeps every line the box sent.

</details>

<details>
<summary><b>Develop</b></summary>
<br>

```bash
# Go 1.26+, Node 22+
make web               # build the UI into the binary
go run . -data ./.data # http://127.0.0.1:8360

cd web && npm run dev  # UI with hot reload, proxied to the Go app
make test              # Go tests + svelte-check
```

Flags: `-listen 127.0.0.1:8360`, `-data <dir>`, `-no-browser`, `-version`. Push a `v*` tag to build the macOS app, the Windows exe and a Linux binary as a GitHub release.

</details>

## Disclaimer

OpenRaceResult is an independent open-source project. It is not affiliated with, endorsed by, or supported by RACE RESULT AG or any other timing-hardware maker. Product names are used only to describe compatibility. Always keep a backup timing method for events where results matter.

## License

[MIT](LICENSE)
