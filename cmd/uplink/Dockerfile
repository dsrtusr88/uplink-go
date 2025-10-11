# Build
FROM golang:1.22-alpine AS build
WORKDIR /app
COPY . .
RUN CGO_ENABLED=0 go build -o /bin/uplink ./cmd/uplink

# Runtime (tiny)
FROM gcr.io/distroless/static:nonroot
COPY --from=build /bin/uplink /bin/uplink
USER nonroot:nonroot
EXPOSE 5055
ENTRYPOINT ["/bin/uplink"]
