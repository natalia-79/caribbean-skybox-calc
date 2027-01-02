@echo off
REM Builds, tests, migrates and runs the Go saved-quotes service on Windows.
REM Usage: scripts\saved-quotes.bat {test,build,migrate,serve}
REM Set DATABASE_URL before running serve or migrate.
REM SAVED_QUOTES_PORT sets the HTTP port (default 8087).
setlocal
set "ROOT=%~dp0.."
set "DIR=%ROOT%\services\saved-quotes"
if "%SAVED_QUOTES_PORT%"=="" set "SAVED_QUOTES_PORT=8087"
set "PORT=%SAVED_QUOTES_PORT%"

where go >nul 2>nul
if errorlevel 1 (
  echo error: Go 1.25 or later is required: https://go.dev/dl/
  exit /b 1
)

set "CMD=%~1"
if "%CMD%"=="" set "CMD=serve"
if not "%~2"=="" goto usage

if /i "%CMD%"=="serve" goto run
if /i "%CMD%"=="migrate" goto run
if /i "%CMD%"=="test" goto execute
if /i "%CMD%"=="build" goto execute
goto usage

:run
if "%DATABASE_URL%"=="" (
  echo error: DATABASE_URL is required
  exit /b 1
)

:execute
pushd "%DIR%" || exit /b 1
if /i "%CMD%"=="test" goto tests
if /i "%CMD%"=="build" goto build
go run ./cmd/saved-quotes %CMD%
goto done

:tests
go vet ./...
if errorlevel 1 goto done
go test -race -cover ./...
goto done

:build
if not exist "%ROOT%\bin" mkdir "%ROOT%\bin"
set "CGO_ENABLED=0"
go build -trimpath -o "%ROOT%\bin\saved-quotes.exe" ./cmd/saved-quotes

:done
set "RC=%ERRORLEVEL%"
popd
exit /b %RC%

:usage
echo usage: %~nx0 {test,build,migrate,serve}
exit /b 2
