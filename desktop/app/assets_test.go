package app

import (
	"encoding/base64"
	"encoding/json"
	"testing"

	. "github.com/parewes/UniConnect/desktop/logic"
)

func saveIcon(t *testing.T, b *Backend, body, name string) M {
	t.Helper()
	r, err := b.SaveAsset("icon", "data:image/png;base64,"+base64.StdEncoding.EncodeToString([]byte(body)), name)
	if err != nil {
		t.Fatal(err)
	}
	return M{"url": r["url"], "name": name}
}

// Своих иконок может быть несколько: новая не стирает прежнюю, удаляется только выбранная.
func TestOwnIcons(t *testing.T) {
	b := testBackend(t, nil)
	one, two := saveIcon(t, b, "one", "Кот"), saveIcon(t, b, "two", "Пёс")
	if !b.hasAsset(Str(one["url"])) || !b.hasAsset(Str(two["url"])) {
		t.Fatal("вторая иконка стёрла первую")
	}
	list := L{one, two, one, M{"url": "/user-assets/icon-00000000.png", "name": "нет файла"}, M{"url": "/user-assets/../state.json"}, M{"url": "https://example.com/a.png"}}
	if err := b.SetSettings(M{"ownIcons": list, "appIcon": "custom", "theme": M{"iconImg": two["url"]}}); err != nil {
		t.Fatal(err)
	}
	if got := b.settings()["ownIcons"]; !jsonEqual(got, L{one, two}) {
		t.Fatalf("в списке лишнее: %s", jsonStr(got))
	}
	if Str(Path(b.settings(), "theme", "preset")) != "dark" {
		t.Fatal("выбор иконки сбросил оформление")
	}
	b.RemoveAsset("icon", Str(one["url"]))
	if b.hasAsset(Str(one["url"])) || !b.hasAsset(Str(two["url"])) {
		t.Fatal("удалена не та иконка")
	}
	// фон и остальные картинки по-прежнему по одной
	png := "data:image/png;base64,"
	a1, _ := b.SaveAsset("bg", png+"YQ==", "a.png")
	a2, _ := b.SaveAsset("bg", png+"Yg==", "b.png")
	if b.hasAsset(Str(a1["url"])) || !b.hasAsset(Str(a2["url"])) || !b.hasAsset(Str(two["url"])) {
		t.Fatal("картинки другого вида перепутались")
	}
}

// Настройки с другого компьютера: файлов иконок здесь нет, поэтому свои остаются, а пустого значка не будет.
func TestImportKeepsIcons(t *testing.T) {
	from, to := testBackend(t, nil), testBackend(t, nil)
	far, near := saveIcon(t, from, "far", "Чужая"), saveIcon(t, to, "near", "Моя")
	_ = from.SetSettings(M{"ownIcons": L{far}, "appIcon": "custom", "theme": M{"iconImg": far["url"], "preset": "light"}})
	_ = to.SetSettings(M{"ownIcons": L{near}, "appIcon": "custom", "theme": M{"iconImg": near["url"]}})
	file, _ := json.Marshal(from.ExportSettings(M{}))
	if _, err := to.ImportSettings(string(file), M{}); err != nil {
		t.Fatal(err)
	}
	s := to.settings()
	if !jsonEqual(s["ownIcons"], L{near}) || Str(s["appIcon"]) != "custom" || Path(s, "theme", "iconImg") != near["url"] || Str(Path(s, "theme", "preset")) != "light" {
		t.Fatalf("после загрузки: %s %v %s", jsonStr(s["ownIcons"]), s["appIcon"], jsonStr(s["theme"]))
	}
}
