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
FROM gcr.io/distroless/static:nonroot

# Writable dir for app state/config (e.g., /config/config.yaml)
WORKDIR /config

# Copy binary and templates
COPY --from=build /bin/uplink /bin/uplink
COPY --from=build /app/web/templates /bin/web/templates

# HTTP port
EXPOSE 8055

USER nonroot:nonroot
ENTRYPOINT ["/bin/uplink"]
