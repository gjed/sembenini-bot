# OrtoBot — TuoTempo Availability Checker for Dr. Sembenini

Telegram bot that polls the TuoTempo API every 5 minutes for appointment slots
at Clinica San Francesco (Verona) and notifies subscribers when new slots appear.

Same architecture as `cie-verona/`. Go binary, SQLite subscribers, Docker deploy.

Default search: Dr. Sembenini Paolo — Prima Visita Ortopedica Ginocchio.
Configurable via `searches.json` to add more doctors/activities.

---

## API Details

### Endpoint

```
GET https://app.tuotempo.com/api/v3/tt_afea_san_francesco/availabilities
```

**No authentication required.** Confirmed via raw curl — no cookies, no TOTP,
no headers needed. The `/api/v3/` availability endpoint is fully open.

### How the API Works

- A single request returns a **page** of next-available slots starting from
  `start_date`. The backend fans out internally (~11 sub-requests) across
  multiple date ranges.
- When `resourceid` is specified (filtering to one doctor), the API
  exhaustively searches all future dates. **One request per poll is sufficient.**
- Without `resourceid`, results span ~7 days and can be paged by advancing
  `start_date` past the last result's date.
- Response time: ~40ms when empty, ~16s when doing a broad search.
- No evidence of rate limiting. 288 requests/day (every 5 min) should be safe.

### Default Search Parameters

| Parameter | Value |
|---|---|
| `insuranceid` | `sc158b7e9c68780a` |
| `insurance_title` | `PRIVATO` |
| `insurance_tags` | `PRIVATO A PAGAMENTO` |
| `typologyid` | `sc158b7e91bb0865` |
| `typologyTitle` | `ORTOPEDIA` |
| `activityid` | `sc15fdb752e107fa` |
| `activityTitle` | `PRIMA VISITA ORTOPEDICA GINOCCHIO` |
| `areaid` | `sc158b7e91b639ab` |
| `resourceid` | `sc158d3bca8eba32` |
| `resourceName` | `SEMBENINI DR. PAOLO` |

### Fixed Parameters (same for all searches)

| Parameter | Value |
|---|---|
| `mergerType` | `BD` |
| `bypass_availabilities_fallback` | `false` |
| `distance` | `100` |
| `version` | `1.1` |
| `application` | `MOP` |
| `client` | `desktop` |
| `lang` | `it` |

### Dynamic Parameters

| Parameter | Value |
|---|---|
| `start_date` | Today's date as `DD/MM/YYYY`, URL-encoded |
| `init_start_date` | Same as `start_date` |

### Response Shape (when slots exist)

```json
{
  "result": "OK",
  "return": {
    "results": {
      "availabilities": [
        {
          "slotid": "6835496e954133aed173dbcfc6ebf5a4",
          "start_date": "27/03/2026",
          "startTime": "17:50",
          "endTime": "18:05",
          "resourceName": "COSTANZO DR. ALESSANDRO",
          "resourceid": "sc1640fd44d29122",
          "activityTitle": "PRIMA VISITA ORTOPEDICA GINOCCHIO",
          "activityPrice": "122.00",
          "areaTitle": "Clinica San Francesco - Verona",
          "address": "Via Santini, 8"
        }
      ],
      "unavailabilities": []
    }
  }
}
```

When empty: `availabilities: []` and `msg` contains an HTML "no availability" string.

### Anti-Scraping Note

The TuoTempo MOP bootstrap contains a TOTP config (8-digit, SHA-256, 30-min
rotation, key `GZ25L4ZBL5MORBT67KMQ63MEE3WE53IQSGZUUJV2CK5QIH6347YA====`).
Currently **not enforced** on the availability endpoint. If this changes in
the future, we'd need to generate the TOTP and pass it as a header/param.

---

## Architecture

```
ortobot/
├── .env.example
├── .gitignore
├── Dockerfile
├── docker-compose.yml
├── go.mod
├── main.go                       # daemon loop: poll + dedup + notify
├── searches.json                 # configurable search definitions
├── cmd/
│   └── sendtest/
│       ├── Dockerfile
│       └── main.go               # manual test notification sender
└── internal/
    ├── tuotempo/
    │   ├── client.go             # HTTP client, URL builder, JSON parsing
    │   └── client_test.go        # response parsing + URL building tests
    ├── bot/
    │   └── handler.go            # /subscribe, /unsubscribe, /status
    ├── config/
    │   └── config.go             # .env loader
    ├── store/
    │   ├── store.go              # SQLite: subscribers + seen_slots
    │   └── store_test.go
    └── telegram/
        ├── message.go            # HTML notification builder
        └── sender.go             # send / sendall
```

### Differences from cie-verona

| Aspect | cie-verona | ortobot |
|---|---|---|
| API | comune.verona.it/openpa/data/booking | app.tuotempo.com/api/v3 |
| Search config | `calendars.json` (UUID arrays grouped by office) | `searches.json` (TuoTempo param objects) |
| Concurrency | Fan-out per group × month (15 goroutines) | Fan-out per search config (1 goroutine each) |
| Deduplication | None (notifies every poll if slots exist) | `seen_slots` table keyed by `slotid` |
| Calendar info cache | In-memory map for calendar metadata | Not needed (all info in availability response) |
| Default poll interval | 15m | 5m |

---

## Package Details

### `internal/config`

Copy from cie-verona. Changes:

```go
type Config struct {
    TelegramToken string        // required, from TELEGRAM_TOKEN
    DBPath        string        // default "data/subscribers.db"
    PollInterval  time.Duration // default 5m
    SearchesFile  string        // default "searches.json"
}
```

Default `PollInterval` changes from 15m to 5m. `CalendarsFile` becomes
`SearchesFile`.

### `internal/tuotempo`

New package. Replaces `internal/booking`.

```go
// SearchConfig defines one availability search to perform.
type SearchConfig struct {
    Label          string `json:"label"`
    InsuranceID    string `json:"insurance_id"`
    InsuranceTitle string `json:"insurance_title"`
    InsuranceTags  string `json:"insurance_tags"`
    TypologyID     string `json:"typology_id"`
    TypologyTitle  string `json:"typology_title"`
    ActivityID     string `json:"activity_id"`
    ActivityTitle  string `json:"activity_title"`
    AreaID         string `json:"area_id"`
    ResourceID     string `json:"resource_id"`
    ResourceName   string `json:"resource_name"`
}

// Slot is a single available appointment slot.
type Slot struct {
    SlotID        string
    SearchLabel   string // from SearchConfig.Label
    Date          string // "DD/MM/YYYY"
    DayOfWeek     string // "Lunedì", "Venerdì", etc.
    StartTime     string // "HH:MM"
    EndTime       string // "HH:MM"
    ResourceName  string
    ActivityTitle string
    Price         string // "122.00"
    AreaTitle     string
    Address       string
}

// LoadSearchConfigs reads searches.json and validates it.
func LoadSearchConfigs(path string) ([]SearchConfig, error)

// CheckAvailability queries the TuoTempo API for one SearchConfig
// and returns any available slots.
func CheckAvailability(ctx context.Context, sc SearchConfig) ([]Slot, error)

// CheckAll fans out CheckAvailability for all configs concurrently.
// Returns all found slots and any non-fatal errors.
func CheckAll(ctx context.Context, configs []SearchConfig) ([]Slot, []string)
```

`CheckAvailability` builds the URL with today's date, performs a GET with a
10-second timeout, parses the JSON, and maps each availability entry to a `Slot`.
The `SearchLabel` field is stamped from the config so notifications can group
by search.

### `internal/store`

Extended from cie-verona. Adds `seen_slots` table alongside `subscribers`.

```sql
CREATE TABLE IF NOT EXISTS subscribers (
    chat_id       INTEGER PRIMARY KEY,
    subscribed_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS seen_slots (
    slot_id      TEXT PRIMARY KEY,
    search_label TEXT NOT NULL,
    first_seen   DATETIME DEFAULT CURRENT_TIMESTAMP
);
```

New methods:

```go
// FilterNewSlots returns only slots whose slotid is not in seen_slots,
// and inserts the new ones.
func (s *Store) FilterNewSlots(slots []tuotempo.Slot) ([]tuotempo.Slot, error)

// CleanupOldSlots deletes entries older than the given duration.
func (s *Store) CleanupOldSlots(olderThan time.Duration) error
```

`FilterNewSlots` is a single transaction: SELECT existing IDs → filter →
INSERT new ones. This avoids race conditions and keeps the dedup atomic.

Cleanup runs at the start of each poll cycle. 7-day retention.

### `internal/bot`

Verbatim copy from cie-verona. Only import path changes.

Handles `/subscribe`, `/unsubscribe`, `/status`. Same messages.

### `internal/telegram`

`sender.go` — verbatim copy.

`message.go` — adapted format:

```
🏥 OrtoBot — nuovi slot disponibili!

Sembenini - Prima Visita Ginocchio:
  • Ven 27/03/2026 17:50-18:05 — EUR 122.00
  • Lun 30/03/2026 08:50-09:10 — EUR 152.00

Verifica: 26/03/2026 15:04

Prenota: https://app.tuotempo.com/mop/index.php?dbName=tt_afea_san_francesco
```

Grouped by `SearchLabel`. Each slot shows abbreviated day of week, date, time
range, and price. Booking link goes to the TuoTempo MOP page.

### `main.go`

Same structure as cie-verona:

```go
func main() {
    // Load config, searches, open store, init bot, start listener
    // Ticker loop → run() every PollInterval
    // Graceful shutdown on SIGINT/SIGTERM
}

func run(...) {
    // 1. Cleanup stale seen_slots (> 7 days)
    // 2. CheckAll(ctx, searchConfigs)  →  slots, errs
    // 3. FilterNewSlots(slots)  →  newSlots
    // 4. If no new slots: log and return
    // 5. Build message, send to all subscribers
}
```

---

## searches.json

```json
[
  {
    "label": "Sembenini - Prima Visita Ginocchio",
    "insurance_id": "sc158b7e9c68780a",
    "insurance_title": "PRIVATO",
    "insurance_tags": "PRIVATO A PAGAMENTO",
    "typology_id": "sc158b7e91bb0865",
    "typology_title": "ORTOPEDIA",
    "activity_id": "sc15fdb752e107fa",
    "activity_title": "PRIMA VISITA ORTOPEDICA GINOCCHIO",
    "area_id": "sc158b7e91b639ab",
    "resource_id": "sc158d3bca8eba32",
    "resource_name": "SEMBENINI DR. PAOLO"
  }
]
```

To add another search, add another object. All fields are required.
To search any doctor for a given activity, omit `resource_id` and `resource_name`
(the client sends them as empty strings, which the API treats as "any resource").

---

## Implementation Plan

### Phase 1: Scaffold & Config

1. Create `ortobot/` directory under `gjed/`
2. `go mod init github.com/gjed/ortobot`
3. Add dependencies: `telegram-bot-api/v5`, `modernc.org/sqlite`
4. Copy `internal/config/config.go` from cie-verona
   - Replace `CalendarsFile` with `SearchesFile` (default `searches.json`)
   - Change default `PollInterval` to `5m`
5. Create `.env.example`:
   ```
   TELEGRAM_TOKEN=123456789:AAxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
   # POLL_INTERVAL=5m
   ```
6. Create `.gitignore` (copy from cie-verona, adapt binary name)

### Phase 2: TuoTempo Client

1. Create `internal/tuotempo/client.go`:
   - `SearchConfig` struct + JSON loader with validation
   - `Slot` struct
   - `CheckAvailability(ctx, SearchConfig) ([]Slot, error)`:
     URL builder with today's date + all fixed params, GET, parse, map
   - `CheckAll(ctx, []SearchConfig) ([]Slot, []string)`:
     fan-out goroutines, collect results
   - HTTP client with 30-second timeout (the API can take 16s on broad searches)
2. Create `internal/tuotempo/client_test.go`:
   - Test JSON parsing: empty response, populated response, malformed JSON
   - Test URL building: verify all params present, date formatting
   - Test error handling: HTTP 500, timeout
   - Test LoadSearchConfigs: valid, missing file, empty array, missing fields

### Phase 3: Store (Extended)

1. Copy `internal/store/store.go` from cie-verona
2. Add `seen_slots` table to migration
3. Add `FilterNewSlots([]Slot) ([]Slot, error)` method
4. Add `CleanupOldSlots(time.Duration) error` method
5. Update `internal/store/store_test.go`:
   - Copy existing subscriber tests
   - Add: FilterNewSlots with all-new, some-seen, all-seen slots
   - Add: CleanupOldSlots removes old entries, keeps recent ones
   - Add: FilterNewSlots idempotency (same slot twice returns it only once)

### Phase 4: Telegram

1. Copy `internal/telegram/sender.go` verbatim (change import path)
2. Create `internal/telegram/message.go`:
   - `BuildMessage(slots []tuotempo.Slot, errs []string) string`
   - Header: `🏥 OrtoBot — nuovi slot disponibili!`
   - Group slots by `SearchLabel`
   - Each slot: `• Ven 27/03/2026 17:50-18:05 — EUR 122.00`
   - Timestamp of check
   - Booking link
   - Errors section if any

### Phase 5: Bot Commands

1. Copy `internal/bot/handler.go` from cie-verona (change import path only)

### Phase 6: Main Daemon

1. Create `main.go`:
   - `LoadDotEnv`, `Load` config
   - `LoadSearchConfigs`
   - `store.Open`
   - `telegram.NewBot`, `bot.StartListener`
   - Immediate `run()`, then `time.NewTicker` loop
   - Graceful shutdown
2. `run()`:
   - `store.CleanupOldSlots(7 * 24 * time.Hour)`
   - `tuotempo.CheckAll(ctx, searches)`
   - `store.FilterNewSlots(slots)`
   - If new slots: `telegram.BuildMessage` + `telegram.SendAll`
3. Create `searches.json` with the default Sembenini search

### Phase 7: Docker & Tools

1. `Dockerfile` — multi-stage, scratch final (copy `searches.json` too)
2. `docker-compose.yml` — main service + sendtest tool profile
3. `cmd/sendtest/main.go` — loads config + store, builds a fake slot, sends
   to all subscribers

### Phase 8: Verify

1. `go vet ./...`, `go test ./...`
2. Manual test: run binary, confirm it logs "No new slots" for Sembenini
3. Test sendtest: verify Telegram message arrives
4. `docker compose build && docker compose up -d`

---

## Dependencies

Same as cie-verona — no new dependencies:
- `github.com/go-telegram-bot-api/telegram-bot-api/v5`
- `modernc.org/sqlite`

---

## File Reuse Summary

| File | Action |
|---|---|
| `internal/config/config.go` | Copy from cie-verona, minor edits |
| `internal/store/store.go` | Copy from cie-verona, add `seen_slots` table + 2 methods |
| `internal/store/store_test.go` | Copy from cie-verona, add dedup tests |
| `internal/bot/handler.go` | Copy verbatim (import path change only) |
| `internal/telegram/sender.go` | Copy verbatim (import path change only) |
| `internal/telegram/message.go` | New (adapted format) |
| `internal/tuotempo/client.go` | New |
| `internal/tuotempo/client_test.go` | New |
| `main.go` | New (modeled on cie-verona) |
| `Dockerfile` | Copy from cie-verona, adapt binary + json names |
| `docker-compose.yml` | Copy from cie-verona, adapt service name |
| `cmd/sendtest/main.go` | New (modeled on cie-verona) |
