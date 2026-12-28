package app

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Голосовой режим ChatGPT в браузере соединяется сразу с IP, без домена, поэтому по сайту его не узнать. OpenAI
// публикует список этих адресов и меняет его. Копия списка лежит в программе (работает с первого подключения),
// дальше UniConnect сам берёт свежий — с той же частотой, что и гео-базы.

//go:embed chatgpt-voice.json
var voiceSeed []byte

var voiceURL = "https://openai.com/chatgpt-voice.json" // в тестах — местный адрес

func (c *Core) voiceFile() string { return filepath.Join(c.RuleSetDir(), VoiceSetFile) }

// voiceRules — список OpenAI → набор правил ядра. Слишком широкие и внутренние подсети отбрасываются: ошибка в чужом
// файле не должна увести за собой половину интернета или домашнюю сеть.
func voiceRules(data []byte) (rules []byte, made time.Time, n int, err error) {
	var src struct {
		CreationTime time.Time `json:"creationTime"`
		Prefixes     []struct {
			V4 string `json:"ipv4Prefix"`
			V6 string `json:"ipv6Prefix"`
		} `json:"prefixes"`
	}
	if err = json.Unmarshal(data, &src); err != nil {
		return nil, made, 0, fmt.Errorf("непонятный список адресов: %w", err)
	}
	var ips []string
	for _, x := range src.Prefixes {
		p, e := netip.ParsePrefix(OrS(x.V4, x.V6))
		if e != nil || !p.Addr().IsGlobalUnicast() || p.Addr().IsPrivate() || p.Bits() < map[bool]int{true: 16, false: 32}[p.Addr().Is4()] {
			continue
		}
		ips = append(ips, p.Masked().String())
	}
	if ips = uniqStr(ips); len(ips) == 0 {
		return nil, made, 0, errors.New("в списке нет адресов")
	}
	rules, err = json.Marshal(M{"version": 3, "rules": L{M{"ip_cidr": ToL(ips)}}})
	return rules, src.CreationTime, len(ips), err
}

// saveVoice — записать список; дата файла — когда он получен (для копии из программы — когда составлен).
func (c *Core) saveVoice(data []byte, got time.Time) (int, error) {
	rules, made, n, err := voiceRules(data)
	if err != nil {
		return 0, err
	}
	if got.IsZero() {
		got = made
	}
	file := c.voiceFile()
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	part := file + ".part"
	if err = os.WriteFile(part, rules, 0o644); err != nil {
		return 0, err
	}
	_ = os.Chtimes(part, got, got)
	return n, os.Rename(part, file)
}

// ensureVoice — список на месте и не старее того, что пришёл с программой.
func (c *Core) ensureVoice() bool {
	st, err := os.Stat(c.voiceFile())
	if err == nil {
		if _, made, _, e := voiceRules(voiceSeed); e != nil || !st.ModTime().Before(made.Truncate(time.Second)) {
			return true
		}
	}
	_, e := c.saveVoice(voiceSeed, time.Time{})
	return e == nil || err == nil
}

// под mu: набор с ChatGPT включён (сам или в защите от утечек) — иначе к OpenAI обращаться незачем
func (b *Backend) voiceUsed() bool {
	set := b.settings()
	sets, g := b.activeServiceSets(set), Obj(set["guard"])
	for _, id := range []string{"openai", "ai-all"} {
		if Truthy(sets[id]) || Truthy(g["on"]) && slices.Contains(StrList(g["sets"]), id) {
			return true
		}
	}
	return false
}

// refreshVoice — свежий список с сайта OpenAI. Только через ядро, то есть тем путём, который выбран для ChatGPT:
// напрямую, мимо выбранного маршрута, программа к OpenAI не обращается.
func (b *Backend) refreshVoice() error {
	b.mu.Lock()
	ready := Str(b.status["state"]) == "on" && b.httpPort > 0
	b.mu.Unlock()
	if !ready {
		return errors.New("нет подключения")
	}
	req, err := http.NewRequest("GET", voiceURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "UniConnect/"+Version)
	cl := b.updateClient(30*time.Second, true)
	defer cl.CloseIdleConnections()
	res, err := cl.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	n, err := b.core.saveVoice(data, time.Now())
	if err == nil {
		b.Log(fmt.Sprintf("Адреса голосового режима ChatGPT обновлены с сайта OpenAI: %d.", n))
	}
	return err
}

// voiceTick — раз в минуту: пора ли обновить список. После неудачи — следующая попытка через час.
func (b *Backend) voiceTick(days int) {
	st, err := os.Stat(b.core.voiceFile())
	if err != nil || days == 0 || time.Since(st.ModTime()) < time.Duration(days)*24*time.Hour || time.Since(b.voiceTried) < time.Hour {
		return
	}
	b.mu.Lock()
	ready := b.voiceUsed() && Str(b.status["state"]) == "on"
	b.mu.Unlock()
	if !ready {
		return
	}
	b.voiceTried = time.Now()
	if err := b.refreshVoice(); err != nil {
		b.Log("Адреса голосового режима ChatGPT не обновились (" + err.Error() + "), работает прежний список.")
	}
}
