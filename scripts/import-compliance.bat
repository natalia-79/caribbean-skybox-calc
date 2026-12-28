@echo off
REM Builds, tests and runs the Go import compliance service locally on Windows.
REM
REM Usage:
REM   scripts\import-compliance.bat test
REM   scripts\import-compliance.bat build
REM   scripts\import-compliance.bat serve
REM   scripts\import-compliance.bat check cart.json
REM   scripts\import-compliance.bat rules
REM
REM Environment:
REM   IMPORT_COMPLIANCE_PORT  port for the HTTP API (default 8086)
REM   COMPLIANCE_RULES        optional path to an alternative ruleset JSON file

setlocal
set "ROOT=%~dp0.."
set "DIR=%ROOT%\services\import-compliance"
if "%IMPORT_COMPLIANCE_PORT%"=="" set "IMPORT_COMPLIANCE_PORT=8086"

where go >nul 2>nul
if errorlevel 1 (
  echo error: Go 1.25 or later is required: https://go.dev/dl/
  exit /b 1
)

set "CMD=%~1"
if "%CMD%"=="" set "CMD=serve"

if /i "%CMD%"=="test" (
  pushd "%DIR%" || exit /b 1
  go vet ./...
  if errorlevel 1 (popd & exit /b 1)
  go test -race -cover ./...
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

if /i "%CMD%"=="build" (
  pushd "%DIR%" || exit /b 1
  if not exist "%ROOT%\bin" mkdir "%ROOT%\bin"
  set "CGO_ENABLED=0"
  go build -trimpath -o "%ROOT%\bin\import-compliance.exe" ./cmd/import-compliance
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

if /i "%CMD%"=="serve" (
  pushd "%DIR%" || exit /b 1
  echo Import compliance API: http://localhost:%IMPORT_COMPLIANCE_PORT%
  set "PORT=%IMPORT_COMPLIANCE_PORT%"
  go run ./cmd/import-compliance serve
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

if /i "%CMD%"=="check" goto cli
if /i "%CMD%"=="rules" goto cli
echo usage: %~nx0 {test^|build^|serve^|check^|rules} [args...]
exit /b 2

:cli
set "SUB=%CMD%"
shift
set "ARGS="
:collect
if "%~1"=="" goto runcli
set "ARGS=%ARGS% %1"
shift
goto collect
:runcli
pushd "%DIR%" || exit /b 1
go run ./cmd/import-compliance %SUB%%ARGS%
set "RC=%ERRORLEVEL%"
popd
exit /b %RC%
