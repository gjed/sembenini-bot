# sembenini-bot

Polls the TuoTempo API every 5 minutes for available **Prima Visita Ortopedica
Ginocchio** appointments at **Clinica San Francesco (Verona)**, filtered to
**Dr. Sembenini Paolo** by default.

When a new slot appears, a Telegram message is sent to all subscribers. Users
subscribe with `/subscribe` directly in the bot chat. Slots are deduplicated
across polls so each slot is notified exactly once.

## Configuration

Copy `.env.example` to `.env` and fill in your token.

```sh
cp .env.example .env
$EDITOR .env
```

| Variable         | Required | Default               | Description                                         |
|------------------|----------|-----------------------|-----------------------------------------------------|
| `TELEGRAM_TOKEN` | yes      | –                     | Bot token from @BotFather                           |
| `POLL_INTERVAL`  | no       | `5m`                  | How often to check. Go duration syntax: `5m`, `15m` |
| `DB_PATH`        | no       | `data/subscribers.db` | Path to SQLite subscriber database                  |
| `SEARCHES_FILE`  | no       | `searches.json`       | Path to search config file                          |

## Docker

```sh
cp .env.example .env
$EDITOR .env
docker compose up -d
```

The container runs as a daemon and restarts automatically. Logs:

```sh
docker compose logs -f
```

## Run without Docker

```sh
go build -o sembenini-bot .
./sembenini-bot
```

Handles `SIGINT`/`SIGTERM` cleanly.

## Bot commands

| Command        | Description                              |
|----------------|------------------------------------------|
| `/subscribe`   | Start receiving slot notifications       |
| `/unsubscribe` | Stop receiving notifications             |
| `/status`      | Check whether you are currently subscribed |

## Adding searches

Edit `searches.json` to add more doctors or activities. Each entry requires:

```json
{
  "label": "Human-readable name shown in notifications",
  "insurance_id": "...",
  "insurance_title": "PRIVATO",
  "insurance_tags": "PRIVATO A PAGAMENTO",
  "typology_id": "...",
  "typology_title": "ORTOPEDIA",
  "activity_id": "...",
  "activity_title": "...",
  "area_id": "...",
  "resource_id": "...",
  "resource_name": "..."
}
```

Leave `resource_id` and `resource_name` as empty strings to search any doctor
for the given activity.

## Test notification

Send a fake notification to all current subscribers without waiting for a real slot:

```sh
go run ./cmd/sendtest/
```

Or via Docker:

```sh
docker compose --profile tools run --rm sendtest
```

## Booking link

<https://app.tuotempo.com/mop/index.php?dbName=tt_afea_san_francesco>
