package app

import (
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"time"
)

// Адрес, не ответивший напрямую, — не сбой программы: это неработающие серверы из подписок (их перебирает фоновая
// проверка) и адреса, закрытые провайдером. Сотни таких строк прятали в журнале всё важное, поэтому вместо них —
// одна сводка раз в полминуты. Ошибки самого VPN (выход не direct) остаются в журнале как есть.

var reDirectTimeout = regexp.MustCompile(`using outbound/direct\[direct\]: dial (?:tcp|udp) (\S+): i/o timeout`)

// То же у собственного ядра: «WARN сайт (адрес:порт) (tcp) does not answer directly: …».
var reDirectSilent = regexp.MustCompile(`WARN (?:\S+ \()?([0-9a-fA-F.:\[\]]+:\d+)?\S*\)? ?\((?:tcp|udp)\) does not answer directly`)

// сети серверов Telegram (core.telegram.org/resources/cidr.txt)
var telegramNets = []netip.Prefix{
	netip.MustParsePrefix("91.108.4.0/22"), netip.MustParsePrefix("91.108.8.0/21"), netip.MustParsePrefix("91.108.16.0/21"),
	netip.MustParsePrefix("91.108.56.0/22"), netip.MustParsePrefix("91.105.192.0/23"), netip.MustParsePrefix("149.154.160.0/20"),
	netip.MustParsePrefix("185.76.151.0/24"), netip.MustParsePrefix("2001:b28:f23d::/48"), netip.MustParsePrefix("2001:67c:4e8::/48"),
}

type directFails struct {
	count    int
	telegram int
}

// add учитывает строку ядра. true — это «напрямую не ответил», в журнал её не пишем.
func (d *directFails) add(line string) bool {
	m := reDirectTimeout.FindStringSubmatch(line)
	if m == nil && strings.Contains(line, " does not answer directly: ") {
		if m = reDirectSilent.FindStringSubmatch(line); m == nil {
			m = []string{line, ""}
		}
	}
	if m == nil {
		return false
	}
	if strings.Contains(line, "] inbound/") { // то же соединение ядро сообщает второй раз от имени входа
		return true
	}
	d.count++
	if ap, err := netip.ParseAddrPort(m[1]); err == nil {
		for _, n := range telegramNets {
			if n.Contains(ap.Addr().Unmap()) {
				d.telegram++
				break
			}
		}
	}
	return true
}

// summary — tgws: Telegram уже идёт через WebSocket, и VPN для него советовать незачем.
func (d directFails) summary(tgws bool) string {
	s := fmt.Sprintf("Напрямую не ответили соединения: %d. Это неработающие серверы из подписок или адреса, закрытые провайдером; на VPN это не влияет.", d.count)
	switch {
	case d.telegram > 0 && tgws:
		s += fmt.Sprintf(" Из них к Telegram: %d — это сайт, звонки и обновления; сама переписка идёт через WebSocket.", d.telegram)
	case d.telegram > 0:
		s += fmt.Sprintf(" Из них к Telegram: %d — он идёт напрямую, а напрямую не открывается. Включите в Zapret сервис Telegram или дайте Telegram маршрут через VPN.", d.telegram)
	}
	return s
}

const directSummaryEvery = 30 * time.Second

// countDirectFail прячет строку про прямой таймаут и планирует сводку.
func (b *Backend) countDirectFail(line string) bool {
	b.mu.Lock()
	before := b.directFails.count
	hidden := b.directFails.add(line)
	first := before == 0 && b.directFails.count > 0
	b.mu.Unlock()
	if first {
		time.AfterFunc(directSummaryEvery, func() {
			b.mu.Lock()
			d := b.directFails
			b.directFails = directFails{}
			tgws := b.live != nil && b.live.tg != nil
			b.mu.Unlock()
			b.Log(d.summary(tgws))
		})
	}
	return hidden
}
