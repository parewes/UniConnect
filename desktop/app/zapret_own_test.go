package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func TestOwnSection(t *testing.T) {
	cfg := normalizeZapret(M{"enabled": true, "presets": M{"discord": true, "telegram": true, "youtube": false},
		"custom":  L{M{"id": "g", "name": "Игра", "exe": "game.exe"}, M{"id": "w", "exe": "web.exe", "domains": L{"a.example", "b.example", "^c.example"}}, M{"id": "v", "exe": "vgc.exe"}, M{"id": "off", "exe": "off.exe", "enabled": false}},
		"domains": L{"my.example", "no.example"}, "ips": L{"203.0.113.0/24"}, "exclude": L{"no.example"}})
	if cfg["engine"] != engineOwn || normalizeZapret(M{"engine": "winws"})["engine"] != engineOld || normalizeZapret(M{"engine": "x"})["engine"] != engineOwn {
		t.Fatal("по умолчанию — собственный модуль")
	}
	s := zOwnSection(cfg, "D", "S")
	if got := strings.Join(StrList(s["services"]), ","); got != "discord,app-g,app-w,own-sites" {
		t.Fatal(got)
	}
	def := func(id string) M {
		for _, d := range objs(s["define"]) {
			if d["id"] == id {
				return d
			}
		}
		return nil
	}
	list := func(v any) string { return strings.Join(StrList(v), " ") }
	if d := def("app-g"); list(d["match"]) != "" || list(d["apps"]) != "game.exe" || Path(s, "probes", "app-g") != nil {
		t.Error("программа без сайтов: проверять нечего", d)
	}
	if d := def("app-w"); list(d["match"]) != "a.example b.example full:c.example" || list(Path(s, "probes", "app-w")) != "https://a.example/ https://b.example/" {
		t.Error(d, Path(s, "probes"))
	}
	if d := def(ownSites); list(d["match"]) != "my.example 203.0.113.0/24" || list(Path(s, "probes", ownSites)) != "https://my.example/" {
		t.Error(d, Path(s, "probes"))
	}
	if d := def("discord"); !strings.Contains(list(d["apps"]), "Discord.exe") || !strings.Contains(list(d["match"]), "discord.gg") || !strings.HasPrefix(list(Path(s, "probes", "discord")), "https://discord.com/ ") {
		t.Error(d)
	}
	if zOwnSection(normalizeZapret(M{"presets": M{"telegram": true}}), "", "") != nil {
		t.Error("для Telegram есть свой путь, модуль ему не нужен")
	}
	for id, want := range map[string]string{"discord": "Discord", "app-g": "Игра", ownSites: "Свои сайты"} {
		if got := zOwnName(cfg, id); got != want {
			t.Errorf("%s: %s", id, got)
		}
	}
}

// Модуль отвечает — окно и журнал знают, что с сервисами; приёмы переименовываются и удаляются.
func TestOwnStatus(t *testing.T) {
	var mu sync.Mutex
	state := "found"
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var body M
		_ = json.NewDecoder(r.Body).Decode(&body)
		asked = append(asked, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+map[bool]string{true: "", false: jsonStr(body)}[body == nil]))
		if r.Header.Get("Authorization") != "Bearer s" {
			w.WriteHeader(http.StatusUnauthorized)
		}
		if r.Method == "DELETE" {
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(M{"message": "adaptive: the module does not work now"})
			return
		}
		_ = json.NewEncoder(w).Encode(M{"on": true, "services": L{M{"service": "discord", "parts": M{"web": M{"state": state, "name": "Подмена", "open": 3, "of": 3, "new": true}, "voice": M{"state": "set", "name": "x"}}}},
			"own": L{M{"id": "own-1", "name": "Свой: x", "for": "discord", "part": "web"}}})
	}))
	defer srv.Close()
	b := testBackend(t, M{"zapret": normalizeZapret(M{"enabled": true})})
	u, _ := url.Parse(srv.URL)
	b.zapret.solo = &zSolo{core: &Core{}, port: Int(u.Port()), secret: "s"}
	b.zapret.poll(b.zapret.cfg())
	b.zapret.poll(b.zapret.cfg())
	st := b.zapret.ownPublic(b.zapret.cfg())
	if st["on"] != true || Str(Obj(Arr(st["services"])[0])["name"]) != "Discord" || Str(Obj(Arr(st["made"])[0])["forName"]) != "Discord" || !b.zapret.running() {
		t.Error(st)
	}
	log := strings.Join(StrList(b.Logs()), "\n")
	if strings.Count(log, "Discord — сайт: «Подмена», открывается 3 из 3, приём составлен сейчас.") != 1 {
		t.Error(log)
	}
	if err := b.zapret.OwnChange("own-1", M{"tag": " Дом ", "off": true, "x": 1}); err != nil {
		t.Error(err)
	}
	if err := b.zapret.OwnDrop("own-1"); err == nil || !strings.Contains(err.Error(), "не работает") {
		t.Error(err)
	}
	if err := b.zapret.OwnPick("нет"); err == nil {
		t.Error("такого сервиса нет")
	}
	mu.Lock()
	defer mu.Unlock()
	if got := strings.Join(asked[2:], "|"); got != `PATCH /uniconnect/adaptive/own/own-1 {"off":true,"tag":"Дом"}|DELETE /uniconnect/adaptive/own/own-1` {
		t.Error(got)
	}
}

// Настоящее ядро принимает раздел. Запуск: UNICONNECT_CORE=<путь к ядру> go test ./app -run OwnZapretCore
func TestOwnZapretCore(t *testing.T) {
	bin := os.Getenv("UNICONNECT_CORE")
	if bin == "" {
		t.Skip("не задан UNICONNECT_CORE")
	}
	c := &Core{Dir: t.TempDir()}
	presets := M{}
	for _, p := range zapretPresets {
		presets[p.id] = true
	}
	cfg := normalizeZapret(M{"presets": presets, "custom": L{M{"id": "g", "exe": "game.exe"}}, "domains": L{"my.example"}, "ips": L{"203.0.113.0/24", "2001:db8::/32"}})
	file := filepath.Join(c.Dir, "solo.json")
	_ = os.WriteFile(file, []byte(soloConfig(zOwnSection(cfg, c.Dir, filepath.Join(c.Dir, "a.json")), 28400, "s")), 0o600)
	err := c.Test(file)
	if c.Has("adaptive") && err != nil {
		t.Error(err)
	} else if !c.Has("adaptive") && (err == nil || !strings.Contains(err.Error(), "Adaptive")) {
		t.Error("в Core Lite модуля нет, и ядро должно об этом сказать:", err)
	}
}
