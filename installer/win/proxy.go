//go:build windows

package win

// ProxyBack — скрипт PowerShell: вернуть прокси, который закрытая установщиком программа оставила в параметрах Windows. Она
// записывает в state.json, что стояло до неё (proxyPrev) и что поставила сама (proxySet). Чужой прокси не трогаем.
// dir — папка программы; настройки лежат в ней или в %APPDATA%\UniConnect.
func ProxyBack(dir string) string {
	return `foreach ($st in (Join-Path ` + PSQuote(dir) + ` 'config\state.json'), (Join-Path $env:APPDATA 'UniConnect\config\state.json')) {
  try {
    if (-not (Test-Path $st)) { continue }
    $j = Get-Content $st -Raw -Encoding UTF8 | ConvertFrom-Json
    if (-not $j.proxyOwned) { continue }
    $k = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings'
    $cur = Get-ItemProperty $k
    if ($j.proxySet.server) { if ($cur.ProxyServer -ne $j.proxySet.server) { continue } }
    elseif ($cur.ProxyServer -notmatch '^(127\.0\.0\.1|localhost):') { continue }
    Set-ItemProperty $k -Name ProxyEnable -Value 0 -Type DWord
    if ($j.proxyPrev) {
      foreach ($x in @{ ProxyServer = $j.proxyPrev.server; ProxyOverride = $j.proxyPrev.override }.GetEnumerator()) {
        if ($x.Value) { Set-ItemProperty $k -Name $x.Key -Value $x.Value } else { Remove-ItemProperty $k -Name $x.Key -ErrorAction SilentlyContinue }
      }
      if ($cur.ProxyEnable -and $j.proxyPrev.enable) { Set-ItemProperty $k -Name ProxyEnable -Value 1 -Type DWord }
    }
  } catch {}
}
Remove-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\RunOnce' -Name UniConnectProxy -ErrorAction SilentlyContinue
`
}
