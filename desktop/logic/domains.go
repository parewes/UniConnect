package logic

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// Домены, шаблоны и адреса, которые человек вписывает в набор или привязку. Понятные форматы:
//
//	example.com            домен и все его поддомены (по границе точки: notexample.com сюда не попадёт)
//	*.example.com          то же самое
//	full:example.com       только сам домен, без поддоменов
//	img*.example.com       шаблон внутри имени: img1.example.com, img-eu.example.com
//	example.{com,ru,kz}    один сервис в нескольких зонах
//	203.0.113.0/24         адрес или подсеть
//
// Зона целиком (.com, .ru, .kz) и корень общей CDN — не признак сервиса: через них ходят чужие сайты.

// secondLevelZones — зоны второго уровня: в них, как в .com, регистрируют домены все подряд.
var secondLevelZones = []string{"co.uk", "org.uk", "gov.uk", "ac.uk", "com.ru", "net.ru", "org.ru", "msk.ru", "spb.ru", "com.ua", "org.ua", "net.ua", "in.ua", "kiev.ua",
	"com.kz", "org.kz", "com.by", "com.pl", "net.pl", "org.pl", "com.tr", "com.br", "com.cn", "com.hk", "com.tw", "com.sg", "com.au", "co.jp", "co.kr", "co.in", "co.il", "co.za", "com.mx", "com.ar", "com.es", "org.es"}

// sharedHosts — корни CDN и хостингов, где рядом лежат тысячи посторонних сервисов. Имя конкретного сервиса внутри них — можно.
var sharedHosts = []string{"cloudfront.net", "akamai.net", "akamaihd.net", "akamaized.net", "akamaiedge.net", "edgekey.net", "edgesuite.net", "fastly.net", "fastlylb.net",
	"cloudflare.net", "azureedge.net", "azurefd.net", "windows.net", "amazonaws.com", "b-cdn.net", "cdn77.org", "llnwd.net", "gcdn.co", "googleapis.com", "googleusercontent.com",
	"workers.dev", "pages.dev", "github.io", "vercel.app", "netlify.app", "herokuapp.com", "web.app", "firebaseapp.com"}

var reLabel = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?$`)

// parseIPEntry — адрес или подсеть в виде, который понимает ядро.
func parseIPEntry(e string) (netip.Prefix, bool) {
	e = strings.TrimSpace(e)
	if strings.Contains(e, "%") {
		return netip.Prefix{}, false
	}
	if p, err := netip.ParsePrefix(e); err == nil {
		return p, true
	}
	if a, err := netip.ParseAddr(e); err == nil {
		return netip.PrefixFrom(a, a.BitLen()), true
	}
	return netip.Prefix{}, false
}

// punycode — RFC 3492: имя на национальном алфавите → xn--…
func punycode(label string) string {
	runes := []rune(label)
	var out []byte
	for _, r := range runes {
		if r < 0x80 {
			out = append(out, byte(r))
		}
	}
	if len(out) == len(runes) {
		return label
	}
	basic := len(out)
	if basic > 0 {
		out = append(out, '-')
	}
	n, delta, bias := rune(128), 0, 72
	for h := basic; h < len(runes); {
		m := rune(0x7fffffff)
		for _, r := range runes {
			if r >= n && r < m {
				m = r
			}
		}
		delta += int(m-n) * (h + 1)
		n = m
		for _, r := range runes {
			if r < n {
				delta++
			}
			if r != n {
				continue
			}
			q := delta
			for k := 36; ; k += 36 {
				t := min(max(k-bias, 1), 26)
				if q < t {
					break
				}
				out = append(out, punyDigit(t+(q-t)%(36-t)))
				q = (q - t) / (36 - t)
			}
			out = append(out, punyDigit(q))
			// подстройка порога
			d := delta / 2
			if h == basic {
				d = delta / 700
			}
			d += d / (h + 1)
			k := 0
			for d > 455 {
				d /= 35
				k += 36
			}
			bias = k + 36*d/(d+38)
			delta = 0
			h++
		}
		delta++
		n++
	}
	return "xn--" + string(out)
}

func punyDigit(d int) byte {
	if d < 26 {
		return byte('a' + d)
	}
	return byte('0' + d - 26)
}

// HostName — домен в том виде, в каком его видит ядро: строчные буквы, без схемы, порта и пути, IDN → punycode.
// «» — это не имя домена.
func HostName(raw string) string {
	h := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.Index(h, "://"); i >= 0 {
		h = h[i+3:]
	}
	if i := strings.IndexAny(h, "/?#"); i >= 0 {
		h = h[:i]
	}
	if i := strings.LastIndex(h, "@"); i >= 0 {
		h = h[i+1:]
	}
	if i := strings.LastIndex(h, ":"); i >= 0 && !strings.Contains(h[:i], ":") {
		h = h[:i]
	}
	h = strings.Trim(strings.NewReplacer("。", ".", "．", ".").Replace(h), ".")
	labels := strings.Split(h, ".")
	for i, l := range labels {
		l = punycode(l)
		if !reLabel.MatchString(l) {
			return ""
		}
		labels[i] = l
	}
	h = strings.Join(labels, ".")
	if len(h) > 253 {
		return ""
	}
	return h
}

// IsZone — это целая доменная зона (com, ru, co.uk), а не сайт.
func IsZone(h string) bool {
	return !strings.Contains(h, ".") || slices.Contains(secondLevelZones, h)
}

// wildcardRegex — img*.example.com → регулярное выражение для ядра; звёздочка не выходит за пределы одной метки.
func wildcardRegex(h string) string {
	return "^" + strings.ReplaceAll(regexp.QuoteMeta(h), `\*`, `[^.]*`) + "$"
}

// expandZones — example.{com,ru} → example.com, example.ru.
func expandZones(e string) []string {
	i, j := strings.Index(e, "{"), strings.Index(e, "}")
	if i < 0 || j < i {
		return []string{e}
	}
	var out []string
	for _, z := range strings.Split(e[i+1:j], ",") {
		if z = strings.Trim(strings.TrimSpace(z), "."); z != "" {
			out = append(out, e[:i]+z+e[j+1:])
		}
	}
	return out
}

// ParseUserRule — одна строка пользователя → записи для набора. Ошибка объясняет, что не так.
func ParseUserRule(raw string) ([]string, error) {
	e := strings.TrimSpace(raw)
	if e == "" {
		return nil, nil
	}
	low := strings.ToLower(e)
	for _, p := range []string{"geosite:", "geoip:"} {
		if name, ok := strings.CutPrefix(low, p); ok {
			if !re(`^[a-z0-9!@_.-]+$`).MatchString(name) {
				return nil, fmt.Errorf("«%s»: неверное имя списка", raw)
			}
			return []string{low}, nil
		}
	}
	if rx, ok := strings.CutPrefix(e, "regexp:"); ok {
		if _, err := regexp.Compile(rx); err != nil || strings.TrimSpace(rx) == "" {
			return nil, fmt.Errorf("«%s»: ошибка в регулярном выражении", raw)
		}
		return []string{"regexp:" + rx}, nil
	}
	if p, ok := parseIPEntry(e); ok {
		if p.Addr().Is4() && p.Bits() < 8 || p.Addr().Is6() && p.Bits() < 16 {
			return nil, fmt.Errorf("«%s»: слишком большая подсеть, в неё попадут чужие сервисы", raw)
		}
		return []string{p.String()}, nil
	}
	kind := "domain:"
	for _, p := range []string{"full:", "domain:"} {
		if v, ok := strings.CutPrefix(low, p); ok {
			kind, low = p, v
		}
	}
	var out []string
	for _, x := range expandZones(low) {
		if v, ok := strings.CutPrefix(x, "*."); ok {
			x = v
		}
		if strings.Contains(x, "*") {
			fixed := x[strings.LastIndex(x, "*")+1:] // часть после последней звёздочки
			base := ""
			if i := strings.Index(fixed, "."); i >= 0 {
				base = HostName(fixed[i+1:])
			}
			if base == "" || IsZone(base) || HostName(strings.ReplaceAll(x, "*", "a")) == "" {
				return nil, fmt.Errorf("«%s»: после звёздочки нужен домен сервиса, например img*.example.com", raw)
			}
			if slices.Contains(sharedHosts, base) {
				return nil, fmt.Errorf("«%s»: это общая сеть CDN, через неё ходят чужие сайты. Укажите полное имя узла", raw)
			}
			out = append(out, "regexp:"+wildcardRegex(strings.ReplaceAll(HostName(strings.ReplaceAll(x, "*", "xstarx")), "xstarx", "*")))
			continue
		}
		h := HostName(x)
		switch {
		case h == "":
			return nil, fmt.Errorf("«%s»: это не похоже на домен", raw)
		case IsZone(h):
			return nil, fmt.Errorf("«%s»: это целая доменная зона, а не сервис. Напишите домен сервиса, например example.%s", raw, h)
		case slices.Contains(sharedHosts, h) && kind == "domain:":
			return nil, fmt.Errorf("«%s»: это общая сеть CDN, через неё ходят чужие сайты. Укажите полное имя узла, например d1234.%s", raw, h)
		}
		out = append(out, kind+h)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("«%s»: не вижу ни одной зоны в скобках", raw)
	}
	return out, nil
}

// ParseUserRules — список строк: что понято и что нет (вместе с причинами).
func ParseUserRules(lines []string) (ok []string, errs []error) {
	for _, l := range lines {
		r, err := ParseUserRule(l)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		ok = append(ok, r...)
	}
	return uniq(ok), errs
}

// JoinErrs — причины одной строкой, не больше трёх.
func JoinErrs(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	var t []string
	for _, e := range errs[:min(3, len(errs))] {
		t = append(t, e.Error())
	}
	if len(errs) > 3 {
		t = append(t, fmt.Sprintf("и ещё %d", len(errs)-3))
	}
	return errors.New(strings.Join(t, "; "))
}
