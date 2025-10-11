# Build stage
FROM golang:1.22-alpine AS build
WORKDIR /app

# 1) Copy only go.mod first (cacheable)
COPY go.mod ./

# 2) Create an empty go.sum to please older go versions when tidying
RUN touch go.sum

# 3) Copy the rest of the source (now all imports are visible)
COPY . .

# 4) Tidy modules to generate go.sum (pull chi, etc.)
RUN go mod tidy

# 5) Build static binary
RUN CGO_ENABLED=0 go build -o /bin/uplink ./cmd/uplink

# Runtime stage (tiny, no shell)
FROM gcr.io/distroless/static:nonroot
COPY --from=build /bin/uplink /bin/uplink
USER nonroot:nonroot
EXPOSE 5055
ENTRYPOINT ["/bin/uplink"]
