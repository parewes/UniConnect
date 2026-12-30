package logic

// Защита от утечек в готовом списке правил. Правило «напрямую» может стоять где угодно (режим программы, свои домены,
// Zapret, набор, профиль), поэтому перед каждым таким правилом ставится пара «то же условие И защищённое»: VPN включён —
// через VPN, выключен — отказ. Маршруты через свой сервер не трогаются: они и так не прямые.

type guardAct struct {
	mode string // режим ядра (Rule — VPN включён, Routes — выключен); «» — режимов в конфиге нет
	off  bool   // действует при выключенном VPN
	to   M
}

func (a guardAct) rule(parts ...M) M {
	if a.mode != "" {
		parts = append(parts, M{"clash_mode": a.mode})
	}
	if len(parts) == 1 {
		return Merge(parts[0], a.to)
	}
	list := L{}
	for _, p := range parts {
		list = append(list, p)
	}
	return Merge(M{"type": "logical", "mode": "and", "rules": list}, a.to)
}

// guardActs — что делать с защищённым соединением, которое иначе ушло бы напрямую.
func guardActs(routeSwitch, mainOff bool, on, off M) []guardAct {
	switch {
	case routeSwitch:
		return []guardAct{{"Rule", false, on}, {"Routes", true, off}}
	case mainOff:
		return []guardAct{{"", true, off}}
	}
	return []guardAct{{"", false, on}}
}

const (
	leakNo   = iota
	leakOff  // напрямую только при выключенном VPN: маршрут выключен ползунком и идёт «как всё остальное»
	leakFull // напрямую всегда
)

// guardRules — who: чему соответствует защищённое (программы, домены, адреса); leak: выпускает ли правило напрямую.
func guardRules(rules, who L, acts []guardAct, leak func(M) int) L {
	if len(who) == 0 {
		return rules
	}
	guarded := Obj(who[0])
	if len(who) > 1 {
		guarded = M{"type": "logical", "mode": "or", "rules": who}
	}
	out := L{}
	for _, x := range rules {
		r := Obj(x)
		if n := leak(r); n != leakNo {
			match := Merge(r)
			for _, k := range []string{"action", "outbound", "server", "name"} {
				delete(match, k)
			}
			for _, a := range acts {
				if a.off || n == leakFull {
					out = append(out, a.rule(match, guarded))
				}
			}
		}
		out = append(out, x)
	}
	for _, a := range acts { // что не попало ни в одно правило
		out = append(out, a.rule(guarded))
	}
	return out
}
