package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Кнопка «Обновить»: программа находит новый выпуск, берёт установщик своей архитектуры, а не соседний файл, и сверяет
// сумму. GitHub здесь подставной, на этом же компьютере. UNICONNECT_RELEASE=<папка dist/release> — проверить на файлах
// настоящей сборки. Сам установщик не запускается.
func TestUpdateButton(t *testing.T) {
	files := map[string][]byte{}
	if dir := os.Getenv("UNICONNECT_RELEASE"); dir != "" {
		list, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range list {
			if files[f.Name()], err = os.ReadFile(filepath.Join(dir, f.Name())); err != nil {
				t.Fatal(err)
			}
		}
	} else {
		sums := ""
		for _, n := range []string{"UniConnect-9.0.0-linux-x64.tar.gz", "UniConnect-9.0.0-macos-arm64.tar.gz", "UniConnect-9.0.0-windows-arm64.zip", "UniConnect-9.0.0-windows-x64.zip",
			"uniconnect-windows-arm64-setup.exe", "uniconnect-windows-setup.exe"} {
			files[n] = []byte("файл " + n)
			sums += fmt.Sprintf("%x  %s\n", sha256.Sum256(files[n]), n)
		}
		files["SHA256SUMS"] = []byte(sums)
	}
	tag, spoil := "v9.0.0", false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/"+updateRepo+"/releases/latest" {
			var assets L
			for n, data := range files {
				assets = append(assets, M{"name": n, "size": len(data), "browser_download_url": "https://github.com/" + updateRepo + "/releases/download/" + tag + "/" + n})
			}
			_ = json.NewEncoder(w).Encode(M{"tag_name": tag, "name": "UniConnect", "body": "Что нового", "assets": assets})
			return
		}
		name := filepath.Base(r.URL.Path)
		data, ok := files[name]
		if !ok {
			t.Errorf("неожиданный запрос %s", r.URL)
			w.WriteHeader(404)
			return
		}
		if spoil && name != "SHA256SUMS" {
			data = append([]byte("подмена"), data...)
		}
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	defer func(rt http.RoundTripper) { http.DefaultTransport = rt }(http.DefaultTransport)
	http.DefaultTransport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // любой адрес — подставной сервер
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
		}}
	for _, k := range []string{"TEMP", "TMP", "TMPDIR"} {
		t.Setenv(k, t.TempDir())
	}
	fresh := func() *Backend {
		dir := t.TempDir()
		return &Backend{DataDir: dir, core: &Core{Dir: dir}, Emit: func(string, any) {}, status: M{"state": "off"}, state: M{"settings": defaultSettings()}}
	}

	want := map[bool]string{true: "uniconnect-windows-arm64-setup.exe", false: "uniconnect-windows-setup.exe"}[runtime.GOARCH == "arm64"]
	b := fresh()
	info, _ := b.CheckUpdate()
	if !Truthy(info["available"]) || Str(info["assetName"]) != want || Str(info["sums"]) == "" {
		t.Fatalf("обновление не найдено или выбран не тот файл: %v", info)
	}
	exe, err := b.downloadUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); filepath.Base(exe) != want || !bytes.Equal(got, files[want]) {
		t.Errorf("скачано не то: %s", exe)
	}

	b, spoil = fresh(), true
	_, _ = b.CheckUpdate()
	if _, err := b.downloadUpdate(); err == nil || !strings.Contains(err.Error(), "контрольная сумма") {
		t.Errorf("подменённый файл принят: %v", err)
	}

	for _, same := range []string{"v" + Version, "v1.0.0"} {
		tag = same
		b = fresh()
		if info, _ := b.CheckUpdate(); Truthy(info["available"]) {
			t.Errorf("%s предложена как обновление для %s", same, Version)
		}
	}
}
