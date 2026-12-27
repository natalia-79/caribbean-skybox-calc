# ---- Build ----------------------------------------------------------------
FROM gradle:8.11.1-jdk21 AS build
WORKDIR /src

COPY services/landed-quote-gateway/settings.gradle.kts services/landed-quote-gateway/build.gradle.kts ./
COPY services/landed-quote-gateway/src ./src

ARG VERSION=1.0.0
RUN gradle --no-daemon test installDist -Pversion=${VERSION} \
    && mv build/install/landed-quote-gateway /out

# ---- Runtime --------------------------------------------------------------
FROM eclipse-temurin:21-jre-alpine
WORKDIR /app
COPY --from=build /out ./

ENV PORT=8085 \
    JAVA_TOOL_OPTIONS="-XX:MaxRAMPercentage=70 -XX:+ExitOnOutOfMemoryError"

# Run as an unprivileged user, matching the other LandedTT service images.
RUN addgroup -S -g 65532 gateway && adduser -S -D -H -u 65532 -G gateway gateway
USER 65532:65532
EXPOSE 8085

# The JRE image ships no curl, so the application probes its own /healthz.
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD ["bin/landed-quote-gateway", "--healthcheck"]

ENTRYPOINT ["bin/landed-quote-gateway"]
