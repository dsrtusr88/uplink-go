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
