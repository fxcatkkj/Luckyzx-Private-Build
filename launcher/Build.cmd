@echo off
setlocal
cd /d "%~dp0"
python tools\make_resources.py
if errorlevel 1 exit /b 1
if exist "..\.git" (
  python tools\prepare.py
  if errorlevel 1 exit /b 1
) else if not exist packages\catalog.json (
  python tools\prepare.py
  if errorlevel 1 exit /b 1
)
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
go test -buildvcs=false ./...
if errorlevel 1 exit /b 1
if not exist dist mkdir dist
go build -buildvcs=false -trimpath -ldflags="-H windowsgui" -o "dist\Luckyzx Launcher.exe" .
exit /b %ERRORLEVEL%
