package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func voiceIPs(t *testing.T, file string) []string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var v M
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return StrList(Obj(Arr(v["rules"])[0])["ip_cidr"])
}

func TestVoiceRules(t *testing.T) {
	if _, made, n, err := voiceRules(voiceSeed); err != nil || n < 500 || made.IsZero() {
		t.Fatalf("список в программе: %d адресов, дата %v, %v", n, made, err)
	}
	c := &Core{Dir: t.TempDir()}
	n, err := c.saveVoice([]byte(`{"prefixes":[{"ipv4Prefix":"20.1.2.3/32"},{"ipv4Prefix":"20.1.2.3/32"},{"ipv6Prefix":"2603:1000::/48"},{"ipv4Prefix":"0.0.0.0/0"},{"ipv4Prefix":"8.0.0.0/8"},{"ipv4Prefix":"192.168.1.0/24"},{"ipv4Prefix":"127.0.0.1/32"},{"ipv6Prefix":"::/0"},{"ipv4Prefix":"мусор"}]}`), time.Now())
	if err != nil || n != 2 || strings.Join(voiceIPs(t, c.voiceFile()), " ") != "20.1.2.3/32 2603:1000::/48" {
		t.Errorf("отбор адресов: %d %v", n, err)
	}
	for _, bad := range []string{"<html>403</html>", `{"prefixes":[]}`, `{"prefixes":[{"ipv4Prefix":"0.0.0.0/0"}]}`} {
		if _, err := c.saveVoice([]byte(bad), time.Now()); err == nil {
			t.Errorf("принят негодный список %s", bad)
		}
	}
	if len(voiceIPs(t, c.voiceFile())) != 2 {
		t.Error("негодный ответ испортил прежний список")
	}
}

func TestVoiceEnsure(t *testing.T) {
	c := &Core{Dir: t.TempDir()}
	need := []M{{"tag": "geoip-openai-voice", "kind": "geoip", "name": "openai-voice", "file": VoiceSetFile}}
	ready := func() bool {
		return c.EnsureRuleSets(need, func(string) { t.Error("список не должен скачиваться") })["geoip-openai-voice"]
	}
	if !ready() || len(voiceIPs(t, c.voiceFile())) < 500 {
		t.Fatal("список не создан из копии в программе")
	}
	if _, err := c.saveVoice([]byte(`{"prefixes":[{"ipv4Prefix":"20.1.2.3/32"}]}`), time.Now()); err != nil {
		t.Fatal(err)
	}
	if !ready() || len(voiceIPs(t, c.voiceFile())) != 1 {
		t.Error("свежий список затёрт копией из программы")
	}
	old := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	_ = os.Chtimes(c.voiceFile(), old, old)
	if !ready() || len(voiceIPs(t, c.voiceFile())) < 500 {
		t.Error("в новой программе список новее, а остался старый")
	}
}

// Обновление идёт только через порт ядра и только когда ChatGPT включён в наборах.
func TestVoiceTick(t *testing.T) {
	defer func(u string) { voiceURL = u }(voiceURL)
	voiceURL = "http://voice.test/chatgpt-voice.json"
	asked, code := 0, 200
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != voiceURL {
			t.Errorf("запрос %s", r.URL)
		}
		asked++
		w.WriteHeader(code)
		_, _ = io.WriteString(w, `{"prefixes":[{"ipv4Prefix":"20.1.2.3/32"}]}`)
	}))
	defer proxy.Close()
	u, _ := url.Parse(proxy.URL)
	port, _ := strconv.Atoi(u.Port())
	dir := t.TempDir()
	b := &Backend{DataDir: dir, core: &Core{Dir: dir}, Emit: func(string, any) {}, httpPort: port, status: M{"state": "on"}, state: M{"settings": defaultSettings()}}
	tick := func(want, ips int, what string) {
		t.Helper()
		b.voiceTick(7)
		if got := len(voiceIPs(t, b.core.voiceFile())); asked != want || (ips == 1) != (got == 1) {
			t.Fatalf("%s: запросов %d (ожидал %d), адресов %d", what, asked, want, got)
		}
	}
	b.voiceTick(7) // списка ещё нет: набор ни разу не включали
	if asked != 0 {
		t.Fatal("запрос без списка")
	}
	b.core.ensureVoice()
	old := time.Now().Add(-30 * 24 * time.Hour)
	_ = os.Chtimes(b.core.voiceFile(), old, old)
	tick(0, 0, "ChatGPT не включён")
	b.settings()["serviceSets"] = M{"ai-all": "proxy"}
	b.status = M{"state": "off"}
	tick(0, 0, "нет подключения")
	b.status = M{"state": "on"}
	code = 403
	tick(1, 0, "отказ сайта: остаётся прежний список")
	code = 200
	tick(1, 0, "после неудачи — пауза")
	b.voiceTried = time.Time{}
	tick(2, 1, "обновлён")
	b.voiceTried = time.Time{}
	tick(2, 1, "свежий список не запрашивается")
	_ = os.Chtimes(b.core.voiceFile(), old, old)
	b.voiceTick(0)
	if asked != 2 {
		t.Error("автообновление выключено, а запрос был")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "rulesets", "*.part")); len(left) > 0 {
		t.Errorf("остались временные файлы: %v", left)
	}
}
