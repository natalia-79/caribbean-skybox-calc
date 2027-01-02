# syntax=docker/dockerfile:1

# ---- Build ----------------------------------------------------------------
FROM golang:1.25-alpine AS build
WORKDIR /src

COPY services/saved-quotes/go.mod services/saved-quotes/go.sum ./
RUN go mod download

COPY services/saved-quotes/ ./
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/saved-quotes ./cmd/saved-quotes

# ---- Runtime --------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /
COPY --from=build /out/saved-quotes /saved-quotes

ENV PORT=8087
EXPOSE 8087
USER nonroot:nonroot

# The distroless image ships no shell or wget, so the binary probes itself.
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/saved-quotes", "healthcheck"]

ENTRYPOINT ["/saved-quotes"]
