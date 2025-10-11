# Build stage
FROM golang:1.22-alpine AS build
WORKDIR /app

# Copy module files first to leverage caching and generate go.sum
COPY go.mod ./
RUN go mod download

# Now copy the rest of the source
COPY . .

# Build static binary
RUN CGO_ENABLED=0 go build -o /bin/uplink ./cmd/uplink

# Runtime stage (tiny, no shell)
FROM gcr.io/distroless/static:nonroot
COPY --from=build /bin/uplink /bin/uplink
# Templates are embedded via go:embed; no need to copy them.
USER nonroot:nonroot
EXPOSE 5055
ENTRYPOINT ["/bin/uplink"]
