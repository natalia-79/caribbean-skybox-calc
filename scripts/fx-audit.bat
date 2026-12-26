@echo off
REM Runs the Python FX rate snapshot and batch landed-cost audit locally on Windows.
REM
REM Usage:
REM   scriptsx-audit.bat test
REM   scriptsx-audit.bat serve
REM   scriptsx-audit.bat snapshot
REM   scriptsx-audit.bat band 6.80
REM   scriptsx-audit.bat audit shipments.csv
REM   scriptsx-audit.bat c82 shipments.csv
REM   scriptsx-audit.bat categories
REM
REM Environment:
REM   FX_AUDIT_PORT  port for the HTTP API (default 8083)

setlocal
set "DIR=%~dp0..servicesx-audit"
if "%FX_AUDIT_PORT%"=="" set "FX_AUDIT_PORT=8083"

where python >nul 2>nul
if errorlevel 1 (
  where py >nul 2>nul
  if errorlevel 1 (
    echo error: Python 3 is required: https://www.python.org/downloads/
    exit /b 1
  )
  set "PY=py -3"
) else (
  set "PY=python"
)

set "CMD=%~1"
if "%CMD%"=="" set "CMD=serve"

if /i "%CMD%"=="test" (
  pushd "%DIR%" || exit /b 1
  %PY% -m unittest discover -s tests -v
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

if /i "%CMD%"=="serve" (
  pushd "%DIR%" || exit /b 1
  echo FX audit API: http://localhost:%FX_AUDIT_PORT%
  set "PORT=%FX_AUDIT_PORT%"
  %PY% -m fx_audit serve
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

if /i "%CMD%"=="snapshot" goto cli
if /i "%CMD%"=="band" goto cli
if /i "%CMD%"=="audit" goto cli
if /i "%CMD%"=="c82" goto cli
if /i "%CMD%"=="categories" goto cli
echo usage: %~nx0 {test^|serve^|snapshot^|band^|audit^|c82^|categories} [args...]
exit /b 2

:cli
pushd "%DIR%" || exit /b 1
shift
%PY% -m fx_audit %CMD% %*
set "RC=%ERRORLEVEL%"
popd
exit /b %RC%
