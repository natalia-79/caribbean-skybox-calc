@echo off
REM Builds, tests and runs the Kotlin landed-quote gateway locally on Windows.
REM
REM Usage:
REM   scripts\landed-quote-gateway.bat test
REM   scripts\landed-quote-gateway.bat build
REM   scripts\landed-quote-gateway.bat serve
REM
REM Environment:
REM   LANDED_QUOTE_GATEWAY_PORT  port for the HTTP API (default 8085)

setlocal
set "DIR=%~dp0..\services\landed-quote-gateway"
if "%LANDED_QUOTE_GATEWAY_PORT%"=="" set "LANDED_QUOTE_GATEWAY_PORT=8085"

where java >nul 2>nul
if errorlevel 1 (
  echo error: a Java 21 JDK is required: https://adoptium.net/
  exit /b 1
)

where gradle >nul 2>nul
if errorlevel 1 (
  echo error: Gradle 8.11 or later is required: https://gradle.org/install/
  exit /b 1
)

set "CMD=%~1"
if "%CMD%"=="" set "CMD=serve"

if /i "%CMD%"=="test" (
  pushd "%DIR%" || exit /b 1
  call gradle --no-daemon test
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

if /i "%CMD%"=="build" (
  pushd "%DIR%" || exit /b 1
  call gradle --no-daemon installDist
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

if /i "%CMD%"=="serve" (
  pushd "%DIR%" || exit /b 1
  call gradle --no-daemon -q installDist || (popd & exit /b 1)
  echo Landed quote gateway: http://localhost:%LANDED_QUOTE_GATEWAY_PORT%
  set "PORT=%LANDED_QUOTE_GATEWAY_PORT%"
  call build\install\landed-quote-gateway\bin\landed-quote-gateway.bat
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

echo usage: %~nx0 {test^|build^|serve}
exit /b 2
