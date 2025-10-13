# uplink-go

uplink-go is a self-hosted dashboard for keeping an eye on your Radarr library.
It talks directly to your Radarr instance, builds a searchable catalogue of your
movies, and cross-references each title with TMDB plus optional OMDb/IMDb APIs so
adult content is easy to spot. The UI borrows the clean, dark aesthetic of the
autobrr family of apps and is served directly by the Go binary.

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
      - ./config:/config
      - /path/to/media:/media
    restart: unless-stopped
YML

docker compose up -d
```

Open [http://localhost:8055](http://localhost:8055) and supply your Radarr URL
and API key in **Settings**. The app immediately confirms the connection so you
know the credentials are correct.

Set the MediaInfo binary (leave blank to resolve `mediainfo` from `PATH`). The
published Docker image installs the MediaInfo CLI during build so it is
available without any extra configuration. Uplink reads the full path for each
movie directly from Radarr and runs MediaInfo locally so tracker readiness is
accurate even when Radarr's metadata is stale. If the path Radarr reports is not
reachable inside the Uplink container, point the **Library root** setting at the
mounted directory that mirrors Radarr's view (for example `/media`).

### Local development build

```bash
go run ./cmd/uplink
```

The server listens on `:8055` by default. Override the port by exporting
`PORT`, for example `PORT=9000 go run ./cmd/uplink`.

## Configuration

The application keeps a small YAML file at `/config/config.yaml`. You can edit it
through the web UI or by providing environment variables when starting the
binary. Set `UPLINK_CONFIG_PATH` if you need to store the file elsewhere.

| Setting (env) | Description |
| ------------- | ----------- |
| `RADARR_URL` | Base URL for Radarr, e.g. `http://localhost:7878`. |
| `RADARR_APIKEY` | API key from Radarr → Settings → General. |
| `TMDB_APIKEY` | Enables TMDB lookups for adult flag detection. |
| `OMDB_APIKEY` | Optional IMDb metadata fallback when TMDB is unavailable. |
| `IMDB_APIKEY` | Optional key for imdb-api.com to call the official IMDb Title endpoint. |
| `UPLOAD_ASSISTANT_ENABLED` | Set to `true` to enable the Upload Assistant workflow without visiting the UI. |
| `UPLOAD_ASSISTANT_PYTHON` | Override the Python interpreter used to invoke Upload Assistant (`python3` by default). |
| `UPLOAD_ASSISTANT_WORKDIR` | Override the path to the vendored `third_party/upload-assistant` directory. |
| `UPLOAD_ASSISTANT_CONFIG_PY` | Provide Upload Assistant&#39;s `config.py` contents when bypassing the UI builder. Literal newlines or `\n` escapes are accepted. |
| `UPLOAD_ASSISTANT_USER_ARGS` | Optional JSON payload matching `user_args.json`. Literal newlines or `\n` escapes are accepted. |

Template overrides are also supported. Point `TEMPLATE_DIR` at a directory that
contains the `.tmpl` files and the server will load them instead of the bundled
assets.

The **Settings → Upload Assistant** section now offers a structured builder so
you can describe sections, subsections, and keys exactly as Upload Assistant&#39;s
`config.py` expects. Uplink renders that input into a Python dictionary before
invoking `upload.py`, keeping the workflow identical to the standalone
assistant. You can still paste optional `user_args.json` overrides directly when
they&#39;re required.

## Features at a glance

* ✅ Radarr connectivity test with instant feedback.
* 🎬 Library table that highlights adult content and its source metadata.
* 🧮 Background metadata queue with live progress so large libraries don't overwhelm TMDB/IMDb.
* 🌓 Responsive, autobrr-inspired layout served directly from Go templates.
* 🔐 Configuration persists between restarts via the `/config` volume.

## Architecture notes

* `internal/radarr`, `internal/tmdb`, `internal/omdb`, and `internal/imdb` are lightweight
  clients around the respective APIs.
* `internal/analyze` coordinates TMDB/OMDb/IMDb metadata lookups and feeds the
  throttled background queue that powers the UI verdicts.
* `internal/httpserver` hosts the UI, template rendering, and configuration
  lifecycle.
* `third_party/upload-assistant` vendors the upstream Upload Assistant Python
  project so the Go server can eventually invoke its CLI directly without a
  separate checkout. The MediaInfo/BDInfo helper binaries shipped upstream are
  vendored as part of this repository and can be refreshed with
  `python3 third_party/upload-assistant/tools/fetch_support_binaries.py` when
  new releases are published.

## Development

Standard Go tooling works out of the box:

```bash
go test ./...
```

The repository currently depends only on the Go standard library, so builds are
fast and hermetic.

### Codex automation

Maintainers can triage small follow-up work by commenting `/codex` (or the
maintainer-only `/codex-run`) on issues or pull requests. No extra repository
settings need to be toggled for the guard to work: GitHub automatically
populates the `author_association` field that the workflow checks. As long as
the `OPENAI_API_KEY` and `GH_BOT_TOKEN` secrets are present, the job only
responds to comments from users with the `OWNER`, `MEMBER`, or
`COLLABORATOR` association, preventing accidental triggers from drive-by
mentions.
