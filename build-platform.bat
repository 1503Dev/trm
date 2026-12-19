@echo off
rem Build trm for the current Windows architecture into dist\trm.exe.
setlocal
cd /d "%~dp0"

where go >nul 2>nul
if errorlevel 1 (
  echo error: go toolchain not found in PATH 1>&2
  exit /b 1
)

set "ARCH=%PROCESSOR_ARCHITECTURE%"
if defined PROCESSOR_ARCHITEW6432 set "ARCH=%PROCESSOR_ARCHITEW6432%"
set "GOARCH="
if /i "%ARCH%"=="AMD64" set "GOARCH=amd64"
if /i "%ARCH%"=="ARM64" set "GOARCH=arm64"
if /i "%ARCH%"=="x86" set "GOARCH=386"
if not defined GOARCH for /f "delims=" %%A in ('go env GOHOSTARCH') do set "GOARCH=%%A"
if not defined GOARCH (
  echo error: unsupported architecture: %ARCH% 1>&2
  exit /b 1
)

set "GOOS=windows"
set "CGO_ENABLED=0"
set "GO111MODULE=on"
if not exist "dist" mkdir "dist"
echo Detected windows/%GOARCH%
echo Building dist\trm.exe ...
go build -o "dist\trm.exe" .
if errorlevel 1 exit /b 1
echo Built dist\trm.exe
exit /b 0
