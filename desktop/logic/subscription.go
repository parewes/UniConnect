package logic

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var reScheme = regexp.MustCompile(`(?i)^[a-z0-9]+://`)
var reSchemeAny = regexp.MustCompile(`(?i)[a-z0-9]+://`)

// DecodeMaybeBase64 — подписка в base64 → текст.
func DecodeMaybeBase64(text string) string {
	t := strings.TrimSpace(text)
	if reScheme.MatchString(t) {
		return t
	}
	d := string(B64(t))
	if reSchemeAny.MatchString(d) || LooksLikeJSON(d) {
		return d
	}
	return t
}

// SubResult — разобранная подписка.
type SubResult struct {
	Servers  []M
	Skipped  int
	Routing  M
	Telegram []M
}

// ParseSubscriptionText — текст подписки в любом формате → серверы.
func ParseSubscriptionText(text string) (*SubResult, error) {
	t := DecodeMaybeBase64(strings.TrimSpace(strings.TrimPrefix(text, "\uFEFF"))) // файл .conf из Windows бывает с BOM
	// «[Interface]» тоже начинается с «[» — конфиги WireGuard проверяем раньше JSON (в JS-версии такая подписка не открывалась)
	if LooksLikeJSON(t) && !re(`(?i)^\s*\[Interface\]`).MatchString(t) {
		// JSON AmneziaVPN (containers → awg → last_config с [Interface]) — один сервер AmneziaWG
		if strings.Contains(t, `"containers"`) && strings.Contains(t, "[Interface]") {
			if s, err := ParseAmneziaJSON(t); err == nil {
				return &SubResult{Servers: []M{s}}, nil
			}
		}
		return ParseJSONSubscription(t)
	}
	if LooksLikeClash(t) {
		s, sk, err := ParseClashYaml(t)
		if err != nil {
			return nil, err
		}
		return &SubResult{Servers: s, Skipped: sk}, nil
	}
	res := &SubResult{Telegram: []M{}}
	// конфиги WireGuard / AmneziaWG ([Interface] … [Peer] …) могут идти вперемешку со ссылками:
	// блок конфига тянется до следующего [Interface] или до первой строки-ссылки
	var block []string
	flush := func() {
		if len(block) == 0 {
			return
		}
		if s, err := ParseWgConf(strings.Join(block, "\n"), ""); err == nil {
			res.Servers = append(res.Servers, s)
		} else {
			res.Skipped++
		}
		block = nil
	}
	reIface := re(`(?i)^\s*\[Interface\]`)
	for _, line := range re(`\r?\n`).Split(t, -1) {
		l := strings.TrimSpace(line)
		if reIface.MatchString(l) {
			flush()
			block = []string{l}
			continue
		}
		if block != nil && !reScheme.MatchString(l) {
			block = append(block, l)
			continue
		}
		flush()
		if l == "" {
			continue
		}
		if tg := ParseTelegramProxy(l); tg != nil {
			res.Telegram = append(res.Telegram, tg)
			continue
		}
		if !reScheme.MatchString(l) {
			res.Skipped++
			continue
		}
		if s, err := ParseServerLink(l); err == nil {
			res.Servers = append(res.Servers, s)
		} else {
			res.Skipped++
		}
	}
	flush()
	return res, nil
}

// ParseUserInfo — 'upload=1; download=2; total=3; expire=4'.
func ParseUserInfo(header string) M {
	if header == "" {
		return nil
	}
	out := M{}
	for _, part := range strings.Split(header, ";") {
		kv := strings.Split(part, "=")
		k := strings.TrimSpace(kv[0])
		if k == "" || len(kv) < 2 {
			continue
		}
		v := strings.TrimSpace(kv[1])
		if f, ok := Num(v); ok {
			out[k] = f
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// TitleFrom — profile-title / announce: «base64:…» или URL-кодирование.
func TitleFrom(h string) string {
	if h == "" {
		return ""
	}
	if strings.HasPrefix(h, "base64:") {
		return string(B64(h[7:]))
	}
	if d, err := url.PathUnescape(h); err == nil {
		return d
	}
	return h
}

// ServerKey — protocol|address|port: один и тот же сервер в разных форматах подписки.
func ServerKey(x M) string {
	return Str(x["protocol"]) + "|" + strings.ToLower(Str(x["address"])) + "|" + strconv.Itoa(Int(x["port"]))
}

// ClashUA — User-Agent, на который панели отдают формат Clash.
const ClashUA = "clash.meta/v1.19.34 mihomo/1.19.34"

// ErrNoServers — в подписке нет серверов.
var ErrNoServers = errors.New("В подписке не найдено ни одного сервера, старый список не тронут.")
