# syntax=docker/dockerfile:1

############################
# Build stage
############################
FROM golang:1.22-alpine AS build
WORKDIR /app

# Needed for private/public module fetches
RUN apk add --no-cache git

# Prime module cache (ok even if go.sum is absent)
COPY go.mod ./
RUN go mod download

# Bring in source, then tidy to produce go.sum inside the build
COPY . .
RUN go mod tidy

# Build static binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" \
    -o /bin/uplink ./cmd/uplink

############################
# Runtime stage (tiny)
############################
FROM debian:bookworm-slim AS runtime

RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends mediainfo \
    && rm -rf /var/lib/apt/lists/*

RUN groupadd --system uplink \
    && useradd --system --gid uplink uplink

WORKDIR /config
RUN mkdir -p /config \
    && chown -R uplink:uplink /config

COPY --from=build --chown=uplink:uplink /bin/uplink /bin/uplink
COPY --from=build --chown=uplink:uplink /app/web/templates /bin/web/templates

EXPOSE 8055

USER uplink:uplink
ENTRYPOINT ["/bin/uplink"]
