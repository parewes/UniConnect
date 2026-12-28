package app

import (
	"embed"
	"os"
	"path/filepath"
)

// Списки IP стран, которых нет среди файлов в runtime\rulesets: лежат в самой программе, чтобы наборы «Польша»,
// «Украина», «Беларусь», «Казахстан», «Германия» и «США» работали с первого подключения и после замены одного exe.
// Дальше файл обновляется вместе с остальными гео-базами (RefreshRuleSets), и копия из программы его не трогает.

//go:embed geoseed/*.srs
var geoSeed embed.FS

// seedRuleSet — положить список из программы на место недостающего; false — такого списка в программе нет.
func seedRuleSet(file string) bool {
	data, err := geoSeed.ReadFile("geoseed/" + filepath.Base(file))
	if err != nil {
		return false
	}
	part := file + ".part"
	if os.WriteFile(part, data, 0o644) != nil || os.Rename(part, file) != nil {
		os.Remove(part)
		return false
	}
	return true
}
