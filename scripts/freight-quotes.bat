@echo off
REM Builds, tests and runs the C# freight quote comparator locally on Windows.
REM
REM Usage:
REM   scripts\freight-quotes.bat test
REM   scripts\freight-quotes.bat serve
REM   scripts\freight-quotes.bat quote request.json
REM   scripts\freight-quotes.bat quote request.json --format json
REM   scripts\freight-quotes.bat forwarders
REM
REM Environment:
REM   FREIGHT_QUOTES_PORT    port for the HTTP API (default 8084)
REM   FREIGHT_QUOTES_CONFIG  path to an alternative forwarder rate card JSON

setlocal
set "DIR=%~dp0..\services\freight-quotes"
set "DLL=%DIR%\src\FreightQuotes\bin\Release\net8.0\FreightQuotes.dll"
if "%FREIGHT_QUOTES_PORT%"=="" set "FREIGHT_QUOTES_PORT=8084"

where dotnet >nul 2>nul
if errorlevel 1 (
  echo error: the .NET 8 SDK is required: https://dotnet.microsoft.com/download/dotnet/8.0
  exit /b 1
)

set "CMD=%~1"
if "%CMD%"=="" set "CMD=serve"

if /i "%CMD%"=="test" (
  pushd "%DIR%" || exit /b 1
  dotnet test --nologo
  set "RC=%ERRORLEVEL%"
  popd
  exit /b %RC%
)

if /i "%CMD%"=="serve" (
  dotnet build "%DIR%\src\FreightQuotes\FreightQuotes.csproj" -c Release --nologo -v quiet
  if errorlevel 1 exit /b 1
  echo Freight quotes API: http://localhost:%FREIGHT_QUOTES_PORT%
  set "PORT=%FREIGHT_QUOTES_PORT%"
  dotnet "%DLL%" serve
  exit /b %ERRORLEVEL%
)

if /i "%CMD%"=="quote" goto cli
if /i "%CMD%"=="forwarders" goto cli
echo usage: %~nx0 {test^|serve^|quote^|forwarders} [args...]
exit /b 2

:cli
REM Build first, then run from the caller's directory so relative request
REM paths keep working.
dotnet build "%DIR%\src\FreightQuotes\FreightQuotes.csproj" -c Release --nologo -v quiet >nul
if errorlevel 1 exit /b 1
shift
dotnet "%DLL%" %CMD% %*
exit /b %ERRORLEVEL%
