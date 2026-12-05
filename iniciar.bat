@echo off

REM ============================================================
REM  EspejoSync - Compilacion
REM  - Compila el frontend (npm run build -> esbuild)
REM  - Compila espejosync.exe y lo deja en %LOCALAPPDATA%\EspejoSync
REM  - NO arranca la aplicacion y NO borra datos
REM
REM  Target de DESARROLLO: consola visible (sin -H windowsgui).
REM  El target release (GUI sin terminal) vive en iniciar.ps1 -Release.
REM
REM  El binario se genera fuera de esta carpeta a proposito: esta carpeta
REM  tiene la etiqueta de integridad "Low" y los .exe creados dentro heredan
REM  ese nivel, lo que impide escribir en carpetas normales (Access denied).
REM ============================================================

setlocal
cd /d "%~dp0"

set RUN_DIR=%LOCALAPPDATA%\EspejoSync
set EXE=%RUN_DIR%\espejosync.exe

if not exist "%RUN_DIR%" mkdir "%RUN_DIR%"

echo.
echo === EspejoSync - Compilacion ===
echo.
echo Destino: %EXE%
echo.

REM Si la app esta en ejecucion Windows bloquea el .exe y la compilacion falla.
tasklist /FI "IMAGENAME eq espejosync.exe" 2>nul | find /I "espejosync.exe" >nul
if not errorlevel 1 (
    echo AVISO: espejosync.exe esta en ejecucion.
    echo Cierra la aplicacion antes de compilar y vuelve a intentarlo.
    echo.
    pause
    exit /b 1
)

echo [1/2] Compilando frontend...
call npm run build
if errorlevel 1 (
    echo.
    echo ERROR: la compilacion del frontend fallo.
    pause
    exit /b 1
)

echo.
echo [2/2] Compilando espejosync.exe...
call go build -o "%EXE%" .
if errorlevel 1 (
    echo.
    echo ERROR: la compilacion Go fallo.
    pause
    exit /b 1
)

echo.
echo Listo. Binario actualizado en:
echo   %EXE%
echo.
echo No se ha arrancado la aplicacion ni se han borrado datos.
echo.
pause
endlocal
