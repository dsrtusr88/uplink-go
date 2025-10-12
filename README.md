# uplink-go

uplink-go is a small Go web application that connects to a local Radarr
instance, builds an index of your library, and flags movies whose metadata from
TMDB or IMDB/OMDb marks them as adult content. The UI follows the dark, elegant
style of the autobrr family of apps and is served directly from the Go binary,
making it easy to deploy anywhere.

## Features

* 🔌 **Radarr connectivity check** – supply your Radarr URL and API key and the
  app will confirm the connection instantly.
* 🎬 **Library index** – fetches the movie catalogue from Radarr and displays it
  in an interactive table.
* 🚨 **Adult-content detection** – queries TMDB and OMDb/IMDB to flag titles
  marked as pornography or erotica.
* 🌓 **Autobrr-inspired UI** – responsive, dark themed interface that works well
  on desktops and tablets.
* ⚙️ **8055 by default** – the HTTP server listens on port `8055` unless
  overridden, so navigating to `http://localhost:8055` reaches the dashboard
  immediately inside the container.

## Running the app

### Docker / Unraid

```bash
mkdir -p /mnt/user/appdata/uplink-go
cat >/mnt/user/appdata/uplink-go/docker-compose.yml <<'YML'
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
cd /mnt/user/appdata/uplink-go
docker compose pull
docker compose up -d
```

Visit `http://localhost:8055` (or the host you mapped) to access the web UI and
complete configuration.

### Running locally

```bash
go run ./cmd/uplink
```

Set `PORT` if you prefer a different listener port. The binary also honours the
configuration environment variables listed below, which makes it easy to script
connections for development or testing.

## Configuration

You can configure uplink-go either through the **Settings** page in the UI or
via environment variables at startup. When values are supplied through the UI
they are persisted to `./data/config.yaml` (or the directory mounted to
`/data` inside the container) so they survive restarts.

| Setting / Env Var        | Description                                                     |
| ------------------------ | --------------------------------------------------------------- |
| `Radarr URL` / `RADARR_URL`   | Base URL to your Radarr instance, e.g. `http://localhost:7878`. |
| `Radarr API Key` / `RADARR_APIKEY` | API key from Radarr → Settings → General.                          |
| `TMDB API Key` / `TMDB_APIKEY`     | Required to read the `adult` flag from The Movie Database.         |
| `OMDb API Key` / `OMDB_APIKEY`     | Optional fallback for IMDB metadata when TMDB is unavailable.      |

After saving the settings, the app pings Radarr and shows a confirmation banner
so you immediately know whether the connection succeeded. The **Library** page
then retrieves your Radarr catalogue and marks anything identified as adult
content, along with the metadata source that triggered the warning.

### Template overrides

By default templates are loaded from `web/templates`. If you want to override or
customise them without modifying the binary, set the `TEMPLATE_DIR`
environment variable to point at an alternative directory before starting the
app.

## Development

Standard Go tooling works as expected:

```bash
go test ./...
```

The repository has no external dependencies beyond the Go standard library, so
builds complete quickly.
