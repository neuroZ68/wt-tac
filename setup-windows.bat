@echo off
setlocal EnableExtensions

title WT-TAC - One-Click Setup ^& Launcher (Windows)
cd /d "%~dp0"
set "WT_ROOT=%CD%"
set "WT_EXE=%WT_ROOT%\dist\wt-tac.exe"
set "WT_ASSETS=%WT_ROOT%\assets\nt-map"

echo ================================================================
echo   WT-TAC - War Thunder AWACS Tactical Map ^& 3D Replay Studio
echo   One-Click Windows Setup ^& Launcher
echo ================================================================
echo.

if not exist "%WT_EXE%" (
    echo [!] Prebuilt dist\wt-tac.exe not found. Checking for Go to build from source...
    where go >nul 2>&1
    if errorlevel 1 (
        echo [ERROR] dist\wt-tac.exe is missing and Go is not installed.
        echo         Re-download the full ZIP from GitHub or install Go 1.25+ from https://go.dev/dl/
        pause
        exit /b 1
    )
    set "CGO_ENABLED=0"
    if not exist "%WT_ROOT%\dist" mkdir "%WT_ROOT%\dist"
    echo [*] Building dist\wt-tac.exe ...
    go build -ldflags="-s -w" -o "%WT_EXE%" ./cmd/wt-tac
    if errorlevel 1 (
        echo [ERROR] Go build failed.
        pause
        exit /b 1
    )
)

echo [*] Creating Desktop shortcut (WT-TAC.lnk)...
powershell -NoProfile -ExecutionPolicy Bypass -Command "$ws = New-Object -ComObject WScript.Shell; $desk = [Environment]::GetFolderPath('Desktop'); $lnk = $ws.CreateShortcut((Join-Path $desk 'WT-TAC.lnk')); $lnk.TargetPath = $env:WT_EXE; $lnk.Arguments = 'serve'; $lnk.WorkingDirectory = $env:WT_ROOT; $lnk.Description = 'WT-TAC - War Thunder AWACS Tactical Map & 3D Replay Studio'; $lnk.Save()" >nul 2>&1
if errorlevel 1 (
    echo [!] Could not create Desktop shortcut automatically (continuing anyway).
) else (
    echo [+] Desktop shortcut created: Desktop\WT-TAC
)

echo.
echo [*] Checking local War Thunder replay folders...
"%WT_EXE%" scan
echo.
echo ================================================================
echo   Web UI:   http://127.0.0.1:8787   (opening in browser...)
echo   MCP URL:  http://127.0.0.1:8787/mcp
echo   iPad/LAN: Click "iPad & MCP" in the top bar for your QR code & LAN URLs.
echo   Tip:      Run "dist\wt-tac.exe setup-mcp" for Claude/Codex/Antigravity config.
echo   Keep this window open while using WT-TAC (Ctrl+C or close to stop).
echo ================================================================
echo.

"%WT_EXE%" serve --assets "%WT_ASSETS%" %*
if errorlevel 1 (
    echo.
    echo [ERROR] WT-TAC exited with an error.
    pause
)
