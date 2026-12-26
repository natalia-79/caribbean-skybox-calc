FROM python:3.13-slim

ENV PYTHONDONTWRITEBYTECODE=1     PYTHONUNBUFFERED=1     PORT=8083     FX_AUDIT_ACCESS_LOG=1

WORKDIR /app

RUN useradd --system --uid 65532 --home-dir /app --shell /usr/sbin/nologin fxaudit

COPY services/fx-audit/fx_audit /app/fx_audit
COPY services/fx-audit/tests/testdata /app/testdata

USER 65532:65532
EXPOSE 8083

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3   CMD ["python", "-m", "fx_audit", "--healthcheck"]

ENTRYPOINT ["python", "-m", "fx_audit"]
CMD ["serve"]
