# Обновление выпущенной 2.0.0: новым установщиком (-New) или её собственной кнопкой «Обновить», которая берёт последний выпуск с GitHub
# (-Published). Меняет Windows, поэтому только для машины GitHub Actions.
param([string]$New, [switch]$Published, [string]$Old = 'https://github.com/parewes/UniConnect/releases/download/v2.0.0/uniconnect-windows-setup.exe')
$ErrorActionPreference = 'Stop'
if (-not $env:GITHUB_ACTIONS) { throw 'только на тестовой машине GitHub' }
$dir = Join-Path $env:LOCALAPPDATA 'Programs\UniConnect'
$bad = @(); $said = @()
function Say($text) { $script:said += $text; Write-Host $text }
function Check($what, $good, $more = '') { if ($good) { Say "OK $what $more" } else { $script:bad += "$what $more"; Say "ПЛОХО $what $more" } }
function Shot($name) {
  Add-Type -AssemblyName System.Windows.Forms, System.Drawing
  $b = [Windows.Forms.Screen]::PrimaryScreen.Bounds; $i = New-Object Drawing.Bitmap $b.Width, $b.Height; $g = [Drawing.Graphics]::FromImage($i)
  $g.CopyFromScreen(0, 0, 0, 0, $i.Size); $i.Save("$PWD\update-$name.png"); $g.Dispose(); $i.Dispose()
}
function Wait-For($seconds, $try) { $end = (Get-Date).AddSeconds($seconds); while ((Get-Date) -lt $end) { try { $r = & $try; if ($r) { return $r } } catch { }; Start-Sleep -Milliseconds 500 }; return $null }
function Ping-App { (Invoke-WebRequest -UseBasicParsing 'http://127.0.0.1:17890/ping' -TimeoutSec 3).Content -match 'vpn-client' }
function Ask($method, $arguments = @()) {
  $page = (Invoke-WebRequest -UseBasicParsing 'http://127.0.0.1:17890/' -TimeoutSec 10).Content
  $token = [regex]::Match($page, 'name="token" content="([0-9a-f]+)"').Groups[1].Value
  $r = Invoke-RestMethod -Method Post 'http://127.0.0.1:17890/api' -Headers @{ 'x-token' = $token } -ContentType 'application/json' -Body (@{ method = $method; args = @($arguments) } | ConvertTo-Json -Depth 12) -TimeoutSec 60
  if ($r.error) { throw "$method`: $($r.error)" }
  $r.ok
}
try {
  Invoke-WebRequest -UseBasicParsing $Old -OutFile old-setup.exe
  $p = Start-Process .\old-setup.exe '/update' -PassThru
  Check 'поставилась 2.0.0' (Wait-For 180 { (Test-Path "$dir\UniConnect.exe") -and (Ping-App) })
  $state = Ask 'getState'
  Check 'это 2.0.0' ($state.version -eq '2.0.0') $state.version
  Ask 'addLinks' @('ss://YWVzLTEyOC1nY206dGVzdA@192.0.2.10:8388#Проверка') | Out-Null
  Ask 'setSettings' @(@{ onboarded = $true; seenNew = '2.0.0'; autoConnect = $false; theme = @{ preset = 'nebula' } }) | Out-Null
  try { Ask 'zapretToggle' @($true) | Out-Null; Say "Zapret 2.0.0 включён: $([bool](Get-Process winws, winws2 -ErrorAction SilentlyContinue))" } catch { Say "Zapret 2.0.0 здесь не включился: $_" }
  # ещё и поставленный отдельно: служба с программой winws.exe, как в известных сборках
  New-Item -ItemType Directory -Force C:\other-zapret | Out-Null
  Copy-Item "$env:SystemRoot\System32\PING.EXE" C:\other-zapret\winws.exe
  sc.exe create zapret binPath= 'C:\other-zapret\winws.exe -t 127.0.0.1' start= auto | Out-Null
  $foreign = Start-Process C:\other-zapret\winws.exe '-t', '127.0.0.1' -PassThru -WindowStyle Hidden
  Start-Sleep 3

  $t = Get-Date
  if ($Published) {
    $found = Wait-For 180 { $x = Ask 'checkUpdate'; if ($x.latest) { $x } else { Start-Sleep 15; $null } } # адрес у машин общий, и GitHub может ответить не сразу
    Check 'кнопка нашла новую версию' ($found.available -and $found.latest -match '2\.1\.0') "$($found.latest), $($found.assetName), $([int]($found.size / 1MB)) МБ"
    Check 'видно, что изменилось' ($found.notes -match 'Новое' -and $found.notes -match 'Обучение') "знаков $($found.notes.Length)"
    try { Ask 'installUpdate' | Out-Null } catch { Say "программа закрылась: $($_.Exception.Message)" }
    Check 'прежняя версия сменилась' (Wait-For 180 { (Ask 'getState').version -ne '2.0.0' }) "за $([int]((Get-Date) - $t).TotalSeconds) с"
  } else {
    $p = Start-Process (Resolve-Path $New) '/update' -PassThru
    Start-Sleep -Milliseconds 1500; Shot 'installer'
    Check 'установщик закрылся сам' ($p.WaitForExit(120000)) "за $([int]((Get-Date) - $t).TotalSeconds) с"
  }
  Check 'новая версия открылась' (Wait-For 60 { Ping-App })
  $now = Wait-For 30 { Ask 'getState' }
  Check 'это 2.1.0' ($now.version -eq '2.1.0') $now.version
  Check 'сервер на месте' (@($now.servers | Where-Object name -match 'Проверка').Count -eq 1) "серверов $(@($now.servers).Count)"
  Check 'тема на месте' ($now.settings.theme.preset -eq 'nebula')
  Check 'покажет «Что нового»' ($now.settings.onboarded -and $now.settings.seenNew -eq '2.0.0')
  Check 'Zapret теперь собственный' ($now.zapret.engine -ne 'old' -and -not (Get-Process winws2 -ErrorAction SilentlyContinue)) $now.zapret.engine
  Check 'три ядра вместо одного' ((Get-ChildItem "$dir\bin\uniconnect-core-*.exe").Count -eq 3 -and -not (Test-Path "$dir\bin\uniconnect-core.exe"))
  $service = Get-CimInstance Win32_Service -Filter "Name='zapret'"
  if ($now.zapret.enabled) { Check 'сторонний Zapret выключен' ($foreign.HasExited -and $service.StartMode -eq 'Manual') $service.StartMode }
  $other = @(Ask 'zapretOthers')
  Check 'сторонний обход найден или выключен' (($service.StartMode -eq 'Manual') -or $other.Count -gt 0) ($other -join ', ')
  if ($other.Count) { Ask 'zapretStopOthers' | Out-Null; Check 'программа выключила его сама' ((Get-CimInstance Win32_Service -Filter "Name='zapret'").StartMode -eq 'Manual') }
  $link = (New-Object -ComObject WScript.Shell).CreateShortcut("$([Environment]::GetFolderPath('Programs'))\UniConnect.lnk")
  Check 'ярлык ведёт в программу' ($link.TargetPath -eq "$dir\UniConnect.exe")
  Check 'в списке программ новая версия' ((Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\UniConnect').DisplayVersion -eq '2.1.0')
  Start-Sleep 8; Shot 'news'
  $log = Get-Content "$dir\config\server.log" -Raw -Encoding UTF8
  Check 'сбоев в журнале нет' ($log -notmatch 'panic|Сбой окна')
} catch { $bad += "$_"; Say "ПЛОХО $_ $($_.ScriptStackTrace)" }
$kind = if ($bad) { 'error' } else { 'notice' }
"::$kind title=update from 2.0.0::" + (($said -join '%0A') -replace "`r|`n", ' ')
if ($bad) { exit 1 }
