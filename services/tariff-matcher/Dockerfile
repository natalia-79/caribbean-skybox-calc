# ---- Build ----------------------------------------------------------------
FROM rust:1.85-bookworm AS build
WORKDIR /src

COPY services/tariff-matcher/Cargo.toml services/tariff-matcher/Cargo.lock ./
COPY services/tariff-matcher/src ./src
COPY services/tariff-matcher/tests ./tests
ARG VERSION=1.0.0
ENV APP_VERSION=${VERSION}
RUN cargo build --release --locked && cargo test --release --locked

# ---- Runtime --------------------------------------------------------------
FROM gcr.io/distroless/cc-debian12:nonroot
WORKDIR /
COPY --from=build /src/target/release/tariff-matcher /tariff-matcher

ENV PORT=8082
EXPOSE 8082
USER nonroot:nonroot

# The distroless image ships no shell or curl, so the binary probes itself.
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/tariff-matcher", "--healthcheck"]

ENTRYPOINT ["/tariff-matcher"]
CMD ["serve"]
