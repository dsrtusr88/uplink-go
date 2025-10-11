# syntax=docker/dockerfile:1

############################
# Build stage
############################
FROM golang:1.22-alpine AS build
WORKDIR /app

# Needed for fetching modules from VCS
RUN apk add --no-cache git

# Prime module cache (faster builds on CI)
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest (includes templates embedded via //go:embed)
COPY . .

# Build a static binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -o /bin/uplink ./cmd/uplink

############################
# Runtime stage (tiny, no shell)
############################
FROM gcr.io/distroless/static:nonroot

# Writable working dir for /data/config.yaml
WORKDIR /data

# Copy binary from build stage
COPY --from=build /bin/uplink /bin/uplink

# App port
EXPOSE 5055

USER nonroot:nonroot
ENTRYPOINT ["/bin/uplink"]
