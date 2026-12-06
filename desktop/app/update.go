package app

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Обновления с GitHub: программа смотрит последний выпуск parewes/UniConnect, сравнивает версию,
// по кнопке (или сама, если включено) скачивает установщик и запускает его в режиме /update —
// он закрывает UniConnect, заменяет файлы (серверы и настройки остаются) и открывает новую версию.

const updateRepo = "parewes/UniConnect"

// QuitApp — выйти из программы (задаёт main): нужен, чтобы установщик обновления заменил файлы.
var QuitApp func()

type updater struct {
	mu      sync.Mutex
	info    M // current, latest, available, notes, url, asset, size, checkedAt, error, none
	busy    bool
	ready   string // путь к скачанному установщику
	prog    float64
	started bool
}

var reVer = regexp.MustCompile(`(\d+)(?:\.(\d+))?(?:\.(\d+))?`)

// cmpVer: -1, 0, 1 (1.2.10 > 1.2.9; «v» и хвосты вроде «-beta» не мешают)
func cmpVer(a, b string) int {
	pa, pb := reVer.FindStringSubmatch(a), reVer.FindStringSubmatch(b)
	for i := 1; i <= 3; i++ {
		var x, y int
		if pa != nil {
			x, _ = strconv.Atoi(pa[i])
		}
		if pb != nil {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func (b *Backend) updateCfg() M {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Merge(M{"auto": true, "autoInstall": false}, Obj(b.settings()["updates"]))
}

// updateClient: через VPN, если он включён в режиме прокси (GitHub бывает недоступен напрямую), иначе обычный
func (b *Backend) updateClient(timeout time.Duration, viaProxy bool) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if viaProxy {
		b.mu.Lock()
		port, on := b.httpPort, Str(b.status["state"]) == "on"
		b.mu.Unlock()
		if on && port > 0 {
			u, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{Timeout: timeout, Transport: tr}
}

func (b *Backend) ghGet(ctx context.Context, rawURL string, timeout time.Duration) (*http.Response, error) {
	var last error
	for _, via := range []bool{true, false} {
		req, _ := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
		req.Header.Set("User-Agent", "UniConnect/"+Version)
		req.Header.Set("Accept", "application/vnd.github+json")
		r, err := b.updateClient(timeout, via).Do(req)
		if err == nil {
			return r, nil
		}
		last = err
	}
	return nil, last
}

func (b *Backend) updatePublic() M {
	u := &b.upd
	u.mu.Lock()
	defer u.mu.Unlock()
	out := Merge(M{"current": Version}, u.info)
	out["busy"], out["ready"], out["progress"] = u.busy, u.ready != "", u.prog
	return out
}

func (b *Backend) emitUpdate() {
	b.Emit("update", b.updatePublic())
}

// CheckUpdate — последний выпуск на GitHub.
func (b *Backend) CheckUpdate() (M, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	info := M{"checkedAt": time.Now().UnixMilli()}
	r, err := b.ghGet(ctx, "https://api.github.com/repos/"+updateRepo+"/releases/latest", 15*time.Second)
	if err != nil {
		info["error"] = "нет связи с GitHub"
	} else {
		defer r.Body.Close()
		switch {
		case r.StatusCode == 404:
			info["none"] = true // выпусков ещё нет
		case r.StatusCode == 429 || r.StatusCode == 403 && r.Header.Get("X-RateLimit-Remaining") == "0":
			info["error"] = "GitHub временно ограничил проверки, попробуйте позже"
		case r.StatusCode != 200:
			info["error"] = fmt.Sprintf("GitHub ответил %d", r.StatusCode)
		default:
			var rel struct {
				Tag    string `json:"tag_name"`
				Name   string `json:"name"`
				Body   string `json:"body"`
				URL    string `json:"html_url"`
				Date   string `json:"published_at"`
				Assets []struct {
					Name string `json:"name"`
					Size int64  `json:"size"`
					URL  string `json:"browser_download_url"`
				} `json:"assets"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&rel); err != nil {
				info["error"] = "не понял ответ GitHub"
				break
			}
			latest := strings.TrimPrefix(strings.TrimSpace(rel.Tag), "v")
			info["latest"], info["notes"], info["url"], info["date"], info["title"] = latest, trimNotes(rel.Body), rel.URL, rel.Date, rel.Name
			info["available"] = cmpVer(latest, Version) > 0
			// установщик: *setup*.exe, иначе архив, где он лежит
			score := func(n string) int {
				n = strings.ToLower(n)
				// архитектура: на ARM64 берём сборку arm64, на x64 — не arm64 (в имени «arm64»/«aarch64»)
				isArm := strings.Contains(n, "arm64") || strings.Contains(n, "aarch64")
				if isArm != (runtime.GOARCH == "arm64") {
					return 0
				}
				switch {
				case strings.HasSuffix(n, ".exe") && strings.Contains(n, "setup"):
					return 3
				case strings.HasSuffix(n, ".zip") && strings.Contains(n, "windows"):
					return 2
				case strings.HasSuffix(n, ".zip") && !strings.Contains(n, "android") && !strings.Contains(n, "linux") && !strings.Contains(n, "mac"):
					return 1
				}
				return 0
			}
			best := 0
			for _, a := range rel.Assets {
				if n := strings.ToLower(a.Name); n == "sha256sums" || n == "sha256sums.txt" || n == "checksums.txt" {
					info["sums"] = a.URL
				}
				if s := score(a.Name); s > best {
					best = s
					info["asset"], info["assetName"], info["size"] = a.URL, a.Name, a.Size
				}
			}
		}
	}
	u := &b.upd
	u.mu.Lock()
	prev := Str(u.info["latest"])
	if info["error"] != nil && u.info["latest"] != nil { // ошибка сети не стирает уже найденное обновление
		for _, k := range []string{"latest", "notes", "url", "date", "title", "available", "asset", "assetName", "size", "sums"} {
			info[k] = u.info[k]
		}
	}
	if Str(info["latest"]) != prev {
		u.ready, u.prog = "", 0
	}
	u.info = info
	u.mu.Unlock()
	if Truthy(info["available"]) && Str(info["latest"]) != prev {
		b.Log(fmt.Sprintf("Обновление: на GitHub вышла версия %s (у вас %s).", info["latest"], Version))
	}
	b.emitUpdate()
	return b.updatePublic(), nil
}

func trimNotes(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r", ""))
	if r := []rune(s); len(r) > 1500 {
		s = string(r[:1500]) + "…"
	}
	return s
}

// updateTick — проверка при запуске и раз в 6 часов; уведомление и (если включено) установка сама.
func (b *Backend) updateTick(first bool) {
	if !Truthy(b.updateCfg()["auto"]) {
		return
	}
	b.upd.mu.Lock()
	known := Str(b.upd.info["latest"])
	b.upd.mu.Unlock()
	info, _ := b.CheckUpdate()
	if !Truthy(info["available"]) {
		return
	}
	if Str(info["latest"]) != known || first {
		b.notice("Доступно обновление", fmt.Sprintf("UniConnect %s вышел на GitHub. Настройки → Обновления: «Скачать и установить».", info["latest"]))
	}
	if Truthy(b.updateCfg()["autoInstall"]) {
		b.mu.Lock()
		busy := Str(b.status["state"]) == "on" || Str(b.status["state"]) == "connecting" || b.gameMode.Load() // не мешаем играм
		b.mu.Unlock()
		if _, err := b.downloadUpdate(); err != nil {
			b.Log("Обновление не скачалось: " + err.Error())
			return
		}
		if busy {
			b.notice("Обновление скачано", fmt.Sprintf("UniConnect %s установится, когда вы отключите VPN, или нажмите «Установить» в настройках.", info["latest"]))
			b.upd.mu.Lock()
			b.upd.started = false
			b.upd.mu.Unlock()
			return
		}
		_, _ = b.InstallUpdate()
	}
}

// downloadUpdate скачивает установщик (с прогрессом) и возвращает путь к setup.exe.
func (b *Backend) downloadUpdate() (string, error) {
	u := &b.upd
	u.mu.Lock()
	if u.ready != "" {
		if _, err := os.Stat(u.ready); err == nil {
			p := u.ready
			u.mu.Unlock()
			return p, nil
		}
		u.ready = ""
	}
	if u.busy {
		u.mu.Unlock()
		return "", errors.New("обновление уже скачивается")
	}
	asset, name, ver, sums := Str(u.info["asset"]), Str(u.info["assetName"]), Str(u.info["latest"]), Str(u.info["sums"])
	if !Truthy(u.info["available"]) {
		u.mu.Unlock()
		return "", errors.New("новой версии нет")
	}
	if asset == "" {
		u.mu.Unlock()
		return "", errors.New("в выпуске на GitHub нет установщика для Windows")
	}
	u.busy, u.prog = true, 0
	u.mu.Unlock()
	b.emitUpdate()
	defer func() {
		u.mu.Lock()
		u.busy = false
		u.mu.Unlock()
		b.emitUpdate()
	}()
	dir := filepath.Join(os.TempDir(), "UniConnect-update", ver)
	_ = os.MkdirAll(dir, 0o755)
	dst := filepath.Join(dir, filepath.Base(name))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	b.Log(fmt.Sprintf("Обновление: скачиваю %s…", name))
	r, err := b.ghGet(ctx, asset, 0)
	if err != nil {
		return "", errors.New("нет связи с GitHub")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", fmt.Errorf("GitHub ответил %d", r.StatusCode)
	}
	f, err := os.Create(dst + ".part")
	if err != nil {
		return "", err
	}
	total := r.ContentLength
	hash := sha256.New()
	var got int64
	last := time.Time{}
	buf := make([]byte, 256<<10)
	for {
		n, rerr := r.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return "", werr
			}
			hash.Write(buf[:n])
			got += int64(n)
			if total > 0 && time.Since(last) > 250*time.Millisecond {
				last = time.Now()
				u.mu.Lock()
				u.prog = float64(got) / float64(total)
				u.mu.Unlock()
				b.emitUpdate()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return "", errors.New("загрузка оборвалась, попробуйте ещё раз")
		}
	}
	f.Close()
	if total > 0 && got != total {
		return "", errors.New("файл скачался не целиком")
	}
	// контрольная сумма из SHA256SUMS выпуска (если она там есть)
	if sums != "" {
		if want := b.releaseSum(ctx, sums, name); want != "" {
			if got := hex.EncodeToString(hash.Sum(nil)); !strings.EqualFold(got, want) {
				_ = os.Remove(dst + ".part")
				return "", errors.New("контрольная сумма не совпала: файл повреждён или подменён, установка отменена")
			}
			b.Log("Обновление: контрольная сумма SHA-256 совпала.")
		}
	}
	_ = os.Remove(dst)
	if err := os.Rename(dst+".part", dst); err != nil {
		return "", err
	}
	exe := dst
	if strings.HasSuffix(strings.ToLower(dst), ".zip") {
		if exe, err = unzipSetup(dst, dir); err != nil {
			return "", err
		}
	}
	u.mu.Lock()
	u.ready, u.prog = exe, 1
	u.mu.Unlock()
	b.Log("Обновление скачано: " + filepath.Base(exe))
	return exe, nil
}

// releaseSum — SHA-256 файла name из списка «<hash>  <имя>» (формат sha256sum).
func (b *Backend) releaseSum(ctx context.Context, sumsURL, name string) string {
	r, err := b.ghGet(ctx, sumsURL, 20*time.Second)
	if err != nil {
		return ""
	}
	defer r.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	for _, ln := range strings.Split(string(data), "\n") {
		f := strings.Fields(ln)
		if len(f) >= 2 && len(f[0]) == 64 && strings.EqualFold(strings.TrimPrefix(f[len(f)-1], "*"), name) {
			return f[0]
		}
	}
	return ""
}

func unzipSetup(zipPath, dir string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", errors.New("архив обновления повреждён")
	}
	defer zr.Close()
	for _, f := range zr.File {
		n := strings.ToLower(filepath.Base(f.Name))
		if !strings.HasSuffix(n, ".exe") || !strings.Contains(n, "setup") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		out := filepath.Join(dir, filepath.Base(f.Name))
		w, err := os.Create(out)
		if err != nil {
			rc.Close()
			return "", err
		}
		_, err = io.Copy(w, io.LimitReader(rc, 512<<20))
		rc.Close()
		w.Close()
		if err != nil {
			return "", err
		}
		return out, nil
	}
	return "", errors.New("в архиве нет установщика (…setup.exe)")
}

// InstallUpdate: скачать (если ещё нет) и запустить установщик в режиме обновления; программа закроется сама.
func (b *Backend) InstallUpdate() (M, error) {
	if !isWindows {
		u := b.updatePublic()
		if s := Str(u["url"]); s != "" {
			_ = openURL(s)
		}
		return M{"started": false, "opened": true}, nil
	}
	exe, err := b.downloadUpdate()
	if err != nil {
		return nil, err
	}
	b.upd.mu.Lock()
	if b.upd.started {
		b.upd.mu.Unlock()
		return M{"started": true}, nil
	}
	b.upd.started = true
	b.upd.mu.Unlock()
	// До запуска установщика сами выключаем Zapret и VPN: иначе winws, драйвер WinDivert и ядро держат файлы,
	// а принудительное закрытие оставило бы системный прокси и блокировки. Настройки не меняются:
	// новая версия включит Zapret снова.
	b.Log("Обновление: выключаю Zapret и VPN, чтобы файлы не были заняты…")
	b.zapret.Shutdown()
	b.Disconnect()
	cmd := exec.Command(exe, "/update")
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		b.upd.mu.Lock()
		b.upd.started = false
		b.upd.mu.Unlock()
		b.zapret.SyncWatch() // установщик не запустился — возвращаем Zapret
		return nil, fmt.Errorf("не удалось запустить установщик: %w", err)
	}
	b.Log("Обновление: установщик запущен, UniConnect закроется и откроется уже новой версией.")
	time.AfterFunc(900*time.Millisecond, func() {
		if QuitApp != nil {
			QuitApp()
		}
	})
	return M{"started": true}, nil
}
