# syntax=docker/dockerfile:1

# ---- Build ----------------------------------------------------------------
FROM golang:1.25-alpine AS build
WORKDIR /src

COPY services/rate-engine/go.mod services/rate-engine/go.sum ./
RUN go mod download

COPY services/rate-engine/ ./
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/rate-engine ./cmd/server

# ---- Runtime --------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /
COPY --from=build /out/rate-engine /rate-engine

ENV PORT=8081
EXPOSE 8081
USER nonroot:nonroot

# The distroless image ships no shell or wget, so the binary probes itself.
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/rate-engine", "-healthcheck"]

ENTRYPOINT ["/rate-engine"]
