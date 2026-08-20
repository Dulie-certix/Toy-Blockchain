@echo off
setlocal
cd /d "%~dp0"

echo ============================================
echo   Toy Blockchain - 3-Node Local Cluster
echo ============================================
echo.

echo [1/2] Building toy-blockchain...
go build -o toy-blockchain.exe .
if %ERRORLEVEL% neq 0 (
    echo BUILD FAILED. Make sure Go 1.22+ is installed.
    pause
    exit /b 1
)
echo Build successful.
echo.

echo [2/2] Starting 3 nodes in separate windows...
echo.
echo   Node 1 -^> http://localhost:8001
echo   Node 2 -^> http://localhost:8002  (peers: 8001)
echo   Node 3 -^> http://localhost:8003  (peers: 8001)
echo.

start "Node-8001" /d "%~dp0" cmd /k toy-blockchain.exe --http-port 8001 --sync-interval 10
timeout /t 2 /nobreak >nul
start "Node-8002" /d "%~dp0" cmd /k toy-blockchain.exe --http-port 8002 --peers localhost:8001 --sync-interval 10
start "Node-8003" /d "%~dp0" cmd /k toy-blockchain.exe --http-port 8003 --peers localhost:8001 --sync-interval 10

echo All 3 nodes started. This window will close.
timeout /t 2 /nobreak >nul
