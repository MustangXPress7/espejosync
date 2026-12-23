# Build stage - multi-arch via buildx (TARGETOS/TARGETARCH auto-set by buildx)
FROM golang:1.27.4-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CGO disabled: the whole stack is pure Go (modernc sqlite, embed.FS), so
# cross-compilation works without gcc and buildx can emit linux/amd64 + arm64.
ARG TARGETOS TARGETARCH
# Same semantic version as Windows/macOS (D-24-06/08); only the artifact name,
# the OS and the architecture differ. No parallel VERSION file or constant.
ARG BUILD_VERSION="beta 0.2.5"
ARG BUILD_COMMIT=docker
ARG BUILD_DATE=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -tags headless \
    -ldflags="-s -w -X 'espejosync/internal/server.Version=${BUILD_VERSION}' -X espejosync/internal/server.Commit=${BUILD_COMMIT} -X espejosync/internal/server.BuildDate=${BUILD_DATE}" \
    -o espejosync .

# Runtime stage
FROM alpine:3.20

RUN apk --no-cache add ca-certificates

WORKDIR /app

COPY --from=builder /app/espejosync .
COPY --from=builder /app/web ./web

RUN mkdir -p /app/data

EXPOSE 9595

VOLUME ["/app/data"]

CMD ["./espejosync", "--headless", "--port", "9595", "--data-root", "/app/data"]
