# uplink-go

uplink-go is a self-hosted dashboard for keeping an eye on your Radarr library.
It talks directly to your Radarr instance, builds a searchable catalogue of your
movies, and cross-references each title with TMDB and OMDb/IMDB so adult content
is easy to spot. The UI borrows the clean, dark aesthetic of the autobrr family
of apps and is served directly by the Go binary.

## Quick start

### Docker / Compose

```bash
mkdir -p uplink-go && cd uplink-go
cat <<'YML' > docker-compose.yml
services:
  uplink-go:
    image: ghcr.io/dsrtusr88/uplink-go:latest
    container_name: uplink-go
    ports:
      - "8055:8055"
    volumes:
      - ./data:/data
    restart: unless-stopped
YML

docker compose up -d
```

Open [http://localhost:8055](http://localhost:8055) and supply your Radarr URL
and API key in **Settings**. The app immediately confirms the connection so you
know the credentials are correct.

### Local development build

```bash
go run ./cmd/uplink
```

The server listens on `:8055` by default. Override the port by exporting
`PORT`, for example `PORT=9000 go run ./cmd/uplink`.

## Configuration

The application keeps a small YAML file at `./data/config.yaml`. You can edit it
through the web UI or by providing environment variables when starting the
binary.

| Setting (env) | Description |
| ------------- | ----------- |
| `RADARR_URL` | Base URL for Radarr, e.g. `http://localhost:7878`. |
| `RADARR_APIKEY` | API key from Radarr → Settings → General. |
| `TMDB_APIKEY` | Enables TMDB lookups for adult flag detection. |
| `OMDB_APIKEY` | Optional IMDB metadata fallback when TMDB is unavailable. |

Template overrides are also supported. Point `TEMPLATE_DIR` at a directory that
contains the `.tmpl` files and the server will load them instead of the bundled
assets.

## Features at a glance

* ✅ Radarr connectivity test with instant feedback.
* 🎬 Library table that highlights adult content and its source metadata.
* 🌓 Responsive, autobrr-inspired layout served directly from Go templates.
* 🔐 Configuration persists between restarts via the `./data` volume.

## Architecture notes

* `internal/radarr`, `internal/tmdb`, and `internal/omdb` are lightweight
  clients around the respective APIs.
* `internal/analyze` coordinates metadata lookups and produces the adult-content
  verdicts consumed by the UI.
* `internal/httpserver` hosts the UI, template rendering, and configuration
  lifecycle.

## Development

Standard Go tooling works out of the box:

```bash
go test ./...
```

The repository currently depends only on the Go standard library, so builds are
fast and hermetic.
