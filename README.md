# PriceGuesser

Daily Krónan price guessing game built with:

- Go backend
- `templ` server-rendered views
- HTMX partial updates
- Gorm with PostgreSQL
- Vanilla CSS

## Requirements

- Go 1.26+
- PostgreSQL
- A Krónan public API access token for automatic sync

## Environment

The app reads configuration from a local `.env` file automatically on startup. Example:

```bash
DATABASE_URL="postgres://postgres:postgres@localhost:5432/price_guesser?sslmode=disable"
KRONAN_API_TOKEN="your-kronan-access-token"
```

`KRONAN_API_TOKEN` is optional for local testing. If it is missing, automatic imports are disabled and you can create daily games manually at `/admin`.

Optional settings:

```bash
APP_ADDR=":3000"
KRONAN_API_BASE_URL="https://api.kronan.is"
KRONAN_API_TIMEOUT="15s"
GAME_TIMEZONE="Atlantic/Reykjavik"
GAME_SYNC_SCHEDULE="5 0 * * *"
SESSION_COOKIE_NAME="price_guesser_session"
SESSION_COOKIE_SECURE="false"
DAILY_PRODUCT_COUNT="3"
```

Already-exported shell variables still win over `.env` values.

## Run

Install dependencies, generate the `templ` files, and start the app:

```bash
go mod tidy
go run github.com/a-h/templ/cmd/templ@v0.3.1001 generate
go run ./cmd/web
```

## Development With Air

This repo now includes a tracked [`.air.toml`](/Users/valdi/Documents/projects/PriceGuesser/.air.toml) that:

- regenerates `templ` files before each rebuild
- rebuilds `./cmd/web`
- restarts the app when `.go`, `.templ`, or `.css` files change

Install `air`:

```bash
go install github.com/air-verse/air@latest
```

Then run:

```bash
air
```

If `air` is installed but your shell cannot find it, add `$(go env GOPATH)/bin` to your `PATH`, or run it directly with:

```bash
$(go env GOPATH)/bin/air
```

## Behaviour

- On startup the server ensures today’s game exists.
- A cron job syncs a fresh 3-product lineup every day when `KRONAN_API_TOKEN` is configured.
- The browser stores only a session cookie.
- Daily attempts, guesses, and scoring are stored in PostgreSQL.
- Without an API token, use `/admin` to create or replace the daily game manually.
