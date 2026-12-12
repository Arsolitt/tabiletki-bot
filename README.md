# tabiletki_bot

A Telegram bot that reminds people to take their medication. Every user manages only their own
medications in a private 1:1 chat; the interface is in Russian, the code and the repository are in
English.

## What the bot does

A user adds a medication with its intake times, the days it applies to and an optional course start
and end date. Custom lead times can be attached to a medication; otherwise the user's default lead
applies. The bot then sends a reminder ahead of every intake — one message per intake time and lead
pair, listing every medication with that time and lead — and records what the user did with it.
Medications can be paused, resumed, cancelled into an archive and restored from it. The history
shows the last seven days and an adherence percentage per medication. A full reset erases the
profile, all medications and the history after a confirmation button.

Reminders are grouped and interactive: each medication has its own confirm row, early reminders
also offer "Skip", final reminders add "Take all" and "Snooze" (10 minutes, 30 minutes or one hour),
and unanswered intakes become missed after the repeat ladder ends. After downtime, unsent reminders
up to twelve hours late are delivered with an overdue label. Times are always shown in the user's
chosen IANA time zone, picked from a city search at onboarding and changeable later.

The bot is written in Go, talks to the Telegram Bot API by long polling and keeps its state in a
single SQLite file. An in-process scheduler materializes and delivers reminders, so the bot needs no
external queue or database server.

## Running locally

You need Go 1.27 and a Telegram bot token. Create a test bot with [@BotFather](https://t.me/BotFather)
and use its token — never the token of a bot that is serving real users from somewhere else.

```bash
cp .env.example .env
$EDITOR .env
make run
```

`.env` is read by the bot and is git-ignored; it is for local development only. In production the
same settings come from the process environment.

Do not run two pollers with the same token at the same time. Telegram delivers each update to one
`getUpdates` call only, so a second process — a local `make run` next to the deployed bot, or two
replicas — steals updates from the first one and both behave unpredictably. Stop the first process
before starting another, and keep the deployment at a single replica.

## Environment variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `BOT_TOKEN` | required, no default | Telegram bot token |
| `TELEGRAM_API_URL` | empty — the public Bot API | Base URL of the Bot API, for a local or test server |
| `DB_PATH` | `/data/tabiletki-bot.db` | SQLite database file |
| `BACKUP_DIR` | `/data/backups` | Directory for the daily database snapshots |
| `HTTP_ADDR` | `:8080` | Listen address of the health server |
| `LOG_LEVEL` | `info` | One of `debug`, `info`, `warn`, `error` |
| `SCHEDULER_TICK` | `30s` | Interval of the scheduler loop |
| `BACKUP_KEEP` | `3` | Number of snapshots kept in `BACKUP_DIR` |

## Make targets

```bash
make build   # static binary at .build/tabiletki_bot
make test    # go test -race ./...
make lint    # golangci-lint run ./...
make fmt     # gofmt -w .
make run     # go run ./cmd/tabiletki_bot
```

## Container

The image is a multi-stage build on distroless: a static binary copied into
`gcr.io/distroless/static-debian12:nonroot`, pinned by digest. It runs as uid and gid `65532` and
exposes the health server on port `8080`.

```bash
docker build -t tabiletki-bot:local .
mkdir -p ./data
sudo chown 65532:65532 ./data
docker run -d --name tabiletki-bot \
  -p 8080:8080 \
  -v "$PWD/data:/data" \
  -e BOT_TOKEN=000000000:replace-with-a-test-bot-token \
  tabiletki-bot:local
```

The data directory must be writable by uid `65532`; the image itself contains no writable path. The
container has no shell, so inspect it through `docker logs tabiletki-bot` and the health endpoints.

Published images live in `ghcr.io/arsolitt/tabiletki-bot`. Pushes to `main` produce `sha-<commit>`
and `latest`; `vX.Y.Z` tags produce the version.

## Data and privacy

Everything the bot knows lives under `/data`, in one SQLite database in WAL mode:
`/data/tabiletki-bot.db`. It holds the Telegram chat id, the chosen time zone and default lead, the
medications with their schedules, the recorded intakes, and any dialog state that an unfinished
setup left behind. Nothing is shared with third parties, and there is no history export or
off-site copy.

Once a day the bot writes a snapshot of the database into `/data/backups`, keeping the three most
recent copies (`BACKUP_KEEP`). Snapshots stay on the same volume as the database, so they protect
against a bad migration or an accidental delete, not against losing the volume.

`/reset` deletes the profile, medications and history after a confirmation button. `/privacy`
restates all of the above in the chat.

## Health endpoints

The health server listens on `HTTP_ADDR` and answers `GET` only:

| Endpoint | Checks | Used as |
| --- | --- | --- |
| `/healthz` | The database answers a ping, and the scheduler ticked recently | Liveness probe |
| `/readyz` | The same, plus the update poller being ready | Readiness probe |

Both answer `200` with `{"status":"ok"}`; an unhealthy check answers `503` with
`{"status":"unavailable","reason":"…"}` where the reason is `db`, `tick` or `poller`. The liveness
check includes tick freshness on purpose: a stalled scheduler fails it, the kubelet restarts the
process, and startup picks up the overdue delivery rule.

## Deployment

The bot is deployed by Flux from the owner's `gitops` repository: the application lives there under
`apps/tabiletki-bot/` with a Deployment, a PVC, a sops-encrypted Secret, and a Cilium network
policy, and is reconciled from `clusters/homelab/apps/`. The Deployment runs one replica with a
`Recreate` strategy — one poller per token and one writer per volume — pins the image by its
`sha-` tag, and probes `/healthz` and `/readyz` on the container port `http`. Secrets are decrypted
in-cluster from `sops-age`; the bot token is not kept in this repository.

## License

MIT. See [LICENSE](LICENSE).
