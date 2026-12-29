package app

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"

	. "github.com/parewes/UniConnect/desktop/logic"
)

const ksRule = "UniConnect-KillSwitch"

var ksProfiles = []string{"domainprofile", "privateprofile", "publicprofile"}
var rePolicy = regexp.MustCompile(`(?i)((?:Block|Allow)Inbound(?:Always)?),((?:Block|Allow)Outbound)`)
var reOutbound = regexp.MustCompile(`(?i)(Block|Allow)Outbound$`)

const ksDefault = "BlockInbound,AllowOutbound"

// KillSwitch — аварийное отключение через брандмауэр Windows: исходящие блокируются для всех, кроме ядра и самой программы.
type KillSwitch struct {
	Log      func(string)
	Programs func() []string
	GetSaved func() L
	Persist  func(L)

	mu sync.Mutex // блокировку ставит и снимает кто-то один

	// Состояние — под своим замком: его спрашивает окно, держа общий замок программы, а Engage и Release тем временем сами ждут
	// этот общий замок. С одним замком на всё программа при первом же сбое ядра зависала навсегда.
	st     sync.Mutex
	active bool
	reason string
}

var killNet = netsh // в тестах подменяется: настоящий брандмауэр они не трогают

func (k *KillSwitch) set(active bool, reason string) {
	k.st.Lock()
	defer k.st.Unlock()
	k.active, k.reason = active, reason
}

func (k *KillSwitch) Active() bool { k.st.Lock(); defer k.st.Unlock(); return k.active }
func (k *KillSwitch) Reason() any {
	k.st.Lock()
	defer k.st.Unlock()
	if k.reason == "" {
		return nil
	}
	return k.reason
}

func parsePolicies(text string) L {
	m := rePolicy.FindAllStringSubmatch(text, -1)
	out := L{}
	if len(m) != 3 {
		for range ksProfiles {
			out = append(out, ksDefault)
		}
		return out
	}
	for _, x := range m {
		out = append(out, x[1]+","+x[2])
	}
	return out
}

func (k *KillSwitch) Engage(reason string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !isWindows || k.Active() {
		return nil
	}
	saved := k.GetSaved()
	if len(saved) != 3 {
		out, _ := killNet("advfirewall", "show", "allprofiles", "firewallpolicy")
		saved = parsePolicies(out)
	}
	k.Persist(saved) // сначала запоминаем, что вернуть
	_, _ = killNet("advfirewall", "firewall", "delete", "rule", "name="+ksRule)
	add := func(extra ...string) error {
		_, err := killNet(append([]string{"advfirewall", "firewall", "add", "rule", "name=" + ksRule, "dir=out", "action=allow", "enable=yes"}, extra...)...)
		return err
	}
	for _, p := range uniqStr(k.Programs()) {
		if p == "" || strings.Contains(p, `"`) {
			continue
		}
		// Разрешаем только существующие файлы: правило с битым путём netsh не примет,
		// а без ядра в списке аварийная блокировка отрежет и сам VPN — «конфликт» с ядром.
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			k.Log("Аварийное отключение: пропускаю несуществующий файл " + p)
			continue
		}
		if err := add(fmt.Sprintf(`program="%s"`, p)); err != nil {
			k.Log("Аварийное отключение: " + err.Error())
		}
	}
	_ = add("remoteip=LocalSubnet")
	_ = add("protocol=UDP", "localport=68", "remoteport=67") // DHCP: адрес в сети не пропадёт
	for i, p := range ksProfiles {
		if _, err := killNet("advfirewall", "set", p, "firewallpolicy", reOutbound.ReplaceAllString(Str(saved[i]), "BlockOutbound")); err != nil {
			return err
		}
	}
	k.set(true, reason)
	msg := "Аварийное отключение: интернет заблокирован"
	if reason != "" {
		msg += " (" + reason + ")"
	}
	k.Log(msg + ". Он вернётся, как только VPN подключится, или нажмите «Отключить».")
	return nil
}

func (k *KillSwitch) Release(quiet bool) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	saved := k.GetSaved()
	if !isWindows || (!k.Active() && saved == nil) {
		return nil
	}
	if len(saved) != 3 {
		saved = L{ksDefault, ksDefault, ksDefault}
	}
	for i, p := range ksProfiles {
		if _, err := killNet("advfirewall", "set", p, "firewallpolicy", Str(saved[i])); err != nil {
			k.Log("Аварийное отключение: " + err.Error())
		}
	}
	_, _ = killNet("advfirewall", "firewall", "delete", "rule", "name="+ksRule)
	k.Persist(nil)
	was := k.Active()
	k.set(false, "")
	if !quiet && was {
		k.Log("Аварийное отключение: блокировка снята.")
	}
	return nil
}
