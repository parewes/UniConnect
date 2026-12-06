# Сборка UniConnect (Go) для всех систем из Windows: то же, что build-all.sh.
#   .\build-all.ps1                                   # всё
#   .\build-all.ps1 -Targets windows/amd64,linux/arm64
# Результат — dist\release\UniConnect-<версия>-<система>-<архитектура>.zip (Windows) или .tar.gz (Linux, macOS).
param(
  [string[]]$Targets = @('windows/amd64', 'windows/arm64', 'linux/amd64', 'linux/arm64', 'darwin/amd64', 'darwin/arm64'),
  [string]$CoreSrc = (Join-Path $PSScriptRoot '..\..\uniconnect-core')
)
$ErrorActionPreference = 'Stop'
$Targets = @($Targets | ForEach-Object { $_ -split '[,\s]+' } | Where-Object { $_ })   # терпим «a,b» одной строкой (запуск через -File)
$here = $PSScriptRoot
$root = (Resolve-Path (Join-Path $here '..')).Path
$CoreSrc = (Resolve-Path $CoreSrc).Path
$ver = [regex]::Match((Get-Content (Join-Path $here 'app\backend.go') -Raw), 'Version = "([^"]*)"').Groups[1].Value
$out = Join-Path $here 'dist\release'
$goapp = Join-Path $here 'cmd\uniconnect'
$work = Join-Path ([IO.Path]::GetTempPath()) ("uc-build-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force $out, $work | Out-Null

function Run($exe, $argv) { & $exe @argv; if ($LASTEXITCODE -ne 0) { throw "$exe $($argv -join ' ') завершилась с кодом $LASTEXITCODE" } }

Write-Host '== окно: файлы интерфейса из app\renderer'
$web = Join-Path $goapp 'web'
Get-ChildItem $web -Force | Where-Object Name -ne '.keep' | Remove-Item -Recurse -Force
Copy-Item (Join-Path $root 'app\renderer\*') $web -Recurse -Force
New-Item -ItemType Directory -Force (Join-Path $web 'assets') | Out-Null
Copy-Item (Join-Path $root 'app\assets\*') (Join-Path $web 'assets') -Force

Write-Host "== ресурсы Windows (значок, права администратора, версия) $ver"
Push-Location (Join-Path $root 'installer')
foreach ($a in 'amd64', 'arm64') {
  Run go @('run', './tools/winres', '-arch', $a, '-ico', (Join-Path $root 'app\assets\icon.ico'), '-manifest', (Join-Path $goapp 'uniconnect.manifest'),
    '-desc', 'UniConnect', '-file', 'UniConnect', '-version', $ver, '-o', (Join-Path $goapp "rsrc_windows_$a.syso"))
}
Pop-Location

$tags = (Get-Content (Join-Path $CoreSrc 'BUILD_TAGS') -Raw).Trim()
$ldf = (Get-Content (Join-Path $CoreSrc 'BUILD_LDFLAGS') -Raw).Trim()
if ($env:CORE_VER) { $ldf = $ldf -replace 'CoreVersion=\S+', "CoreVersion=$($env:CORE_VER)" }
$env:CGO_ENABLED = '0'

foreach ($t in $Targets) {
  $os, $arch = $t.Split('/')
  $name = if ($os -eq 'darwin') { "macos-$arch" } else { "$os-$arch" }
  $name = $name -replace 'amd64', 'x64'
  $ext = if ($os -eq 'windows') { '.exe' } else { '' }
  $ldx = if ($os -eq 'windows') { '-s -w -H windowsgui' } else { '-s -w' }
  Write-Host "== $t"
  $d = Join-Path $work "$($t.Replace('/', '-'))\UniConnect"
  New-Item -ItemType Directory -Force (Join-Path $d 'bin'), (Join-Path $d 'config'), (Join-Path $d 'runtime') | Out-Null
  New-Item -ItemType File (Join-Path $d 'config\.keep'), (Join-Path $d 'runtime\.keep') | Out-Null
  $env:GOOS = $os; $env:GOARCH = $arch
  Push-Location $here
  Run go @('build', '-trimpath', '-ldflags', $ldx, '-o', (Join-Path $d "UniConnect$ext"), './cmd/uniconnect')
  Pop-Location
  Push-Location $CoreSrc
  $ctags = $tags
  if ($os -eq 'windows') {
    # NaiveProxy: libcronet вшит сжатым и распаковывается при первом использовании
    $gz = "unicore/libcronet_${os}_${arch}.dll.gz"
    if (-not (Test-Path $gz)) {
      # генератор запускается на этой машине, поэтому GOOS/GOARCH цели на время снимаем (целевая система задана ключами)
      $tOS, $tArch = $env:GOOS, $env:GOARCH; Remove-Item Env:GOOS, Env:GOARCH
      try { Run go @('run', './internal/gencronet', '-goos', $os, '-goarch', $arch, '-out', $gz) } catch { Write-Warning "libcronet для $t не собран: NaiveProxy в этой сборке не будет" }
      $env:GOOS, $env:GOARCH = $tOS, $tArch
    }
    if (Test-Path $gz) { $ctags = "$tags,with_naive_outbound,with_purego" }
  }
  Run go @('build', '-trimpath', '-tags', $ctags, '-ldflags', $ldf, '-o', (Join-Path $d "bin\uniconnect-core$ext"), '.')
  Pop-Location
  Remove-Item Env:GOOS, Env:GOARCH
  $readme = Join-Path $root 'desktop\dist\UniConnect\README.txt'
  if (Test-Path $readme) { Copy-Item $readme (Join-Path $d 'README.txt') } else { Copy-Item (Join-Path $root 'README.md') (Join-Path $d 'README.txt') }
  # Zapret (winws2 + WinDivert): драйвер WinDivert есть только для x64
  # (папка zapret2-v1.0.8 в репозитории — исходники и документация проекта, в сборку не нужны)
  if ($t -eq 'windows/amd64') {
    New-Item -ItemType Directory -Force (Join-Path $d 'zapret') | Out-Null
    Copy-Item (Join-Path $root 'zapret\*') (Join-Path $d 'zapret') -Recurse -Exclude 'zapret2-v1.0.8'
  }
  # наборы правил маршрутизации, чтобы режим «Правила» работал сразу, без скачивания
  $rs = if ($env:RULESETS_DIR) { $env:RULESETS_DIR } else { Join-Path $root 'desktop\rulesets' }
  if (Test-Path $rs) { New-Item -ItemType Directory -Force (Join-Path $d 'runtime\rulesets') | Out-Null; Copy-Item (Join-Path $rs '*') (Join-Path $d 'runtime\rulesets') -Force }
  $base = "UniConnect-$ver-$name"
  $parent = Split-Path $d -Parent
  if ($os -eq 'windows') {
    $zip = Join-Path $out "$base.zip"; Remove-Item $zip -ErrorAction SilentlyContinue
    Run tar @('-a', '-c', '-f', $zip, '-C', $parent, 'UniConnect')   # bsdtar: zip с прямыми слэшами в путях
  } else {
    # свой упаковщик: tar.exe в Windows не ставит бит запуска (0755) на UniConnect и ядро
    Push-Location (Join-Path $root 'installer')
    Run go @('run', './tools/mktar', '-dir', $parent, '-o', (Join-Path $out "$base.tar.gz"))
    Pop-Location
  }
}

Write-Host '== установщики Windows (setup.exe): x64 и ARM64'
foreach ($a in 'amd64', 'arm64') {
  if ($Targets -notcontains "windows/$a") { continue }
  $parent = Join-Path $work "windows-$a"
  $payload = Join-Path $root 'installer\setup\payload.zip'
  Remove-Item $payload -ErrorAction SilentlyContinue
  Run tar @('-a', '-c', '-f', $payload, '-C', $parent, 'UniConnect')
  # x64 держит прежнее имя: так его находит автообновление уже установленных версий; ARM64 — отдельный файл
  $setup = if ($a -eq 'arm64') { 'uniconnect-windows-arm64-setup.exe' } else { 'uniconnect-windows-setup.exe' }
  Push-Location (Join-Path $root 'installer')
  # без этих ресурсов установщик запускается без прав администратора и не может закрыть работающий UniConnect
  Run go @('run', './tools/winres', '-arch', $a, '-ico', (Join-Path $root 'app\assets\icon.ico'), '-manifest', 'setup.manifest', '-desc', 'UniConnect Setup', '-file', 'uniconnect-windows-setup', '-version', $ver, '-o', "setup\rsrc_windows_$a.syso")
  $env:GOOS = 'windows'; $env:GOARCH = $a
  Run go @('build', '-trimpath', '-ldflags', "-H windowsgui -s -w -X main.version=$ver", '-o', (Join-Path $out $setup), './setup')
  Pop-Location
  Remove-Item Env:GOOS, Env:GOARCH
  Remove-Item $payload
}
Remove-Item Env:CGO_ENABLED
Remove-Item $work -Recurse -Force

Push-Location $out
$sums = foreach ($f in (Get-ChildItem -File | Where-Object { $_.Name -match '\.(zip|tar\.gz|exe)$' } | Sort-Object { $_.Name -notlike 'uniconnect-windows-setup.exe' }, Name)) {
  "$((Get-FileHash $f.Name -Algorithm SHA256).Hash.ToLower())  $($f.Name)"
}
[IO.File]::WriteAllLines((Join-Path $out 'SHA256SUMS'), $sums, (New-Object Text.UTF8Encoding $false))
$sums
Pop-Location
Write-Host "Готово: $out"
