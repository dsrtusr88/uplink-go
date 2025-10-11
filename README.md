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
      - "5055:5055"
    restart: unless-stopped
YML
cd /mnt/user/appdata/uplink-go
docker compose pull
docker compose up -d
