package app

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Веб-панель в браузере.
//   - «UniConnect» — своя панель (web.html), её раздаёт сервер окна; работает и без подключения.
//   - zashboard, MetaCubeXD, Yacd — сторонние панели поверх Clash API ядра: файлы лежат в runtime/ui/<id>,
//     ядро раздаёт папку runtime/ui по адресу http://127.0.0.1:<порт API>/ui/.

var webPanels = map[string]M{
	"zashboard":  {"name": "zashboard", "url": "https://github.com/Zephyruso/zashboard/releases/latest/download/dist.zip", "hash": true},
	"metacubexd": {"name": "MetaCubeXD", "url": "https://github.com/MetaCubeX/metacubexd/archive/refs/heads/gh-pages.zip", "hash": true},
	"yacd":       {"name": "Yacd", "url": "https://github.com/MetaCubeX/Yacd-meta/archive/refs/heads/gh-pages.zip", "hash": false},
}

// Заглушка в корне папки: если папка пустая, ядро попыталось бы само скачать свою панель
const uiPlaceholder = `<!doctype html><meta charset="utf-8"><title>UniConnect</title><body style="font:16px system-ui;background:#0f1014;color:#e8eaf0;padding:40px">Откройте веб-панель из UniConnect: кнопка «Веб-панель» слева.</body>`

func (b *Backend) uiDir() string { return filepath.Join(b.core.Dir, "ui") }

func (b *Backend) ensureUIRoot() string {
	dir := b.uiDir()
	_ = os.MkdirAll(dir, 0o755)
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte(uiPlaceholder), 0o644)
	}
	return dir
}

// findIndexDir — где в распакованном архиве лежит index.html (gh-pages распаковываются в подпапку)
func findIndexDir(dir string, depth int) string {
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err == nil {
		return dir
	}
	if depth <= 0 {
		return ""
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() {
			if r := findIndexDir(filepath.Join(dir, e.Name()), depth-1); r != "" {
				return r
			}
		}
	}
	return ""
}

func (b *Backend) installPanel(id string, force bool) error {
	p := webPanels[id]
	if p == nil {
		return errors.New("Неизвестная веб-панель")
	}
	ui := b.ensureUIRoot()
	dest := filepath.Join(ui, id)
	if _, err := os.Stat(filepath.Join(dest, "index.html")); err == nil && !force {
		return nil
	}
	tmp, zipFile := filepath.Join(ui, "."+id+"-tmp"), filepath.Join(ui, "."+id+".zip")
	_ = os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	defer os.Remove(zipFile)
	b.Log("Веб-панель: скачиваю " + Str(p["name"]) + "…")
	fail := func(err error) error {
		return fmt.Errorf("Не удалось скачать веб-панель %s: %v. Проверьте интернет и попробуйте ещё раз.", Str(p["name"]), err)
	}
	if err := download(Str(p["url"]), zipFile); err != nil {
		return fail(err)
	}
	if err := unzipTo(zipFile, tmp); err != nil {
		return fail(err)
	}
	src := findIndexDir(tmp, 3)
	if src == "" {
		return fail(errors.New("в архиве нет index.html"))
	}
	_ = os.RemoveAll(dest)
	if err := os.Rename(src, dest); err != nil {
		return fail(err)
	}
	b.Log("Веб-панель " + Str(p["name"]) + " готова.")
	return nil
}

// WebPanel(id) — адрес панели. Для своей панели адрес строит окно (тот же сервер, что у окна).
func (b *Backend) WebPanel(id string) (M, error) {
	if id == "" {
		id = OrS(Str(b.settings()["webPanel"]), "uniconnect")
	}
	if id == "uniconnect" {
		return M{"builtin": true, "path": "/web.html", "name": "UniConnect"}, nil
	}
	p := webPanels[id]
	if p == nil {
		return nil, errors.New("Неизвестная веб-панель")
	}
	b.mu.Lock()
	api := CopyM(b.apiInfo)
	on := Str(b.status["state"]) == "on"
	b.mu.Unlock()
	if !on || api == nil || Int(api["apiPort"]) == 0 {
		return nil, errors.New("Сначала подключитесь: панель " + Str(p["name"]) + " показывает работу ядра, пока оно запущено. Своя панель UniConnect работает всегда.")
	}
	if err := b.installPanel(id, false); err != nil {
		return nil, err
	}
	port := Int(api["apiPort"])
	q := url.Values{"hostname": {"127.0.0.1"}, "port": {fmt.Sprint(port)}, "secret": {Str(api["secret"])}}.Encode()
	base := fmt.Sprintf("http://127.0.0.1:%d/ui/%s/", port, id)
	if Truthy(p["hash"]) {
		return M{"url": base + "#/setup?" + q, "name": p["name"]}, nil
	}
	return M{"url": base + "?" + q, "name": p["name"]}, nil
}

func (b *Backend) UpdateWebPanel(id string) (M, error) {
	if id == "" {
		id = Str(b.settings()["webPanel"])
	}
	if id == "uniconnect" || id == "" {
		return M{"name": "UniConnect"}, nil // своя панель обновляется вместе с программой
	}
	if err := b.installPanel(id, true); err != nil {
		return nil, err
	}
	return M{"name": webPanels[id]["name"]}, nil
}

// OpenExternal — ссылку в обычном браузере (а не во встроенном окне WebView2).
func (b *Backend) OpenExternal(link string) error {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "tg") {
		return errors.New("Можно открывать только ссылки http, https и tg")
	}
	local := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"
	if u.Scheme == "http" && !local { // внешние ссылки — только https; http — только свои локальные страницы
		return errors.New("Небезопасная ссылка")
	}
	return openURL(u.String())
}

// CloseConnection(id) — закрыть соединение в ядре ("" — все).
func (b *Backend) CloseConnection(id string) error {
	b.mu.Lock()
	api := CopyM(b.apiInfo)
	b.mu.Unlock()
	if api == nil || Int(api["apiPort"]) == 0 {
		return errors.New("Ядро не запущено")
	}
	p := "/connections"
	if id != "" {
		p += "/" + url.PathEscape(id)
	}
	req, _ := http.NewRequest("DELETE", fmt.Sprintf("http://127.0.0.1:%d%s", Int(api["apiPort"]), p), nil)
	req.Header.Set("Authorization", "Bearer "+Str(api["secret"]))
	res, err := (&http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}).Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	return nil
}
