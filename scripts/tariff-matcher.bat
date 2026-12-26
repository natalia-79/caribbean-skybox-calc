@echo off
REM Builds, tests and runs the Rust tariff matcher locally on Windows.
REM
REM Usage:
REM   scripts\tariff-matcher.bat test
REM   scripts\tariff-matcher.bat serve
REM   scripts\tariff-matcher.bat classify dumbbells
REM   scripts\tariff-matcher.bat manifest items.csv
REM   scripts\tariff-matcher.bat categories
REM
REM Environment:
REM   TARIFF_MATCHER_PORT  port for the HTTP API (default 8082)

setlocal
set "DIR=%~dp0..\services\tariff-matcher"
set "BIN=%DIR%\target\release\tariff-matcher.exe"
if "%TARIFF_MATCHER_PORT%"=="" set "TARIFF_MATCHER_PORT=8082"

where cargo >nul 2>nul
if errorlevel 1 (
  echo error: cargo ^(Rust^) is required: https://rustup.rs
  exit /b 1
)

set "CMD=%~1"
if "%CMD%"=="" set "CMD=serve"

if /i "%CMD%"=="test" (
  pushd "%DIR%" || exit /b 1
  cargo test --locked
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

if /i "%CMD%"=="serve" (
  pushd "%DIR%" || exit /b 1
  cargo build --release --locked
  if errorlevel 1 (
    popd
    exit /b 1
  )
  echo Tariff matcher API: http://localhost:%TARIFF_MATCHER_PORT%
  set "PORT=%TARIFF_MATCHER_PORT%"
  "%BIN%" serve
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

if /i "%CMD%"=="classify" goto cli
if /i "%CMD%"=="manifest" goto cli
if /i "%CMD%"=="categories" goto cli
echo usage: %~nx0 {test^|serve^|classify^|manifest^|categories} [args...]
exit /b 2

:cli
REM Build inside the crate, then run from the caller's directory so relative
REM manifest paths keep working.
pushd "%DIR%" || exit /b 1
cargo build --release --locked --quiet
set "RC=%ERRORLEVEL%"
popd
if not "%RC%"=="0" exit /b %RC%
shift
"%BIN%" %CMD% %*
exit /b %ERRORLEVEL%
