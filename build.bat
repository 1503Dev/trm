@echo off
rem Build trm for every platform/architecture combination supported with CGO disabled.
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
call :build linux mips
if errorlevel 1 exit /b 1
call :build linux mipsle
if errorlevel 1 exit /b 1
call :build linux mips64
if errorlevel 1 exit /b 1
call :build linux mips64le
if errorlevel 1 exit /b 1
call :build linux ppc64
if errorlevel 1 exit /b 1
call :build linux ppc64le
if errorlevel 1 exit /b 1
call :build linux riscv64
if errorlevel 1 exit /b 1
call :build linux s390x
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
call :build netbsd amd64
if errorlevel 1 exit /b 1
call :build netbsd arm64
if errorlevel 1 exit /b 1
call :build netbsd arm
if errorlevel 1 exit /b 1
call :build netbsd 386
if errorlevel 1 exit /b 1
call :build openbsd amd64
if errorlevel 1 exit /b 1
call :build openbsd arm64
if errorlevel 1 exit /b 1
call :build openbsd arm
if errorlevel 1 exit /b 1
call :build openbsd 386
if errorlevel 1 exit /b 1
call :build openbsd ppc64
if errorlevel 1 exit /b 1
call :build openbsd riscv64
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
