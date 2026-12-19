@echo off
REM Starts the Go rate engine and the Vite dev server together on Windows.
REM The Vite server proxies /api to the rate engine (see vite.config.ts).
REM
REM Usage: scripts\dev.bat
REM Environment:
REM   RATE_ENGINE_PORT  port for the Go rate engine (default 8081)
REM   DATABASE_URL      optional PostgreSQL URL for quote history

setlocal
cd /d "%~dp0\.."

if "%RATE_ENGINE_PORT%"=="" set "RATE_ENGINE_PORT=8081"

where npm >nul 2>nul
if errorlevel 1 (
  echo error: npm is required
  exit /b 1
)

where go >nul 2>nul
if errorlevel 1 (
  echo warning: Go is not installed; starting the web app only ^(browser-side calculation^)
) else (
  echo Starting rate engine on port %RATE_ENGINE_PORT%
  start "LandedTT rate engine" /D "%CD%\services\rate-engine" cmd /c "set PORT=%RATE_ENGINE_PORT%&& set CORS_ALLOWED_ORIGINS=*&& go run ./cmd/server"
)

if not exist node_modules (
  echo Installing npm dependencies
  call npm ci
  if errorlevel 1 exit /b 1
)

echo Starting Vite dev server
call npm run dev

endlocal
