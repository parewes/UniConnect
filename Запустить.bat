@echo off
chcp 65001 >nul
setlocal EnableExtensions
cd /d "%~dp0"
title UniConnect

rem --- права администратора (нужны для TUN и Zapret) ---
net session >nul 2>&1
if %errorlevel% neq 0 (
  echo Запрашиваю права администратора...
  if "%~1"=="" (
    powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  ) else (
    powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -ArgumentList '%*' -Verb RunAs"
  )
  exit /b
)

rem --- 1. своё окно приложения (Electron): готовится один раз, дальше открывается сразу ---
if not exist "runtime\electron\UniConnect.exe" (
  echo.
  echo Первый запуск: готовлю окно приложения. Нужен интернет, это делается один раз.
  powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0launcher\setup-electron.ps1"
)
if exist "runtime\electron\UniConnect.exe" (
  start "" "runtime\electron\UniConnect.exe" %*
  exit /b 0
)

rem --- 2. запасной вариант: Node.js и окно Edge (только если своё окно подготовить не удалось) ---
echo.
echo Не удалось подготовить своё окно приложения, причина указана выше.
echo Можно открыть UniConnect в окне Edge. Работает так же, но это окно браузера, а не отдельная программа.
choice /c YN /n /m "Открыть в окне Edge? [Y - да, N - выйти]: "
if errorlevel 2 exit /b 1

call :findnode
if defined NODE_FOUND goto node_ok

echo Node.js не найден. Пробую установить автоматически через winget...
where winget >nul 2>&1
if %errorlevel% equ 0 (
  winget install -e --id OpenJS.NodeJS.LTS --silent --accept-package-agreements --accept-source-agreements
  call :findnode
)
if defined NODE_FOUND goto node_ok

echo.
echo Не найден Node.js. Скачайте LTS-версию с https://nodejs.org, установите и запустите этот файл снова.
pause
exit /b 1

:node_ok
echo Запускаю UniConnect...
node app\server.js %*
if errorlevel 1 (
  echo.
  echo Приложение завершилось с ошибкой, код %errorlevel%.
  pause
)
exit /b 0

rem ---------------------------------------------------------------
:findnode
set "NODE_FOUND="
where node >nul 2>&1 && set "NODE_FOUND=1"
if defined NODE_FOUND exit /b 0

rem PATH мог устареть: берём актуальный из реестра (системный + пользовательский)
for /f "delims=" %%P in ('powershell -NoProfile -Command "[Environment]::GetEnvironmentVariable('Path','Machine') + ';' + [Environment]::GetEnvironmentVariable('Path','User')"') do set "PATH=%%P;%PATH%"
where node >nul 2>&1 && set "NODE_FOUND=1"
if defined NODE_FOUND exit /b 0

rem запасной вариант: стандартные папки установки
for %%D in ("%ProgramFiles%\nodejs" "%ProgramFiles(x86)%\nodejs" "%LOCALAPPDATA%\Programs\nodejs") do (
  if exist "%%~D\node.exe" (
    set "PATH=%%~D;%PATH%"
    set "NODE_FOUND=1"
  )
)
exit /b 0
