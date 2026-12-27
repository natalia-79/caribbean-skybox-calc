# ---- Build ----------------------------------------------------------------
FROM mcr.microsoft.com/dotnet/sdk:8.0 AS build
WORKDIR /src

COPY services/freight-quotes/src/FreightQuotes/FreightQuotes.csproj src/FreightQuotes/
COPY services/freight-quotes/tests/FreightQuotes.Tests/FreightQuotes.Tests.csproj tests/FreightQuotes.Tests/
RUN dotnet restore tests/FreightQuotes.Tests/FreightQuotes.Tests.csproj

COPY services/freight-quotes/src ./src
COPY services/freight-quotes/tests ./tests
RUN dotnet test tests/FreightQuotes.Tests/FreightQuotes.Tests.csproj -c Release --no-restore \
    && dotnet publish src/FreightQuotes/FreightQuotes.csproj -c Release --no-restore -o /out /p:UseAppHost=false

# ---- Runtime --------------------------------------------------------------
FROM mcr.microsoft.com/dotnet/aspnet:8.0 AS runtime
WORKDIR /app
COPY --from=build /out ./

ENV PORT=8084 \
    DOTNET_EnableDiagnostics=0

# Run as an unprivileged user, matching the other LandedTT service images.
RUN useradd --system --uid 65532 --home-dir /app --shell /usr/sbin/nologin freightquotes
USER 65532:65532
EXPOSE 8084

# The runtime image ships no curl, so the application probes its own /healthz.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["dotnet", "FreightQuotes.dll", "--healthcheck"]

ENTRYPOINT ["dotnet", "FreightQuotes.dll"]
CMD ["serve"]
