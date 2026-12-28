# syntax=docker/dockerfile:1

# ---- Build ----------------------------------------------------------------
FROM golang:1.25-alpine AS build
WORKDIR /src

COPY services/import-compliance/go.mod ./
RUN go mod download

COPY services/import-compliance/ ./
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/import-compliance ./cmd/import-compliance

# ---- Runtime --------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /
COPY --from=build /out/import-compliance /import-compliance

ENV PORT=8086
EXPOSE 8086
USER nonroot:nonroot

# The distroless image ships no shell or wget, so the binary probes itself.
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/import-compliance", "healthcheck"]

ENTRYPOINT ["/import-compliance"]
CMD ["serve"]
