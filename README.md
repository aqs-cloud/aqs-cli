# aqs-cli

Open-source AQS Cloud CLI written in Go.

Repo: https://github.com/aqs-cloud/aqs-cli

## Quick install

### Linux / macOS

```bash
curl -fsSL https://raw.githubusercontent.com/aqs-cloud/aqs-cli/main/install.sh | bash
```

Verify the installation:

```bash
aqs version
```

### Windows (PowerShell)

Open Windows PowerShell or PowerShell in Windows Terminal and run:

```powershell
irm https://raw.githubusercontent.com/aqs-cloud/aqs-cli/main/install.ps1 | iex
aqs version
aqs login
```

The installer automatically selects the Windows AMD64 (x64) or ARM64 release,
verifies its SHA-256 checksum, and installs `aqs.exe` to
`%LOCALAPPDATA%\AQS\bin`. It adds that directory to your user PATH and the
current PowerShell session. The default installation does not require an
administrator terminal. Reopen any other terminals to pick up the PATH change.

For a custom installation directory, download and run the installer:

```powershell
$installer = Join-Path $env:TEMP 'aqs-install.ps1'
Invoke-WebRequest -UseBasicParsing `
  -Uri 'https://raw.githubusercontent.com/aqs-cloud/aqs-cli/main/install.ps1' `
  -OutFile $installer
& $installer -InstallDir "$env:USERPROFILE\Tools\AQS"
```

To install a specific published release, also pass `-Version <release-tag>`
(replace `<release-tag>` with the desired tag from the
[releases page](https://github.com/aqs-cloud/aqs-cli/releases)).

If PowerShell blocks the downloaded script, run it with an execution-policy
override for that process, then open a new terminal:

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File $installer
```

If `aqs` is not recognized after installation, check the binary directly:

```powershell
& "$env:LOCALAPPDATA\AQS\bin\aqs.exe" version
```

For a custom installation, use that directory instead. Confirm it is in your
user PATH and reopen the terminal.

### Manual Windows installation

Download `aqs_windows_amd64.zip` for x64 or `aqs_windows_arm64.zip` for
ARM64, plus its matching `.sha256` file, from the
[releases page](https://github.com/aqs-cloud/aqs-cli/releases).
In the download directory, verify and extract the archive (change `$asset` for
ARM64):

```powershell
$asset = 'aqs_windows_amd64.zip'
$expected = ((Get-Content -Raw "$asset.sha256").Trim() -split '\s+')[0]
$actual = (Get-FileHash -Algorithm SHA256 $asset).Hash
if ($expected -notmatch '^[a-fA-F0-9]{64}$' -or $actual -ne $expected) {
  throw 'Release archive checksum verification failed.'
}
$installDir = Join-Path $env:LOCALAPPDATA 'AQS\bin'
Expand-Archive -LiteralPath $asset -DestinationPath $installDir -Force
& "$installDir\aqs.exe" version
```

Add `$installDir` to your user PATH and open a new terminal to run `aqs`
from any directory. Docker with Linux containers enabled is required for local
image builds; installation and remote management commands can run without it.

## Features

- Token-based auth (`login`, `logout`, `whoami`)
- Persistent Bubble Tea TUI for project/container/tunnel workflow (`projects`)
- Single and multiple tunnel connect flows
- SSH, one-shot command exec, and log streaming for containers
- Local-first stack orchestration for Compose-style apps (`stack`)
- Local tunnel status screens while sessions are active
- Local `aqs deploy` flow with reusable `aqs-builder`, `aqs.build.json`, deploy diffs, and resumable image uploads
- Build config helpers: `aqs build init|validate|edit|explain`
- Debug mode for API requests/responses (`--debug` or `AQS_DEBUG=1`)
- Managed Realtime servers, apps, keys, bindings, webhooks, events, live inspector and E2E key generation (`realtime`, alias `rt`)
- Managed Streams: stream servers, inputs and keys, channels, restream destinations, mixers and scenes, playlists, schedules, recordings and clips, playback keys, webhooks, live control, the studio socket, publishing with a local ffmpeg and playback (`stream`, alias `live`)
- Managed Databases (PostgreSQL, MySQL, SQLite/libSQL): create, connect, query, users, network, app bindings, export/import (`db`)
- Object Storage: storage projects, buckets, object upload/download, S3 access keys, published assets and video encoding (`storage`)
- Web Analytics: sites for external websites or AQS Cloud domains, install snippets, stats, realtime visitors, exports, usage and ingest keys (`analytics`)
- AQS Cloud VPN: private networks, nodes, enrollment keys, links, reachability checks, traffic and joining this machine (`vpn`)
- Built-in version and self-update commands
- Tunnel service mode (`service`)
- GitHub Pages documentation page in `index.html`

## Commands

```bash
aqs login [--token <TOKEN>]
aqs logout
aqs whoami
aqs projects
aqs project <list|history|transfer|transfers> [options]   # details: aqs project help
aqs deploy [advanced|--advanced] [--project <id|name|new>] [--region <region>] [--yes]
              [--config <path>] [--detach] [--dockerfile <path>] [--builder-version <tag>]
aqs stack plan [--file <compose-file>]
aqs stack up [--file <compose-file>] [--project <id|name|new>] [--region <region>] [--yes] [--remove-orphans] [--no-build]
aqs stack status [--file <compose-file>]
aqs stack logs [service...] [--follow|-f]
aqs stack exec <service> -- <cmd> [args...]
aqs stack ssh <service>
aqs stack down [--file <compose-file>] [--volumes] [--yes]
aqs build init [--config <path>] [--dockerfile <path>] [--force] [--print]
aqs build validate [--config <path>] [--dockerfile <path>] [--builder-version <tag>] [--json]
aqs build edit [--config <path>]
aqs build explain [--config <path>] [--dockerfile <path>] [--builder-version <tag>] [--json]
aqs tunnel <containerIdOrName> <localPort> <targetPort>
aqs ssh <containerIdOrName> [-- <cmd> [args...]]
aqs exec <containerIdOrName> -- <cmd> [args...]
aqs logs <containerIdOrName> [--follow|-f]
aqs orgs
aqs version
aqs update --check
aqs update
aqs service [--port <port>]
aqs realtime <list|info|create|delete|start|stop|restart|resize|apps|keys|bind|env|publish|send|tail|webhooks|channels|history|insights|keygen|...> [options]
aqs stream <list|info|create|delete|speed|start|stop|settings|live|usage|inputs|channels|destinations|mixers|scene|playlists|schedules|recordings|clips|playback-keys|webhooks|control|tail|push|play|...> [options]
aqs db <list|engines|info|create|delete|start|stop|restart|resize|url|env|connect|shell|query|users|databases|network|bind|export|import|...> [options]
aqs storage <list|create|info|usage|buckets|ls|put|get|rm|url|keys|publish|share|encode|...> [options]
aqs analytics <sites|verify|snippet|stats|realtime|export|usage|keys> [options]
aqs vpn <networks|nodes|keys|links|check|top|metrics|events|activity|up|down|status|doctor> [options]
```

Diagnose connection, auth, proxy, clock-skew and version problems:

```bash
aqs doctor          # exits non-zero if any check fails
aqs doctor --json
```

Global flags go before the command (subcommand flags such as `db query --timeout` are separate):

```bash
aqs --timeout 90s projects     # limit each API request (default 45s)
aqs --json-errors deploy       # errors as JSON on stderr
aqs --no-retry projects        # do not retry failed requests
```

## Managed Realtime

`aqs realtime` (alias `rt`) manages AQS Cloud Managed Realtime: Pusher-compatible
WebSocket servers with AQS Cloud extensions and built-in end-to-end encryption.
`<server>` is a realtime server id or name (add `--project <id|name>` when two
projects use the same name). `<app>` is an app id or name; `--app` may be omitted
when the server has one app. Every command that prints data accepts `--json`.

```bash
aqs rt list [--project <id|name>]
aqs rt info chat
aqs rt create chat --size small --project new                  # quotes the monthly price and asks to confirm
aqs rt create chat --size small --project my-managed --yes      # scripts: --yes accepts the quoted price
aqs rt delete chat                                              # type the name to confirm, or --yes
```

`create` reads the sizes from the managed catalog, quotes the price from the
pricing endpoint (`$x.xx/month`, billed hourly), asks for confirmation unless
`--yes` is given, creates the server (in a new managed project with
`--project new`; AQS Cloud chooses the region of managed projects) and waits for the operation with a progress spinner. Pass
`--no-wait` to return right away, `--cpu`/`--memory` for a custom size and
`--app <name>` to name the first app (default `production`).

Apps, keys and bindings:

```bash
aqs rt apps chat
aqs rt apps create chat staging --origins https://app.example.com --encryption required
aqs rt apps update chat staging --client-events --history durable --history-ttl 1h
aqs rt apps delete chat staging
aqs rt keys list chat --app staging
aqs rt keys create chat --app staging          # prints the new secret once
aqs rt keys rotate chat --app staging --grace 24h
aqs rt keys revoke chat <keyId> --app staging
aqs rt keys reveal chat --app staging           # audited secret reveal
aqs rt bind chat --to web --preset laravel --client-prefix VITE_
aqs rt bind list chat
aqs rt bind remove chat <bindingId>             # removes the variables it wrote; --keep-variables keeps them
aqs rt env chat --app staging --format dotenv   # add --reveal to include the secret
```

App settings flags for `apps create`/`apps update`: `--origins <a,b>`,
`--client-events[=false]`, `--subscription-count[=false]`, `--require-auth[=false]`,
`--encryption off|optional|required`, `--history off|memory|durable`,
`--history-ttl <duration>`, `--history-max <n>`, `--offline-queue[=false]`,
`--max-connections <n>`, `--max-message-bytes <n>` and `--payload-preview[=false]`.

Secrets are printed only by `keys create`, `keys reveal`, and by `--reveal` on
`apps create`, `keys rotate` and `env`. `keys create` always prints the new
secret, the one time it is shown (as in the web dialog): in text mode with a
warning on stderr, with `--json` in the `secret` field. `keys rotate` shows how long the old key
keeps working (the grace period). `--debug` never prints secrets or tokens.

Events and debugging:

```bash
aqs rt publish chat --channel orders --event order.updated --data '{"id":42}'
echo '{"id":42}' | aqs rt publish chat orders order.updated
aqs rt send chat --connection 1234567890.1234567890 --event notice --data hello
aqs rt send chat --user u_42 --event notice --data-file ./notice.json
aqs rt tail chat --family msg,conn --channel-prefix orders
aqs rt tail chat --json | jq .
aqs rt insights chat --window 6h
```

Event data is sent as text from `--data`, `--data-file <path|->` or stdin.
End-to-end connection ids (`<socket_id>~<key>`) carry a client key that must
never reach AQS Cloud: the CLI removes the key before any request. Plaintext sends
to such ids are refused; encrypt end-to-end direct messages on your own server
with the AQS Cloud server SDK (or pass `--strip-key` to send unencrypted plaintext
to the socket id).

`tail` opens the live inspector. It gets a short-lived inspector token from the
Dashboard, connects to `wss://<host>/aqs/v1/inspect` with the token's origin
(the API origin when the token names none) as `Origin`, sends the token in the first frame, and reconnects with a new token
when the session ends. It prints one line per event (`--json` for JSON lines)
and notes sampling and dropped events on stderr. Press Ctrl-C to stop.

End-to-end master keys are generated locally and never sent anywhere:

```bash
aqs rt keygen --kid k2      # k2:<base64 of 32 random bytes>
```

Put the key first in `AQS_REALTIME_E2E_KEYS` (comma-separated `kid:base64`
entries; the first one encrypts) on your own servers.

Manage the server lifecycle and API allowlist:

```bash
aqs rt stop chat
aqs rt start chat
aqs rt restart chat
aqs rt resize chat --size small --yes
aqs rt upgrade chat --yes
aqs rt rename chat team-chat
aqs rt protect team-chat on
aqs rt network allow team-chat --my-ip --label office
aqs rt network remove team-chat 203.0.113.10/32
```

Commands wait for the operation unless you pass `--no-wait`. Restarts use an
in-place handoff that preserves connections; resize applies live. Upgrades and
stops drain clients. The network allowlist guards the server HTTP API;
WebSocket clients are never IP-restricted. Realtime servers always have public
access. Use `--json` for structured lifecycle output and `--timeout` to limit
how long to wait.

Logs, metrics and operations (the same commands work for `aqs db`):

```bash
aqs rt logs chat                    # last 64 KB of the server's stdout and stderr
aqs rt logs chat --tail 512k --follow   # polls every 2 s and prints new lines; Ctrl-C stops
aqs rt metrics chat --window 6h     # CPU, memory, storage, network, connections, channels, messages
aqs rt operations chat --limit 10   # create, restart, resize, upgrade, ... with status and errors
```

`--tail` takes bytes (`65536`, `64k`, `1m`; 4 KB to 2 MB). `--window` takes 5m to 7d.
`metrics` and `operations` accept `--json`.

Webhooks:

```bash
aqs rt webhooks chat                            # ID, URL (host and path), EVENTS, ENABLED, KEY
aqs rt webhooks create chat --url https://example.com/hooks/realtime --events channel_occupied,member_added
aqs rt webhooks create chat --url https://example.com/hooks/realtime --events client_event --key <keyId> --disabled
aqs rt webhooks update chat <webhookId> --events channel_occupied,channel_vacated --enable
aqs rt webhooks test chat <webhookId>           # sends a signed aqs.test event and shows the response
aqs rt webhooks deliveries chat --status failed --limit 20
aqs rt webhooks redeliver chat <deliveryId>
aqs rt webhooks delete chat <webhookId>         # asks to confirm, or --yes
```

Webhook URLs must use `https://` on a public host (port 443 or 8443).
`--events` is checked against the event names in the managed catalog
(`channel_occupied`, `channel_vacated`, `member_added`, `member_removed`,
`client_event`, `cache_miss`, `subscription_count` and the `aqs.*`
connection, presence and delivery events). `update` sends only the flags you
give. Tables show a webhook URL without its query string; `--json` prints the
URL as stored.

Deliveries are batched POSTs signed with the secret of the webhook's key
(`--key`, an app key id or public key; by default the app's newest active key):
`X-Pusher-Key` and `X-Pusher-Signature` (HMAC-SHA256 hex of the body, so the
`webhook()` validators of Pusher server libraries work), plus
`X-AQS Cloud-Delivery-Id` (dedupe on it: delivery is at least once) and
`X-AQS Cloud-Signature: t=<unix seconds>,v1=<HMAC-SHA256 hex of "<t>.<body>">`
(reject old `t` values to stop replays). Failed deliveries are retried with
backoff for up to 24 hours, then marked `dead`; the delivery log keeps 7 days
and any delivery can be queued again with `redeliver`. `test` is not written to
the delivery log; it exits non-zero when the receiver does not answer 2xx.

Live state, history and usage:

```bash
aqs rt channels chat --prefix presence-          # occupied channels: NAME, TYPE, SUBSCRIBERS, USERS
aqs rt channels inspect chat presence-room --members 50
aqs rt history chat --channel orders --limit 20  # OFFSET, AT, EVENT, SIZE, DATA
aqs rt history purge chat --channel orders       # without --channel: every channel of the app
aqs rt connections chat --user u_42              # SOCKET ID, APP, USER, CHANNELS, PROTOCOL, LIBRARY, CONNECTED
aqs rt disconnect chat --connection 1234567890.1234567890
aqs rt disconnect chat --connection 1234567890.1234567890 --mode disconnect
aqs rt disconnect chat --user u_42               # every connection and session of the user
aqs rt usage chat --since 7d                     # or --since 2026-10-01; default: the last 30 days
```

`history` reads the messages the app retains (`--history memory|durable` on
the app). Messages of `private-encrypted-` channels and `aqs.e2e` envelopes
stay opaque: AQS Cloud cannot read them, so the table shows them as end-to-end
encrypted (decrypt them on your own server with the AQS Cloud server SDK).
`connections` lists every app of the server; its `--user` and `--channel`
filters need an app when the server has several (`--app`).

`disconnect` uses `--mode terminate` by default: the connection closes with
code 4009, the client does not reconnect and its session is discarded.
`--mode disconnect` closes with code 4200: the client reconnects at once and
AQS Cloud SDK clients resume their session. `--user` always terminates. Like
`send`, `disconnect` strips the client key from end-to-end connection ids
(`<socket_id>~<key>`) before any request, and `connections` never prints one.
`history purge`, `disconnect` and `webhooks delete` ask for confirmation; pass
`--yes` in scripts.

`usage` prints daily totals per app (UTC days, kept 400 days): peak
connections, connection minutes, messages in and out, bytes in and out and
webhook deliveries.

## Managed Streams

`aqs stream` (alias `live`) manages AQS Cloud Managed Streams: live video and
audio servers that take RTMP(S), SRT, WHIP, Icecast or pulled sources, mix and
transcode them, restream them to other platforms and play them back over
LL-HLS, WebRTC (WHEP) and audio streams. `<server>` is a stream server id or
name (add `--project <id|name>` when two projects use the same name); inputs,
channels and the other resources take an id or a name. Every command accepts
`--json`. `aqs stream help` prints the whole command tree and
`aqs stream <resource> help` every flag of a resource.

Servers are priced by **speed** (the Mbps cap, billed per hour while the
server runs, with the owner's first 25 Mbps free), plus processing and
bandwidth by use. `create` and `speed` show the quote and ask to confirm
(`--yes` skips the question; scripts must pass it).

```bash
aqs stream create "Acme TV" --speed 100 --timezone Africa/Kigali   # prints the first stream key once, with OBS settings
aqs stream list
aqs stream info acme-tv
aqs stream speed acme-tv 250 --yes       # applies live; publishers and viewers stay connected
aqs stream stop acme-tv                  # no speed charge while stopped; players show the offline card
aqs stream start acme-tv
aqs stream live acme-tv                  # inputs, channels, destinations and mixers right now
aqs stream usage acme-tv --month 2026-10 # speed, processing and bandwidth, free allowance, month estimate
aqs stream settings acme-tv --offline-slate <graphic> --origins https://acme.example
aqs stream delete acme-tv                # type the name to confirm, or --yes
```

Inputs, channels and destinations:

```bash
aqs stream inputs create acme-tv Camera --protocols rtmps,srt --backup-key   # keys print once
aqs stream inputs get acme-tv Camera          # connection details per protocol, keys masked
aqs stream inputs keys reveal acme-tv Camera  # stream admin only
aqs stream inputs keys rotate acme-tv Camera --role primary --yes
aqs stream channels create acme-tv Main --source input:Camera --latency low --dvr 60
aqs stream channels update acme-tv Main --access token --no-webrtc
aqs stream channels playback acme-tv Main     # HLS, WHEP, embed, thumbnail and audio URLs, embed code
aqs stream channels token acme-tv Main --ttl 1h   # a test viewer token
printf '%s\n' "$YOUTUBE_KEY" | aqs stream destinations create acme-tv YouTube --platform youtube --source channel:Main --stream-key-stdin
aqs stream destinations start acme-tv YouTube
```

Secrets never come from arguments: destination keys and SRT passphrases are
read from stdin (`--stream-key-stdin`, `--srt-passphrase-stdin`). Output masks
stream keys, tokens, webhook secrets and URL credentials unless you run a
`reveal`; new keys and secrets (input keys, playback key and webhook secrets)
print once when they are created or rotated. Platform presets fill the
destination URL; `custom` and `linkedin` need `--url`.

Mixers, playlists, schedules, recordings and the rest take flags for common
fields and `--file <spec.json|->` for the full Dashboard API body (camelCase,
flags win over the file):

```bash
aqs stream mixers create acme-tv Show --preset 1080p30
aqs stream mixers update acme-tv Show --file show.json
aqs stream scene switch acme-tv Show Interview --fade 500ms
aqs stream playlists create acme-tv Loop --item asset:<link>:<assetId> --item https://cdn.example/intro.m3u8 --loop
aqs stream schedules create acme-tv "Evening news" --start 2026-11-02T18:00 --duration 60 --rrule "FREQ=WEEKLY;BYDAY=MO,WE,FR" \
  --on-start '{"op":"channel.start","channel":"sch_…"}'
aqs stream schedules preview acme-tv --start 2026-11-02T18:00 --duration 60 --rrule "FREQ=DAILY"
aqs stream recordings acme-tv --channel Main
aqs stream clips create acme-tv --channel Main --from -90s --to -0s --name "Goal"
aqs stream playback-keys create acme-tv web       # the signing secret prints once
aqs stream webhooks create acme-tv --url https://acme.example/hooks/stream --events channel.live,input.connected
aqs stream graphics upload acme-tv lower-third.html
aqs stream storage-links create acme-tv --storage-project media --bucket recordings --mode read_write
aqs stream domains create acme-tv live.acme.example   # prints the CNAME to add, then: domains verify
aqs stream bindings create acme-tv --to web --playback-key web --channel Main --client-prefix NEXT_PUBLIC_
```

Live control and the studio socket:

```bash
aqs stream control acme-tv --go-live Main --destination-start YouTube --record-start Main
aqs stream control acme-tv --slate Main=on
aqs stream control acme-tv --op '{"op":"playlist.next","channel":"sch_…"}'
aqs stream tail acme-tv                 # events and live state changes; Ctrl-C stops
aqs stream tail acme-tv --meters        # plus audio levels (every input and channel, at most 16)
aqs stream tail acme-tv --watch in:Camera,mx:Show --json
```

`control` sends every op in one request and fails (exit code 5) when any op
fails. `tail` gets a short-lived studio token from the Dashboard, connects to
`wss://<host>/v1/studio` and sends the token in the first frame (never in the
URL); it reconnects with a new token after network errors and stops with an
error when the server refuses the session.

Publishing and playback:

```bash
aqs stream push acme-tv show.mp4 --loop                 # SRT by default; the key comes from reveal
aqs stream push acme-tv show.mp4 --protocol rtmps --input Camera
aqs stream push acme-tv device                          # webcam: v4l2 (Linux), avfoundation (macOS)
aqs stream push acme-tv 'device:video=Integrated Camera' # DirectShow on Windows
printf '%s\n' "$KEY" | aqs stream push acme-tv show.mp4 --key-stdin   # without stream admin
aqs stream push acme-tv show.mp4 --dry-run              # prints the ffmpeg command line
aqs stream play acme-tv Main                            # mpv or ffplay, with a test token if needed
aqs stream play acme-tv Main --url-only
```

`push` runs a local `ffmpeg` (it tells you how to install it when missing)
with the recommended low-latency settings: H.264 without B-frames, 2 s
keyframes, CBR at `--bitrate` (4,500 kbps by default), AAC 160 kbps 48 kHz.
The stream key never reaches ffmpeg: ffmpeg encodes to its standard output
(MPEG-TS for SRT, FLV for RTMPS) and the CLI itself carries the stream to the
server (SRT with the `publish:<key>` stream id and the input's passphrase, or
RTMPS with a built-in publisher). So the key is not in any process listing,
environment, temporary file or log. `play` opens the channel's HLS URL; for
token channels it asks the Dashboard for a test token (`--ttl`, at most 24 h)
signed with the newest playback key, which then appears in the player's
command line.

## Managed Databases

`aqs db` (aliases `database` and `databases`) manages PostgreSQL, MySQL and
SQLite/libSQL instances. Use an instance id or name, with `--project` when names
are ambiguous. AQS Cloud chooses the region. Run `aqs db engines` for the
available engine versions, size presets and current prices.

```bash
aqs db engines
aqs db create app-db --engine postgresql --size nano --storage 10 --project new
aqs db list
aqs db info app-db --json
aqs db url app-db                       # password hidden
aqs db env app-db --reveal               # treat the output as a secret
aqs db credentials app-db --reveal
aqs db credentials rotate app-db --yes
aqs db connect app-db -- --version       # local psql or mysql client
aqs db shell app-db                     # remote console, no local client needed
aqs db bind app-db --to web --new-user --access read_write
aqs db bind list app-db
aqs db bind remove app-db <bindingId> --yes
```

Creation shows a price quote and asks for confirmation; scripts must pass
`--yes`. Pick an existing managed project with `--project <id|name>`, or create
one with `--project new [--project-name <name>]`. MySQL defaults to the smallest
preset with at least 1 GiB of RAM. The default database is `app` (override with
`--database` for PostgreSQL/MySQL); the admin username is fixed to `admin`.
`--no-wait` returns when creation is accepted; `--timeout` limits the wait.

Credentials stay hidden unless you use `--reveal` or create/rotate them.
`connect` passes passwords through the client's environment, and any client
arguments follow `--`. libSQL uses its HTTPS-compatible URL and an auth token;
use a libSQL SDK or `aqs db query` instead of a PostgreSQL/MySQL client.
Bindings write `DATABASE_URL`, or `LIBSQL_URL` and `LIBSQL_AUTH_TOKEN`, into a
Cell project's environment. Deploy the app to pick up the new values.
`--new-user` creates a dedicated PostgreSQL/MySQL user for the binding.

```bash
aqs db stop app-db
aqs db start app-db
aqs db restart app-db
aqs db resize app-db --size small --storage 20 --restart --yes
aqs db upgrade app-db --yes
aqs db rename app-db orders-db
aqs db protect orders-db on
aqs db network orders-db
aqs db network allow orders-db --my-ip --label office
aqs db network remove orders-db 203.0.113.10/32
aqs db network public orders-db off --yes
aqs db protect orders-db off
aqs db delete orders-db --yes --wait
```

Storage can only grow. Resize shows the old and new prices; some changes need a
restart (`--restart` applies it now). Stopped instances pay for storage only.
Deletion requires the instance name or `--yes`, and protection must be off.
Public access is on by default; `--allow` or `--allow-my-ip` at creation sets an
IP allowlist. `--private`, or disabling public access later, removes the public
endpoint, including access by bound apps that use that hostname. TLS is always
required when connecting to a public endpoint.

Run SQL:

```bash
aqs db query mydb "SELECT id, email FROM users LIMIT 5"
aqs db query mydb --file ./report.sql --format csv > report.csv
cat migrate.sql | aqs db query mydb --write
aqs db query mydb "SELECT * FROM orders" --database shop --max-rows 2000 --format json
```

Queries run read-only unless you pass `--write`; a read-only run that tries to
change data fails and says so. The SQL comes from the argument, `--file <path|->`
or stdin (up to 100 KB; use `aqs db import` for larger scripts). Each statement
prints a table (`NULL` for null values) or its command tag; results are capped at
`--max-rows` (default 500, at most 5000) and `--timeout` (default 30s, at most 60s).
`--format csv` prints a single result set. Notices and errors (code, position, hint)
go to stderr, and the command exits non-zero when a statement fails.

Logical databases, users and access (PostgreSQL and MySQL):

```bash
aqs db databases mydb                           # default and system databases are marked
aqs db databases create mydb shop --owner app_user
aqs db databases delete mydb shop --force       # asks you to type the name; --force disconnects sessions first
aqs db users mydb
aqs db users create mydb reporter --preset read_only --databases shop
aqs db users update mydb reporter --preset read_write --all-databases
aqs db users rotate mydb reporter
aqs db users delete mydb reporter --reassign-to admin
```

Presets: `read_only`, `read_write` (the default; can also run migrations) and
`admin` (all databases; never a superuser). `users create` and `users rotate`
print the password once (with `--json`, in `password`). The primary admin user
cannot be deleted; rotate its password with `aqs db credentials rotate`.

Access tokens (SQLite/libSQL) and extensions (PostgreSQL):

```bash
aqs db tokens create mylite ci --access read_only --expires 30   # prints the token once
aqs db tokens mylite
aqs db tokens revoke mylite <tokenId>
aqs db extensions mydb --database shop
aqs db extensions install mydb pgcrypto --database shop
aqs db extensions remove mydb pgcrypto --cascade
```

New tokens have full access unless you pass `--access read_only`. libSQL cannot
revoke a single token: `tokens revoke` rotates the signing key, which invalidates
every token of the instance (apps connected with `aqs db bind` get a new token).

Export and import:

```bash
aqs db export mydb --database shop               # waits, then downloads to the current directory
aqs db export mydb --format sql --output shop.sql
aqs db export mydb --no-wait                     # prints the export id
aqs db exports mydb
aqs db exports download mydb <exportId> --output shop.dump
aqs db import mydb ./shop.dump --database shop
```

PostgreSQL exports default to the `native` format (`pg_dump -Fc`); `--format sql`
gives plain SQL. MySQL and libSQL export gzip-compressed SQL. Exports are kept for
7 days, and the CLI never overwrites an existing file. `import` asks for
confirmation, uploads the file (up to 5 GB) and runs it against the existing data;
it stops at the first error. The format comes from the file name: `.dump` and
`.backup` are PostgreSQL native dumps, `.sql` and `.sql.gz` are SQL; pass
`--format` for other names. There are no automatic backups yet, so export before
risky changes.

Certificates, sessions, query insights and configuration:

```bash
aqs db cert mydb --output mydb-ca.pem   # CA for sslmode=verify-full / --ssl-mode=VERIFY_IDENTITY
aqs db sessions mydb
aqs db sessions cancel mydb <sessionId>       # cancels the running query
aqs db sessions terminate mydb <sessionId>    # closes the connection
aqs db insights mydb --order-by mean_time --limit 10
aqs db insights reset mydb
aqs db config mydb                      # --all for every setting
aqs db config set mydb work_mem=16MB max_connections=200 --restart later --note "more memory"
aqs db config set mydb work_mem=        # back to the default
aqs db config history mydb
aqs db config revert mydb 3
aqs db logs mydb --follow
aqs db metrics mydb --window 24h
aqs db operations mydb
```

`config set` validates the change, shows the diff and which settings need a
restart, and asks before applying. With `--restart later` (the default) those
settings wait for the next `aqs db restart`; `--restart now` restarts the
database right away. Sessions opened by AQS Cloud (console, monitoring) are marked
and cannot be cancelled. `logs` needs the database operate permission. Engine
features are checked first: tokens are libSQL-only, extensions PostgreSQL-only,
and libSQL has no users, sessions, insights or configuration.

## Object Storage

`aqs storage` manages AQS Cloud Object Storage: S3-compatible buckets, objects,
scoped access keys, published assets and video encoding. Storage projects are
regional: you pick a region that offers Object Storage when you create one.
`<project>` is a Storage project id or name; `--project` may be omitted when you
have exactly one Storage project, or set `AQS_STORAGE_PROJECT`. Object paths
are `<bucket>/<key>`. Commands that print data accept `--json`.

```bash
aqs storage list
aqs storage create media --region <id|name>     # asks to confirm unless --yes, then waits until ready
aqs storage info media                            # S3 endpoint, state, usage, buckets
aqs storage usage media                           # used/quota, egress and encoding per day (30 days)
aqs storage delete media                          # type the name to confirm, or --yes
```

Deleting a Storage project revokes its access keys at once; its buckets and
objects are removed after the region's recovery window.

Buckets and objects:

```bash
aqs storage buckets create photos --versioning enabled
aqs storage buckets update photos --versioning suspended --image-retention 30d
aqs storage buckets delete photos                 # only empty buckets
aqs storage ls                                    # buckets
aqs storage ls photos/2026/                       # "directories" (PRE) and objects
aqs storage ls photos --recursive --limit 0       # every key
aqs storage put ./cat.jpg photos/                 # key photos/cat.jpg
aqs storage put ./site photos/www --recursive     # site/a/b.html -> www/a/b.html
aqs storage get photos/cat.jpg ./cat.jpg          # --force overwrites; "-" writes to stdout
aqs storage rm photos/old/ --recursive            # lists, counts and asks to confirm (or --yes)
aqs storage url photos/cat.jpg                    # temporary download link (15 minutes)
```

`put` streams each file to a short-lived signed upload URL. The content type
comes from `--content-type`, then the file extension, then the file's first
bytes. One upload is limited to 20 GB; for larger files use an S3 client with
multipart upload and a key from `keys create`. Versioning can be enabled or
suspended but not turned off again; image retention (`keep` or 1h to 365d)
controls how long generated image variants are cached.

S3 access keys:

```bash
aqs storage keys
aqs storage keys create backend                         # read/write on every bucket
aqs storage keys create cdn --read-only --bucket photos --format dotenv
aqs storage keys create backend --to web                # writes the variables into Cell project "web"
aqs storage keys revoke <accessKey>
```

The secret is printed once, when the key is created (with a warning on
stderr). `--format dotenv|json` and `--to` use `AQS_STORAGE_ENDPOINT`,
`AQS_STORAGE_REGION`, `AQS_STORAGE_ACCESS_KEY_ID`,
`AQS_STORAGE_SECRET_ACCESS_KEY`, `AQS_STORAGE_BUCKET` (bucket-scoped keys
only) and the AWS SDK names `AWS_ENDPOINT_URL_S3`, `AWS_REGION`,
`AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`. `--to` stores the secrets as
secret variables, prints only the variable names, reloads the project's
containers, and revokes the new key again if the variables cannot be written.
AQS Cloud Storage accepts any SigV4 signing region (the CLI uses `us-east-1`); use
path-style addressing. `--debug` never prints secrets.

Assets and video:

```bash
aqs storage publish photos/cat.jpg                # public asset; prints page and file URLs
aqs storage publish photos/report.pdf --protected # prints the asset access key
aqs storage share photos/clip.mp4 --expires 2h    # temporary link (5m to 24h)
aqs storage assets --bucket photos
aqs storage unpublish photos/cat.jpg              # deletes the asset AND the object
aqs storage encode photos/clip.mp4 --max-height 1080 --wait
aqs storage media                                 # encoding jobs
```

A published asset's page URL shows a viewer; add `/media` for the file itself.
Protected assets need `?key=<access key>` (or the `X-Asset-Key` header) or a
`share` link. `unpublish` removes the asset together with its source object,
renditions and image variants, so download the object first if you want to keep
it. `encode` produces HLS renditions up to the chosen height (default 720);
`--wait` follows the job and prints a signed player URL.

## Web Analytics

`aqs analytics` manages AQS Cloud Web Analytics: cookieless website analytics
billed per event. A site lives in a Cell or Box project (for a domain the
project serves on AQS Cloud) or in a standalone Analytics project (for a website
hosted anywhere). `<site>` is a site id, public id (`hfa_…`), name or domain,
and may be omitted when you have exactly one site; `--project` narrows the
search.

```bash
aqs analytics sites                                  # every site, with its state and last event
aqs analytics verify example.com --project stats     # prints the TXT record to add, then reports "verified"
aqs analytics sites create example.com --project new --region <id|name>   # standalone Analytics project
aqs analytics sites create docs.example.com --domain www.docs.example.com --retention 90 --project stats
aqs analytics sites enable --domain app.example.com  # a domain your Cell project serves: AQS Cloud injects the script
aqs analytics snippet docs.example.com              # the <script> tag for every page's <head>
aqs analytics sites status docs.example.com         # has an event arrived yet?
aqs analytics sites pause|resume|delete <site>      # delete asks to confirm unless --yes
```

A website hosted elsewhere must be covered by a verified custom domain of
yours (`aqs analytics verify`; a verified `example.com` covers its
subdomains). `sites enable` finds the Cell or Box project that serves the
hostname and turns on script injection (`--no-inject` to add the snippet
yourself).

```bash
aqs analytics stats docs.example.com                          # last 30 days, top pages and sources
aqs analytics stats docs --period 7d --compare                # change against the previous 7 days
aqs analytics stats docs --from 2026-10-01 --to 2026-10-28 --by country --limit 20
aqs analytics stats docs --filter country=DE --filter page!=/admin --by page --json
aqs analytics realtime docs --watch                           # visitors now; refreshes every 10 s
aqs analytics export docs --from 2026-10-01 --to 2026-10-07 --kind sessions --format ndjson -o sessions.ndjson
aqs analytics usage stats                                     # events this month, free allowance, cost
aqs analytics keys create docs backend                        # ingest key for the server-side events API, shown once
aqs analytics keys revoke docs backend --yes
```

`--filter` takes `<dimension>=<value>` (`*` globs), `<dimension>!=<value>` or
`<dimension>~<text>`; dimensions are those of the analytics API (`page`,
`source`, `country`, `device`, `utm_campaign`, `event`, …). Dates are in the
site's time zone. Filtered reports read raw events, which are kept for the
site's retention (30 to 365 days). An export returns at most 8 MB per call;
split longer ranges. Goals, funnels, segments and shared dashboards are
managed in the Dashboard or with the SDK (`client.analytics`).

## VPN

`aqs vpn` manages AQS Cloud VPN: private networks between your machines,
Boxes and code. Nothing can talk until a link says so. `<network>` is an id,
slug or name and may be left out when you have exactly one; `--org <id|slug>`
selects an organization's networks; every list takes `--json`.

AQS Cloud VPN is an invite-only beta (live since 2026-12-04); your account
must be invited before these commands can create a network. The `vpn` commands
are not in the published CLI release yet (v6.0.1 has none). Build the CLI from
source (`go build -o aqs .`) until the next release. `aqs vpn up` joins
Linux machines only, and the agent needs kernel WireGuard.

```bash
aqs vpn networks create office                        # a network; `aqs vpn networks` lists them
aqs vpn up office                                     # join this machine (installs the agent when missing; uses sudo)
aqs vpn keys create office --name ci --reusable --expires 24h --tag ci   # prints the key once, with the install command
aqs vpn links add office --from tag:ci --to db-1 --port tcp:5432 --until 2h   # validated first; issues in plain words
aqs vpn check office laptop db-1 --tcp --port 5432    # the answer, why, the route and the live path
```

`aqs vpn nodes <network>` shows every node with its live state (online,
paths, traffic, roles, tags); `nodes role <node> --router|--exit|--hop on|off`
asks to confirm and is recorded in `aqs vpn activity`. `links add` also
takes `--what node|internet|<cidr,...>`, `--localhost`, `--through <h1,h2>`,
`--path auto|direct|relay`, `--enable-roles` and `--dry-run`. Watch traffic
with `aqs vpn top|metrics|events <network>` (`events --follow` tails), and
this machine with `aqs vpn status|doctor|down`.

`keys create --kind sdk` prints the SDK snippet for `@aqs/vpn`; `--json`
adds `secret`, `installCommand` and `sdkSnippet`. Only `keys create` prints a
secret; lists show the `hfvk_…` prefix. `keys revoke` on a key that is already
revoked says so and changes nothing. When a link name matches more than one
link, `links rm|enable|disable` lists the matching link ids; pass one of them.
Removing, revoking and deleting ask to confirm; pass `--yes` when there is no
terminal. Run `aqs vpn help` for every command and flag.

## Windows build and deploy

Use PowerShell or Windows Terminal. Auth uses Windows Credential Manager when
available; local configuration and the downloaded inspector live under
`%USERPROFILE%\.aqs`.

`aqs build validate`, `aqs build explain`, and automatic build detection
use the Windows `aqs-builder.exe` offline inspector. It detects runtimes and
generates Linux Dockerfiles. `aqs deploy` and stack image builds require
Docker with Linux containers enabled (for example, Docker Desktop). The
regional Hubcell build server remains on Linux. Box SSH connections require
`ssh.exe` on PATH.

`aqs update` replaces the CLI executable on Windows. Reopen the command to
use the new version. Container terminal sessions support live window resizing.

```powershell
$env:AQS_API_URL = 'http://127.0.0.1:3000'
aqs whoami
```

## API compatibility

By default the CLI talks to:

```bash
https://api.aqscloud.online
```

Override it for local or staging environments:

```bash
AQS_API_URL=http://127.0.0.1:3000 aqs whoami
```

For CI, set `AQS_TOKEN` instead of storing a local session:

```bash
AQS_TOKEN=hf_... aqs deploy --project my-api --region eu-1 --yes
```

API errors include the backend trace ID when the dashboard returns one, for example:

```text
Authentication required (status 401, trace err_...)
```

Use that trace ID to find the matching backend log.

## TUI Controls (`aqs projects`)

- `↑/↓` or `j/k`: move
- `enter`: select/confirm
- `esc`: back
- `q`: quit from top-level
- Type text in filterable lists to search

Multi-tunnel selection:
- `space`: toggle tunnel
- `a`: toggle all
- `enter`: continue

## Versioning and updates

`aqs version` shows:
- version tag
- commit SHA
- build date
- OS/arch

`aqs update --check` checks latest release.

`aqs update` downloads the latest release for your OS/arch and replaces the local binary (Linux/macOS).

## Deploying Apps

`aqs deploy` works directly from your project directory. The CLI:

- creates or reuses `aqs.build.json`
- checks for the latest `aqs-builder` release before deploy unless `--builder-version` pins a specific version
- runs builder inspection for auto-detected stacks
- builds the Docker image locally on your machine
- pushes the image layer by layer to the regional registry; after a dropped connection it retries with backoff and resumes, sending only the layers the registry does not have yet, then checks the pushed digest matches the local image
- reports local build/upload failures back to the authenticated CLI deploy session endpoint
- waits for the deploy by default (printing deployment events as they happen and reconnecting if the network drops), or returns early with `--detach`

Common examples:

```bash
aqs deploy
aqs deploy advanced
aqs deploy --project new --region rw-kigali-1 --yes
aqs deploy --project my-api --dockerfile ./deploy/Dockerfile --yes
aqs deploy --config ./ops/aqs.build.json --builder-version v1.7.1 --yes
```

Important flags:

- `--project`: existing project id/name, or `new`
- `--region`: required for non-interactive new-project deploys
- `--yes`: required in non-interactive/scripted deploys after reviewing the diff
- `--config`: custom `aqs.build.json` path or project directory
- `--detach`: stop after upload and let AQS Cloud finish the deploy asynchronously
- `--dockerfile`: force Dockerfile mode for this run
- `--builder-version`: pin a specific `aqs-builder` release

Before deploy, the CLI shows a diff for:

- image source
- resources
- ports
- volumes
- runtime environment variables
- healthcheck
- bound-container replacement behavior

Non-interactive deploys should provide enough information up front:

```bash
aqs deploy --project my-api --region eu-1 --config ./aqs.build.json --yes
```

Use `--detach` when a script only needs to upload the image and let AQS Cloud finish deployment in the background.

`aqs deploy plan` (add `--json` for machine output) is a dry run: it never creates a project or rewrites `aqs.build.json`.

**Progress output.** In a terminal the upload shows a live bar with speed and ETA. When stdout is not a terminal, or `CI` is set, it prints a plain progress line every 10 seconds instead. `NO_COLOR` turns colours off.

**Build context.** Files matched by `.dockerignore` stay out of the image build. Add a `.aqsignore` (same syntax) for rules that should apply to AQS Cloud deploys only. Before building, the CLI warns about files over 50 MB, a build context over 500 MB, and folders like `node_modules/` or `.git/` that are not ignored.

**Concurrent deploys.** Only one deployment can run per container. If one is already running, the CLI says so, follows it, and exits with code 14 because your local changes were not deployed. Use `--force-new` to cancel it and deploy yours.

**Ctrl-C.** During the local build or upload, Ctrl-C marks the AQS Cloud session failed, so nothing is deployed. After the upload, the rollout belongs to AQS Cloud and keeps going; the CLI prints the `aqs deploy status|events|cancel <buildId>` commands to follow or stop it.

**Exit codes** (`aqs deploy` and `aqs stack up`):

| Code | Meaning |
| --- | --- |
| 0 | Deployed, plan printed, or `--detach` upload finished |
| 2 | Invalid usage or configuration |
| 3 | Not authenticated or not allowed |
| 5 | Other API error |
| 6 | Network timeout talking to AQS Cloud |
| 7 | Answered no at a confirmation prompt |
| 10 | Local docker build failed (nothing uploaded) |
| 11 | Image upload failed after retries (nothing deployed) |
| 12 | Deployment failed or was stopped on AQS Cloud |
| 13 | Outcome unknown: timed out or lost contact. Check `aqs deploy status <buildId>` |
| 14 | Another deployment is already active for this container |
| 130 | Interrupted (Ctrl-C) |

## Build Config Tooling

`aqs deploy` does not require any manual setup, but the build helpers are useful when you want to inspect or adjust the config explicitly.

```bash
aqs build init
aqs build validate
aqs build edit
aqs build explain
```

What they do:

- `aqs build init`: create or refresh `aqs.build.json`
- `aqs build validate`: resolve the effective build plan and verify Dockerfile/builder inputs
- `aqs build edit`: open `aqs.build.json` in `$EDITOR`
- `aqs build explain`: show what `aqs-builder` detected and why

Useful JSON output:

```bash
aqs build validate --json
aqs build explain --json
```

Those commands are meant for CI and for comparing the local build plan against what the dashboard will deploy.

## Debug and logs

Enable debug:

```bash
aqs --debug projects
# or
AQS_DEBUG=1 aqs projects
```

When debug mode is enabled:
- Non-TUI commands print debug lines to stderr.
- During TUI mode (`projects`), debug lines are written to:
  - `~/.aqs/logs/debug.log`

Debug output includes:
- HTTP method/URL
- masked Authorization token
- request/response payloads (secrets, tokens and secret environment values are masked)
- tunnel route selection details
- backend error/request trace IDs when the API returns them

Runtime logs:

```bash
aqs logs <containerIdOrName>
aqs logs <containerIdOrName> --follow
aqs stack logs api --follow
```

Remote command execution:

```bash
aqs ssh <containerIdOrName>
aqs ssh <containerIdOrName> -- ls -la /app
aqs exec <containerIdOrName> -- printenv
aqs exec <containerIdOrName> -- sh -lc "ls -la /app"
aqs stack exec api -- printenv
aqs stack ssh api
```

In an interactive `aqs ssh`, `stack ssh`, or database shell session, press `Ctrl+]` to detach and return to your local shell without sending `exit` to the remote shell.

## Stack Deploys

`aqs stack` reads a local Compose-style file, builds any `build:` services on the user machine, pushes them through the authenticated regional registry upload flow, and creates or updates each service as a normal AQS Cloud container.

Supported today:

- `image` and `build` services
- named volumes
- `environment` and `env_file`
- `ports`, `depends_on`, `healthcheck`, and `restart`
- `x-aqs` overrides for tier, resources, runtime, and volume size

Current behavior:

- build-backed services redeploy in place through the existing CLI deploy session path
- image-only services are recreated when their config changes
- bind mounts are ignored with warnings; use named volumes instead

Examples:

```bash
aqs stack plan --file docker-compose.yml
aqs stack up --project new --region eu-1 --yes
aqs stack status
aqs stack logs web --follow
aqs stack down --volumes --yes
```

## SSH tunnel behavior

For tunnel connections, the CLI now uses an AQS Cloud-managed known_hosts file to avoid interactive host-key failures:

- `UserKnownHostsFile=~/.aqs/known_hosts`
- `HostKeyAlias=aqs-<tunnelId>`
- `StrictHostKeyChecking=accept-new`
- `BatchMode=yes`

This prevents global `~/.ssh/known_hosts` conflicts and avoids prompt-based failures in TUI sessions.

## Tunnel service mode

```bash
aqs service
aqs service --port 5600
```

Endpoints:
- `GET /health`
- `POST /start`
- `POST /stop`
- `GET /status`

This is useful when a desktop app, editor extension, or local automation needs to manage AQS Cloud tunnels without controlling the interactive TUI.

## GitHub Pages docs

This repository includes a standalone docs page:

```text
index.html
```

It uses Tailwind through the CDN and can be shipped directly with GitHub Pages from the repository root.

## Build from source

Linux/macOS:

```bash
git clone https://github.com/aqs-cloud/aqs-cli.git
cd aqs-cli
go build -o aqs .
./aqs version
```

Windows (PowerShell, with Go installed):

```powershell
git clone https://github.com/aqs-cloud/aqs-cli.git
cd aqs-cli
go build -o aqs.exe .
.\aqs.exe version
```

## Release automation

GitHub Actions workflow builds and publishes release assets on tag push (`v*`):
- `aqs_linux_amd64.tar.gz`
- `aqs_linux_arm64.tar.gz`
- `aqs_darwin_amd64.tar.gz`
- `aqs_darwin_arm64.tar.gz`
- `aqs_windows_amd64.zip`
- `aqs_windows_arm64.zip`

Each release asset also has a `.sha256` checksum file.

## Storage paths

- Token: `~/.aqs/config.json`
- Keys: `~/.aqs/keys`
- Known hosts (AQS Cloud-managed): `~/.aqs/known_hosts`
- Debug logs: `~/.aqs/logs/debug.log`

## Development

```bash
go build ./...
go test ./...
```
