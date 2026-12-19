@echo off
rem Build trm for the selected platforms and architectures with CGO disabled.
rem Outputs go to .\dist\trm-<platform>-<arch>[.exe].
setlocal
cd /d "%~dp0"

where go >nul 2>nul
if errorlevel 1 (
  echo error: go toolchain not found in PATH 1>&2
  exit /b 1
)

if not exist "dist" mkdir "dist"
set "CGO_ENABLED=0"
set "GO111MODULE=on"

rem Targets that build with the current dependencies and CGO disabled.
call :build linux amd64
if errorlevel 1 exit /b 1
call :build linux arm64
if errorlevel 1 exit /b 1
call :build linux arm
if errorlevel 1 exit /b 1
call :build linux 386
if errorlevel 1 exit /b 1
call :build linux loong64
if errorlevel 1 exit /b 1
call :build linux riscv64
if errorlevel 1 exit /b 1
call :build windows amd64
if errorlevel 1 exit /b 1
call :build windows arm64
if errorlevel 1 exit /b 1
call :build windows 386
if errorlevel 1 exit /b 1
call :build darwin amd64
if errorlevel 1 exit /b 1
call :build darwin arm64
if errorlevel 1 exit /b 1
call :build android arm64
if errorlevel 1 exit /b 1
call :build freebsd amd64
if errorlevel 1 exit /b 1
call :build freebsd arm64
if errorlevel 1 exit /b 1
call :build freebsd arm
if errorlevel 1 exit /b 1
call :build freebsd 386
if errorlevel 1 exit /b 1

echo Built all targets in .\dist
exit /b 0

:build
set "TARGET_OS=%~1"
set "TARGET_ARCH=%~2"
set "SUFFIX="
if /i "%TARGET_OS%"=="windows" set "SUFFIX=.exe"
echo Building %TARGET_OS%/%TARGET_ARCH% ...
set "GOOS=%TARGET_OS%"
set "GOARCH=%TARGET_ARCH%"
go build -o "dist\trm-%TARGET_OS%-%TARGET_ARCH%%SUFFIX%" .
exit /b %errorlevel%
