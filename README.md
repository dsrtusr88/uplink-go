# uplink-go

Minimal Go web UI (starter). Built on GitHub Actions → GHCR → run on Unraid.

## Run on Unraid
```bash
mkdir -p /mnt/user/appdata/uplink-go
cat >/mnt/user/appdata/uplink-go/docker-compose.yml <<'YML'
services:
  uplink-go:
    image: ghcr.io/dsrtusr88/uplink-go:latest
    container_name: uplink-go
    ports:
      - "8055:8055"
    restart: unless-stopped
YML
cd /mnt/user/appdata/uplink-go
docker compose pull
docker compose up -d

The application listens on port **8055** by default, so you can open
`http://localhost:8055` (or the host you mapped) to reach the web UI and finish
configuration.

## Configuration

The UI exposes a **Settings** screen where you can provide the credentials needed
to talk to Radarr and the metadata services used to flag adult content.

* **Radarr URL** – e.g. `http://localhost:7878`
* **Radarr API Key** – copy from Radarr → Settings → General.
* **TMDB API Key** – required to read the `adult` flag from The Movie Database.
* **OMDb API Key** – optional fallback that relies on IMDB metadata.

After saving, uplink-go immediately pings Radarr and displays a confirmation so
you know the integration is working. The **Library** page pulls the movie index
from Radarr, checks each title against TMDB/IMDB and surfaces anything that is
flagged as pornography or adult material.
