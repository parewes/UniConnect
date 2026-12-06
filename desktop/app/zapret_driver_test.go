package app

import "testing"

func TestDriverBusyIsRetried(t *testing.T) {
	busy := "winws2.exe неожиданно остановился (код 34).\nwindivert: error opening filter: The service cannot be started, either because it is disabled or because it has no enabled devices associated with it."
	if !reDriverBusy.MatchString(busy) {
		t.Fatal("занятый драйвер должен повторяться")
	}
	if reDriverBusy.MatchString("windivert: error opening filter: Access is denied.") {
		t.Fatal("нехватку прав повтором не исправить")
	}
}
