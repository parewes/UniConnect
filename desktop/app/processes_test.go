package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func TestProcessTree(t *testing.T) {
	list, depth := procTree([]procInfo{{pid: 10, parent: 4, exe: "explorer.exe", born: 100}, {pid: 11, parent: 10, exe: "steam.exe", born: 200}, {pid: 12, parent: 11, exe: "game.exe", born: 300},
		{pid: 13, parent: 10, exe: "chrome.exe", born: 250}, {pid: 14, parent: 13, exe: "old.exe", born: 50}, {pid: 15, parent: 15, exe: "self.exe"}})
	var got []string
	for _, p := range list {
		got = append(got, strings.Repeat(">", depth[p.pid])+p.exe)
	}
	// old.exe старше chrome.exe: номер его родителя достался другому процессу
	if s := strings.Join(got, " "); s != "explorer.exe >chrome.exe >steam.exe >>game.exe old.exe self.exe" {
		t.Error(s)
	}
	for exe, want := range map[string]string{"svchost.exe": "system", "Node.exe": "shared", "vgc.exe": "anticheat", "chrome.exe": ""} {
		if k := procKind(exe, false); k != want {
			t.Errorf("%s: %q", exe, k)
		}
	}
}

func TestOwnProcess(t *testing.T) {
	b := testBackend(t, M{})
	self, _ := os.Executable()
	name := filepath.Base(self)
	for _, g := range b.groupsNow(false) {
		for _, p := range g.procs() {
			if strings.EqualFold(p.exe, name) && int(p.pid) == os.Getpid() {
				return
			}
		}
	}
	t.Error("нет самой проверки")
}

func TestLogReport(t *testing.T) {
	b := testBackend(t, M{"servers": L{M{"id": "a", "name": "Дом", "address": "vpn.my-home.example", "uuid": "b831381d-6324-4d53-ad4f-8cda48b30811", "password": "hunter2-long", "stream": M{"reality": M{"publicKey": "PUBKEY12345"}}}},
		"subscriptions": L{M{"id": "s", "url": "https://panel.example/sub/TOKEN-123456?x=1"}}})
	b.lastResolved = map[string][]string{"vpn.my-home.example": {"203.0.113.77"}}
	for _, l := range []string{
		"ссылка vless://b831381d-6324-4d53-ad4f-8cda48b30811@vpn.my-home.example:443?pbk=PUBKEY12345#Дом не добавилась",
		"подписка https://panel.example/sub/TOKEN-123456?x=1 обновлена",
		"dial tcp 203.0.113.77:443: i/o timeout", `password="hunter2-long" и ещё token: abcdef`,
		`C:\Users\Ivan Petrov\AppData\x.log`, "ключ mB1Cz0dQbX3n9m2u8Zk1oYfV7Jt5xLr4sWq6eHg0aBc=", "сайт https://example.com/ открылся за 120 мс",
	} {
		b.Log(l)
	}
	r := b.LogReport()
	for _, bad := range []string{"b831381d", "my-home", "203.0.113.77", "hunter2", "TOKEN", "panel.example", "PUBKEY", "abcdef", "Ivan", "Petrov", "mB1Cz0"} {
		if strings.Contains(r, bad) {
			t.Errorf("в отчёте осталось %q:\n%s", bad, r)
		}
	}
	for _, need := range []string{"UniConnect: " + Version, "<сервер 1>", "<подписка 1>", "https://example.com/ открылся за 120 мс", "i/o timeout", "Серверов: 1"} {
		if !strings.Contains(r, need) {
			t.Errorf("нет %q:\n%s", need, r)
		}
	}
}
