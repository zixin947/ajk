@echo off
setlocal
rem Use a sibling of the checkout so tests never inventory their own workspace.
if not defined AJK_TEST_ROOT for %%i in ("%~dp0..\..\ajk-go-cache") do set "AJK_TEST_ROOT=%%~fi"
for %%i in (tmp build mod go telemetry npm cache out) do (
    if not exist "%AJK_TEST_ROOT%\%%i\" mkdir "%AJK_TEST_ROOT%\%%i" || exit /b 1
)
set "TEMP=%AJK_TEST_ROOT%\tmp"
set "TMP=%TEMP%"
set "TMPDIR=%TEMP%"
set "GOTMPDIR=%TEMP%"
set "GOCACHE=%AJK_TEST_ROOT%\build"
set "GOMODCACHE=%AJK_TEST_ROOT%\mod"
set "GOPATH=%AJK_TEST_ROOT%\go"
set "TEST_TELEMETRY_DIR=%AJK_TEST_ROOT%\telemetry"
set "npm_config_cache=%AJK_TEST_ROOT%\npm"
set "PLAYWRIGHT_BROWSERS_PATH=%AJK_TEST_ROOT%\cache\playwright"
set "PYTHONPYCACHEPREFIX=%AJK_TEST_ROOT%\cache\pycache"
set "XDG_CACHE_HOME=%AJK_TEST_ROOT%\cache"
set "XDG_STATE_HOME=%AJK_TEST_ROOT%\state"
set "AJK_TEST_OUT=%AJK_TEST_ROOT%\out"
if not "%~1"=="" goto run
go test -p 1 ./...
exit /b %errorlevel%
:run
%*
exit /b %errorlevel%
