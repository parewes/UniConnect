# Готовит окно UniConnect: скачивает Electron один раз и делает из него runtime\electron\UniConnect.exe.
# Запускается сам из "Запустить.bat" и из UniConnect.exe, вручную запускать не нужно.
# Код выхода: 0 - окно готово, 1 - не получилось (причина выведена на экран).
param([switch]$Quiet)
$ErrorActionPreference = 'Stop'
try { [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12 -bor [Net.SecurityProtocolType]::Tls13 } catch { [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12 }
$ProgressPreference = 'SilentlyContinue'
$root = Split-Path -Parent $PSScriptRoot
$ver = '33.2.1'
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'x64' }
$name = "electron-v$ver-win32-$arch.zip"
$dest = Join-Path $root 'runtime\electron'
$exe = Join-Path $dest 'UniConnect.exe'
$zip = Join-Path $env:TEMP $name
$minBytes = 50MB   # настоящий архив около 110 МБ; меньше - это страница с ошибкой, а не Electron

# откуда качать: официальный релиз, затем зеркало (если GitHub у вас закрыт)
$urls = @(
  "https://github.com/electron/electron/releases/download/v$ver/$name",
  "https://npmmirror.com/mirrors/electron/$ver/$name"
)
$curl = Join-Path $env:SystemRoot 'System32\curl.exe'

function Get-Zip([string]$url) {
  if (Test-Path $zip) { Remove-Item $zip -Force -ErrorAction SilentlyContinue }
  if (Test-Path $curl) {
    & $curl -L --fail --retry 3 --retry-delay 2 --connect-timeout 25 -o $zip $url
    if ($LASTEXITCODE -ne 0) { throw "curl завершился с кодом $LASTEXITCODE" }
  } else {
    Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $zip
  }
  if (-not (Test-Path $zip) -or (Get-Item $zip).Length -lt $minBytes) { throw 'скачался неполный файл' }
}

function Expand-Electron {
  if (Test-Path $dest) { Remove-Item $dest -Recurse -Force }
  New-Item -ItemType Directory -Force $dest | Out-Null
  $tar = Join-Path $env:SystemRoot 'System32\tar.exe'
  $done = $false
  if (Test-Path $tar) {   # tar есть в Windows 10 (1803+) и намного быстрее Expand-Archive
    & $tar -xf $zip -C $dest
    $done = ($LASTEXITCODE -eq 0)
  }
  if (-not $done) { Expand-Archive -LiteralPath $zip -DestinationPath $dest -Force }
  Rename-Item (Join-Path $dest 'electron.exe') 'UniConnect.exe'
}

try {
  if (-not (Test-Path $exe)) {
    Write-Host "  Скачиваю окно приложения (Electron $ver, около 110 МБ). Это нужно один раз, подождите..."
    $ok = $false; $errs = @()
    foreach ($u in $urls) {
      try { Write-Host "  Источник: $(([Uri]$u).Host)"; Get-Zip $u; $ok = $true; break }
      catch { $errs += "$(([Uri]$u).Host): $($_.Exception.Message)"; Write-Host "  Не вышло ($($_.Exception.Message)), пробую следующий источник..." }
    }
    if (-not $ok) { throw ("Не удалось скачать Electron. Проверьте интернет и запустите ещё раз.`n  " + ($errs -join "`n  ")) }
    Write-Host '  Распаковываю...'
    Expand-Electron
    Remove-Item $zip -Force -ErrorAction SilentlyContinue
  }

  # оболочка приложения (всегда обновляем)
  $stub = Join-Path $dest 'resources\app'
  New-Item -ItemType Directory -Force $stub | Out-Null
  Copy-Item (Join-Path $PSScriptRoot 'electron-stub\*') $stub -Force

  # имя и иконка в диспетчере задач (необязательно)
  try {
    $rc = Join-Path $env:TEMP 'rcedit-x64.exe'
    if (-not (Test-Path $rc)) { Invoke-WebRequest -UseBasicParsing 'https://github.com/electron/rcedit/releases/download/v2.0.0/rcedit-x64.exe' -OutFile $rc -TimeoutSec 20 }
    & $rc $exe --set-icon (Join-Path $root 'app\assets\icon.ico') --set-version-string FileDescription 'UniConnect' --set-version-string ProductName 'UniConnect' --set-version-string InternalName 'UniConnect' --set-version-string OriginalFilename 'UniConnect.exe'
  } catch { Write-Host '  Иконку в диспетчере задач поставить не удалось (не страшно, у окна иконка есть).' }

  if (-not (Test-Path $exe)) { throw 'после распаковки не найден runtime\electron\UniConnect.exe' }
  Write-Host '  Окно приложения готово.'
  exit 0
} catch {
  Write-Host ''
  Write-Host "  ОШИБКА: $($_.Exception.Message)" -ForegroundColor Red
  if (-not $Quiet) { Write-Host '' }
  exit 1
}
