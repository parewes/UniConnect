package app

import "github.com/parewes/UniConnect/desktop/otherzapret"

// otherZapret — другие обходы блокировок на компьютере: вместе с нашим они ломают друг другу соединения.
func otherZapret(own string) []string {
	var out []string
	for _, f := range otherzapret.Find(own) {
		out = append(out, f.Name)
	}
	return out
}

func stopOtherZapret(own string) error { return otherzapret.Stop(own, otherzapret.Find(own)) }
