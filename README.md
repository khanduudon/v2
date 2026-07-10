# logs2cookies-bot

Telegram bot written in **Go (MTProto / gogram)** that turns stealer-log archives into clean Netscape cookie dumps.

Send a `.zip` / `.rar` / `.7z` (or a direct URL) → pick domains or a **builtin pack** → get per-victim cookie files back as a zip.

Also ships an **offline CLI** (`extract`) that needs no Telegram credentials.

---

## What's new in v2

- **Access control** — optional `ALLOWED_USER_IDS` / `ADMIN_USER_IDS` allowlist so the bot doesn't hand cookies to anyone who finds it. Unrestricted by default (back-compat).
- **Auto password harvesting** — before prompting, tries the caption candidate → tokens pulled from the archive filename → an optional `PASSWORD_WORDLIST` file. `/passwords` shows what was auto-tried this session.
- **Cookie-name presets** — `/preset save gaming steam epicgames --names steamLoginSecure,tdid` gives user presets the same domain-**and**-cookie-name filtering power as builtin packs.
- **Preset persistence** — set `PRESETS_PATH=presets.json` on a VPS to survive restarts (atomic temp+rename write). Presets stay in-memory by default (GHA-safe).
- **11 new builtin packs** — roblox, twitch, x/twitter, tiktok, microsoft, amazon, reddit, instagram, binance, ea, battlenet (20 total now).
- **Admin `/stats`** — active sessions + extract queue depth (only for `ADMIN_USER_IDS`).

Every existing v1 command / caption / CLI flag still works unchanged.

---

## Features

| Area | Details |
|---|---|
| **Ingest** | Telegram uploads up to **~2 GB** (MTProto), URL downloads up to **5 GB** (parallel range GET) |
| **Formats** | Netscape `.txt`, JSON cookie dumps, **Chrome/Edge SQLite** `Cookies`, **Firefox** `moz_cookies` |
| **Archives** | Zip + RAR (+ 7z via `7zz`/`7z` fallback), nested archives (depth 4), encrypted archives |
| **Multi-part** | Any part accepted (order ignored): `.partN.rar`, `.r00`, `.partN.zip`, `.z01`, `.001`, `.7z.001`… → `/done` |
| **Incomplete sets** | Best-effort extract when parts are missing; optional **7-Zip** fallback for mid-volume recovery |
| **Captions** | `filter:netflix` = domain filter; `Password @HUNTER_CLOUDS` = password **candidate** only (never forced as filter) |
| **Passwords** | Try open without password → if encrypted, auto-try caption → archive-filename tokens → optional `PASSWORD_WORDLIST` → then **ask user** (session kept alive) |
| **Quality** | Drops expired + empty/`deleted` values by default; normalizes Chrome WebKit timestamps to Unix |
| **Matching** | Subdomain-aware for `filter:cursor.com`; loose substring for bare tokens like `steam` |
| **Builtin packs** | One-tap: cursor · github · discord · steam · netflix · google · epic · riot · paypal · spotify · roblox · twitch · x/twitter · tiktok · microsoft · amazon · reddit · instagram · binance · ea · battlenet |
| **User presets** | `/preset save gaming steam epicgames --names steamLoginSecure,tdid` — domains **+** cookie-name allowlist, same filtering power as builtin packs; persists across restarts if `PRESETS_PATH` is set, otherwise in-memory for process lifetime |
| **Packing** | Extract-all / top-50 → **one combined zip**; ≤8 targets → per-domain zips |
| **Auto password try** | Caption candidate → archive-filename tokens → optional `PASSWORD_WORDLIST` — tried in order before prompting; `/passwords` shows what was attempted |
| **Access control** | Optional `ALLOWED_USER_IDS` / `ADMIN_USER_IDS` allowlist — unrestricted by default; `/stats` (admin) shows active sessions + queue depth |
| **UI** | HTML progress cards (`<pre>` bars) — long pack names with `_` / `!` / `@` no longer break Telegram layout |
| **Ops** | Disk spool (not RAM), extract queue (2), heartbeats, session janitor (30 min), `.env` loading |

---

## Requirements

- **Go 1.25+** (toolchain auto-download ok with `GOTOOLCHAIN=auto`)
- Telegram app credentials: [my.telegram.org/apps](https://my.telegram.org/apps)
- Bot token: [@BotFather](https://t.me/BotFather)
- Optional: `7zz` / `7z` / `7za` on `PATH` for stronger multi-volume recovery

### Dependencies (via `go.mod`)

- `github.com/amarnathcjd/gogram` — MTProto bot client
- `github.com/nwaples/rardecode/v2` — RAR
- `github.com/yeka/zip` — passworded ZIP (pulls in `golang.org/x/crypto/pbkdf2`)
- `modernc.org/sqlite` — Chrome/Firefox cookie DBs (pure Go)

---

## Quick start (Telegram bot)

```bash
cd logs2cookies-bot
cp .env.example .env
# edit .env:
#   TELEGRAM_API_ID=...
#   TELEGRAM_API_HASH=...
#   TELEGRAM_BOT_TOKEN=...

go mod tidy
go run .
# or:
go build -ldflags="-s -w" -o logs2cookies .
./logs2cookies
```

Env vars can also be exported instead of `.env`. Aliases: `APP_ID`, `APP_HASH`, `BOT_TOKEN`.

See **[DEPLOY.md](./DEPLOY.md)** for GitHub Actions hosting (Windows runner, up to 6h).

---

## Telegram usage

### Basic

1. DM the bot → `/start`
2. Send a `.zip` / `.rar` / `.7z` as a **document**
3. After extract, choose:
   - **extract all** / **top 50** → one combined zip
   - a **builtin pack** (shows live hit counts)
   - **browse domains** → paginated multi-select
   - type domains freehand: `netflix paypal steam`
4. Receive per-victim Netscape `.txt` files inside a zip

### Captions

| Caption | Effect |
|---|---|
| `filter:netflix` | Pre-filter domains during extract |
| `filter:cursor.com` | Subdomain-aware domain filter |
| `steam` | Short domain-like token only (not free prose) |
| `✅ Password @HUNTER_CLOUDS` | **Not** a filter — stored as password *candidate* |
| `password: secret` / `pass: x` / `pw=x` | Same — password candidate |

Password captions are applied **only after** the archive reports encryption. The bot auto-tries the caption candidate, then tokens pulled from the archive filename (stealer packs often bake the channel/pack name into the archive name), then any `PASSWORD_WORDLIST` entries — in that order, deduped. If all candidates fail, the bot asks you and **keeps the session** so you can retry. Use `/passwords` to see what was auto-tried.

### Multi-part archives

1. Send **any** part first (part2 alone is fine)
2. Send remaining parts (any order, any common naming)
3. `/done` when ready — incomplete sets still extract best-effort
4. `/cancel` aborts and cleans temp files

Accepted names include:

- `logs.part1.rar` … `logs.part99.rar`, `logs.r00`, `logs.rar.002`
- `logs.part2.zip`, `logs.z01`, `logs.zip.001`
- `logs.001`, `dump.7z.001`
- While a multi-part session is open: **any document** is accepted as another part

### Commands

| Command | Action |
|---|---|
| `/start` `/help` | Help text |
| `/done` | Finish multi-part upload and extract |
| `/cancel` | Abort session, delete job temp files |
| `/preset` | List saved presets |
| `/preset save NAME d1 d2… [--names c1,c2]` | Save domain (+ optional cookie-name) preset |
| `/preset delete NAME` | Delete preset |
| `/passwords` | Show password candidates auto-tried this session |
| `/stats` | Active sessions + queue depth (admin only, if `ADMIN_USER_IDS` set) |

---

## Progress UI

Status updates use **HTML** (not Markdown) so pack filenames with `_` do not italicize/break the bar:

```
[1/3] ⬇️ downloading
📦 @UP_DAISY…5913_ON_CHANNEL.rar
████████░░░░░░  45.9%
1.77GB     / 3.85GB
12.50MB/s  · ETA 2m50s
```

Steps: **`[1/3]` download** → **`[2/3]` extract** → **`[3/3]` pack**.

---

## Offline CLI

No Telegram env required.

```bash
# list builtin packs
./logs2cookies presets
# or: ./logs2cookies extract --list-presets

# extract with a pack
./logs2cookies extract ./logs.zip -p cursor -o ./hits

# domains + cookie names
./logs2cookies extract ./logs.rar -d github.com -n user_session,logged_in

# multi-pack, keep expired/empty if you want
./logs2cookies extract ./logs.zip -p github,discord,roblox --keep-expired --keep-empty

# one zip per domain
./logs2cookies extract ./logs.zip -d netflix.com,steamcommunity.com --split

# passworded archive
./logs2cookies extract ./secret.zip -p steam -pw hunter2

# parallel URL download helper
./logs2cookies download https://example.com/file.zip 20 0
```

### CLI flags

| Flag | Description |
|---|---|
| `-p, --preset` | Builtin pack(s), comma-separated |
| `-d, --domains` | Domain filter (subdomain-aware) |
| `-n, --names` | Cookie name allowlist |
| `-o, --out` | Output directory (default `./out`) |
| `-pw, --password` | Archive password |
| `--keep-expired` | Keep expired cookies |
| `--keep-empty` | Keep empty/deleted values |
| `--split` | One zip per domain |
| `--list-presets` | Print packs and exit |

CLI writes: `cookies.zip`, `cookies.txt`, `cookies.json`, `manifest.json`, `summary.txt`.

---

## Builtin packs

| Pack | Domains (sample) | Cookie names (sample) |
|---|---|---|
| `cursor` | cursor.com, cursor.sh | WorkosCursorSessionToken, session |
| `github` | github.com | user_session, logged_in, _gh_sess |
| `discord` | discord.com, discordapp.com | __dcfduid, __sdcfduid |
| `steam` | steamcommunity.com, steampowered.com | steamLoginSecure, sessionid |
| `netflix` | netflix.com | NetflixId, SecureNetflixId |
| `google` | google.com, youtube.com, gmail.com | SID, HSID, __Secure-1PSID… |
| `epic` | epicgames.com, unrealengine.com | EPIC_SSO… |
| `riot` | riotgames.com, leagueoflegends.com | tdid, ssid… |
| `paypal` | paypal.com | cookie_check… |
| `spotify` | spotify.com | sp_dc, sp_key |
| `roblox` | roblox.com | .ROBLOSECURITY, RBXSource |
| `twitch` | twitch.tv | auth-token, persistent, twilight-user |
| `x` | x.com, twitter.com | auth_token, ct0, twid |
| `tiktok` | tiktok.com | sessionid, sid_tt, uid_tt |
| `microsoft` | microsoft.com, live.com, outlook.com | MSPAuth, MSPProf, RPSSecAuth |
| `amazon` | amazon.com | at-main, sess-at-main, x-main |
| `reddit` | reddit.com | reddit_session, token_v2 |
| `instagram` | instagram.com | sessionid, csrftoken, ds_user_id |
| `binance` | binance.com | p20t, logined, bnc-uuid |
| `ea` | ea.com, origin.com | remid, sid, EAConnectLoginCheck |
| `battlenet` | battle.net | BA-tassadar, USR |

---

## Environment

| Variable | Required | Notes |
|---|---|---|
| `TELEGRAM_API_ID` / `APP_ID` | bot | Numeric app id |
| `TELEGRAM_API_HASH` / `APP_HASH` | bot | App hash |
| `TELEGRAM_BOT_TOKEN` / `BOT_TOKEN` | bot | BotFather token |
| `WORK_ROOT` | no | Temp/job root (default `work/`) |
| `ALLOWED_USER_IDS` | no | Comma/space-separated user IDs allowed to use the bot (default: everyone) |
| `ADMIN_USER_IDS` | no | Subset of users who can run `/stats`; implicitly allowed even if omitted from `ALLOWED_USER_IDS` |
| `PRESETS_PATH` | no | File to persist user `/preset` data across restarts (default: in-memory only) |
| `PASSWORD_WORDLIST` | no | Newline-separated password candidates to auto-try before prompting |

`.env` is loaded automatically from the working directory (does not override existing env). **Never commit `.env`.**

---

## Limits

| Limit | Value |
|---|---|
| Telegram upload (MTProto) | ~2 GB |
| URL download | 5 GB |
| Single inner file | 50 MB |
| Nested archive depth | 4 |
| Concurrent heavy extracts | 2 (queue + heartbeat) |
| Session TTL | 30 minutes |
| Work dir janitor | 30 minutes |

---

## Project layout

```
logs2cookies-bot/
├── main.go                 # entry, Netscape/JSON parsers, caption meta
├── session.go              # job state machine, packing, handlers
├── archive.go              # zip/rar walk, nest, soft password errors
├── spool.go                # disk-backed cookie stream + zip filter
├── sqlite_cookies.go       # Chrome + Firefox DB parsers
├── quality.go              # expiry / empty / subdomain match
├── builtin_presets.go      # one-tap packs
├── presets.go              # per-user saved presets
├── multipart.go            # zip multi-part join, 7z fallback, upload accept
├── rar_volume.go           # RAR multi-volume resolve (any part index)
├── status.go               # HTML progress cards (download/extract/pack)
├── ui.go                   # friendly errors, progress dots
├── botapi.go               # gogram wrappers, .env load
├── download.go             # parallel URL fetch
├── cli_extract.go          # offline extract command
├── access.go               # ALLOWED_USER_IDS / ADMIN_USER_IDS gate, /stats
├── password_candidates.go  # caption → filename → wordlist auto-try loop
├── *_test.go               # unit tests (incl. -race concurrency tests)
├── .env.example
├── .github/workflows/      # CI + optional bot runner
├── DEPLOY.md
└── README.md
```

---

## Tests & build

```bash
go test -count=1 ./...
go test -race ./...
go vet ./...
gofmt -l .
go build -ldflags="-s -w" -o logs2cookies .
```

CI (see `.github/workflows/ci.yml`) runs: `go mod verify` · tidy · `gofmt` · `go vet` · `go test -race` · `go build`.

---

## Troubleshooting

| Symptom | Fix |
|---|---|
| Progress bar “overlaps” / broken italics | Fixed: status uses HTML; restart bot on latest build |
| `filter=✅ Password @…` zero cookies | Fixed: password captions are not domain filters |
| `wrong password` then can't reply | Fixed: session stays in await-password; reply with real key |
| Only part2 fails | Fixed: any part accepted; `/done` best-effort |
| Encrypted mid-volume RAR | Install `7zz`/`7z` on PATH |
| `missing env: TELEGRAM_API_HASH` | Set in `.env` or export before run |
| `🚫 not authorized to use this bot` | `ALLOWED_USER_IDS` is set and your Telegram user id isn't in it — add it, or unset the var |
| Long stall on encrypted archive | Large `PASSWORD_WORDLIST` + big archive = N × extract time; keep the list short or unset the env |
| `/preset save` data lost on restart | Set `PRESETS_PATH=/path/to/presets.json` on the host so writes persist |

---

## Security notes

- Treat bot tokens and API hashes as secrets (`.env` gitignored). If you accidentally leak a token, revoke it via [@BotFather](https://t.me/BotFather) `/revoke` and rotate the app hash at [my.telegram.org/apps](https://my.telegram.org/apps).
- **Access control**: set `ALLOWED_USER_IDS` on any public-facing deployment — without it, anyone who finds the bot can process archives with it.
- Job directories under `WORK_ROOT` hold raw stealer data — disk is ephemeral on GHA; wipe on VPS as needed.
- `PASSWORD_WORDLIST` is read from disk at first use and cached in RAM — mount it read-only if you keep pack passwords in one.
- `PRESETS_PATH` is written `0600` (owner read/write only) via atomic temp+rename.
- Bot processes user-supplied archives; run only for trusted operators.

---

## License / use

Operator tooling for processing archives you are authorized to handle. You are responsible for compliance with applicable law and platform terms.
