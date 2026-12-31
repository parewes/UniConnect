package app

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Свои картинки пользователя (фон, кнопка подключения, значки) лежат файлами в config/assets,
// в настройках — только ссылка: иначе мегабайтные GIF уходили бы в окно с каждым обновлением состояния.

var assetKinds = map[string]bool{"bg": true, "power": true, "icon": true, "tray": true, "font": true, "webbg": true, "webfont": true}
var fontExt = map[string]bool{"ttf": true, "otf": true, "woff": true, "woff2": true}
var reDataURL = regexp.MustCompile(`^data:image/(png|jpeg|jpg|gif|webp);base64,`)

const maxAsset = 20 << 20

func (b *Backend) AssetDir() string { return filepath.Join(b.DataDir, "assets") }

func (b *Backend) SaveAsset(kind, dataURL, fileName string) (M, error) {
	if !assetKinds[kind] {
		return nil, errors.New("Неизвестный тип картинки")
	}
	m := reDataURL.FindStringSubmatch(dataURL)
	if kind == "font" || kind == "webfont" { // шрифт: тип по расширению файла (браузер часто не знает MIME шрифтов)
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(fileName), "."))
		i := strings.Index(dataURL, ";base64,")
		if !fontExt[ext] || !strings.HasPrefix(dataURL, "data:") || i < 0 {
			return nil, errors.New("Нужен файл шрифта: .ttf, .otf, .woff или .woff2")
		}
		m = []string{dataURL[:i+8], ext}
	}
	if m == nil {
		return nil, errors.New("Нужна картинка PNG, JPG, GIF или WebP")
	}
	data, err := base64.StdEncoding.DecodeString(dataURL[len(m[0]):])
	if err != nil {
		return nil, errors.New("Картинка повреждена")
	}
	if len(data) > maxAsset {
		return nil, fmt.Errorf("Картинка больше %d МБ", maxAsset>>20)
	}
	ext := map[string]string{"jpeg": "jpg"}[m[1]]
	if ext == "" {
		ext = m[1]
	}
	_ = os.MkdirAll(b.AssetDir(), 0o755)
	if kind != "icon" { // своих иконок может быть много, остальные картинки — по одной
		b.RemoveAsset(kind, "")
	}
	sum := sha1.Sum(data)
	name := fmt.Sprintf("%s-%s.%s", kind, hex.EncodeToString(sum[:4]), ext)
	if err := os.WriteFile(filepath.Join(b.AssetDir(), name), data, 0o644); err != nil {
		return nil, err
	}
	return M{"url": "/user-assets/" + name, "kind": kind, "size": len(data), "animated": ext == "gif" || ext == "webp"}, nil
}

// RemoveAsset убирает картинку по ссылке, а без ссылки — все картинки этого вида.
func (b *Backend) RemoveAsset(kind, url string) {
	entries, _ := os.ReadDir(b.AssetDir())
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), kind+"-") && (url == "" || url == "/user-assets/"+e.Name()) {
			_ = os.Remove(filepath.Join(b.AssetDir(), e.Name()))
		}
	}
}

var reIconURL = regexp.MustCompile(`^/user-assets/icon-[0-9a-f]{8}\.(png|jpg|gif|webp)$`)

const maxIcons = 24

func (b *Backend) hasAsset(url string) bool {
	_, err := os.Stat(filepath.Join(b.AssetDir(), filepath.Base(url)))
	return err == nil
}

// normalizeIcons — список своих иконок: только сохранённые файлы и без повторов.
func (b *Backend) normalizeIcons(list L) L {
	out, seen := L{}, map[string]bool{}
	for _, x := range objs(list) {
		url, name := Str(x["url"]), []rune(strings.TrimSpace(Str(x["name"])))
		if !reIconURL.MatchString(url) || seen[url] || len(out) >= maxIcons || !b.hasAsset(url) {
			continue
		}
		seen[url] = true
		if len(name) == 0 {
			name = []rune("Своя")
		}
		out = append(out, M{"url": url, "name": string(name[:min(len(name), 40)])})
	}
	return out
}

// keepAssets — картинки лежат файлами и в резервную копию не входят. Настройки с другого компьютера не должны ссылаться
// на файлы, которых здесь нет, и терять свои иконки этого компьютера.
func (b *Backend) keepAssets(patch M) {
	theme := CopyM(Obj(patch["theme"]))
	for _, k := range []string{"bg", "powerImg", "iconImg", "trayImg", "fontUrl"} {
		if u := Str(theme[k]); strings.HasPrefix(u, "/user-assets/") && !b.hasAsset(u) {
			delete(theme, k)
		}
	}
	if Obj(patch["theme"]) != nil {
		patch["theme"] = theme
	}
	if Str(patch["appIcon"]) == "custom" && Str(theme["iconImg"]) == "" {
		delete(patch, "appIcon")
	}
	if v, ok := patch["ownIcons"]; ok {
		b.mu.Lock()
		have := Arr(b.settings()["ownIcons"])
		b.mu.Unlock()
		patch["ownIcons"] = append(append(L{}, have...), Arr(v)...)
	}
}

// ---------- значок окна, трея и ярлыков ----------

func (b *Backend) IconDir() string { return filepath.Join(b.DataDir, "appicon") }

func decodePNG(s string) []byte {
	const p = "data:image/png;base64,"
	if !strings.HasPrefix(s, p) {
		return nil
	}
	d, err := base64.StdEncoding.DecodeString(s[len(p):])
	if err != nil || len(d) < 24 || string(d[1:4]) != "PNG" {
		return nil
	}
	return d
}

// makeICO — ICO из PNG разных размеров (PNG внутри ICO Windows понимает с Vista).
func makeICO(pngs [][]byte) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, []uint16{0, 1, uint16(len(pngs))})
	off := 6 + 16*len(pngs)
	for _, p := range pngs {
		w := binary.BigEndian.Uint32(p[16:20]) // ширина из заголовка IHDR
		hgt := binary.BigEndian.Uint32(p[20:24])
		bw, bh := byte(w), byte(hgt)
		if w >= 256 {
			bw = 0
		}
		if hgt >= 256 {
			bh = 0
		}
		buf.Write([]byte{bw, bh, 0, 0})
		_ = binary.Write(&buf, binary.LittleEndian, []uint16{1, 32})
		_ = binary.Write(&buf, binary.LittleEndian, []uint32{uint32(len(p)), uint32(off)})
		off += len(p)
	}
	for _, p := range pngs {
		buf.Write(p)
	}
	return buf.Bytes()
}

// SetAppIcon — окно присылает значок, нарисованный на canvas: для окна (несколько размеров) и для трея (по состояниям).
func (b *Backend) SetAppIcon(o M, apply func(changed bool)) error {
	var winPNG [][]byte
	for _, k := range []string{"16", "24", "32", "48", "64", "256"} {
		if p := decodePNG(Str(Path(o, "winSizes", k))); p != nil {
			winPNG = append(winPNG, p)
		}
	}
	if len(winPNG) == 0 {
		if p := decodePNG(Str(o["win"])); p != nil {
			winPNG = append(winPNG, p)
		}
	}
	if len(winPNG) == 0 {
		return errors.New("Нет картинки значка")
	}
	_ = os.MkdirAll(b.IconDir(), 0o755)
	ico := makeICO(winPNG)
	file := filepath.Join(b.IconDir(), "app.ico")
	old, _ := os.ReadFile(file)
	changed := !bytes.Equal(old, ico)
	if changed {
		if err := os.WriteFile(file, ico, 0o644); err != nil {
			return err
		}
	}
	for _, st := range []string{"off", "on", "connecting", "error"} {
		if p := decodePNG(Str(Path(o, "tray", st))); p != nil {
			_ = os.WriteFile(filepath.Join(b.IconDir(), "tray-"+st+".ico"), makeICO([][]byte{p}), 0o644)
		}
	}
	if apply != nil {
		apply(changed)
	}
	b.mu.Lock()
	linksOld := Int(b.state["iconLinksV"]) < 3 // раньше ярлыки ссылались на один и тот же app.ico, и Проводник держал старую картинку
	b.state["iconLinksV"] = 3
	b.mu.Unlock()
	if changed || linksOld {
		// у каждой картинки своё имя файла: Проводник и панель задач кэшируют значок по пути, иначе смена не видна
		sum := sha1.Sum(ico)
		link := filepath.Join(b.IconDir(), "app-"+hex.EncodeToString(sum[:4])+".ico")
		if err := os.WriteFile(link, ico, 0o644); err == nil {
			if old, _ := filepath.Glob(filepath.Join(b.IconDir(), "app-*.ico")); len(old) > 0 {
				for _, f := range old {
					if f != link {
						_ = os.Remove(f)
					}
				}
			}
			go b.safe(func() {
				if err := setShortcutIcon(link); err != nil {
					b.Log("Значок ярлыков не обновился: " + err.Error())
				}
			})
		}
	}
	return nil
}

var _ = time.Now

var errNoDialog = errors.New("нет системного окна")

// SaveTextFile — экспорт настроек через системное окно «Сохранить как» (а не через загрузки браузера).
func (b *Backend) SaveTextFile(o M) (any, error) {
	name, kind := OrS(Str(o["name"]), "UniConnect.json"), "JSON (*.json)|*.json"
	if strings.HasSuffix(strings.ToLower(name), ".txt") {
		kind = "Текст (*.txt)|*.txt"
	}
	p, err := saveFileDialog(name, OrS(Str(o["title"]), "Сохранить"), kind+"|Все файлы (*.*)|*.*")
	if err == errNoDialog {
		return nil, nil // окно скачает файл само
	}
	if err != nil {
		return nil, err
	}
	if p == "" {
		return M{"canceled": true}, nil
	}
	if err := os.WriteFile(p, []byte(Str(o["text"])), 0o644); err != nil {
		return nil, err
	}
	return M{"path": p}, nil
}

// SetTitleBar — цвет заголовка окна под тему (Windows 11; в Windows 10 — тёмный или светлый).
func (b *Backend) SetTitleBar(o M, apply func(M)) {
	tb := M{"bg": Str(o["bg"]), "text": Str(o["text"]), "dark": Truthy(o["dark"])}
	if menu := menuLook(Obj(o["menu"])); len(menu) > 0 {
		tb["menu"] = menu
	}
	b.mu.Lock()
	same := jsonEqual(b.state["titleBar"], tb)
	b.state["titleBar"] = tb
	b.mu.Unlock()
	if !same {
		b.save()
	}
	if apply != nil {
		apply(tb)
	}
}

var reHexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// menuLook — цвета темы для меню трея (desktop/traymenu): меню рисуется и тогда, когда окно закрыто, поэтому они хранятся в настройках.
func menuLook(m M) M {
	out := M{}
	for _, k := range []string{"panel", "panel2", "text", "muted", "border", "accent", "accent2", "ok", "warn", "bad"} {
		if s := Str(m[k]); reHexColor.MatchString(s) {
			out[k] = s
		}
	}
	if r, ok := Num(m["radius"]); ok && r >= 0 && r <= 40 {
		out["radius"] = r
	}
	if f := Str(m["font"]); f != "" && len(f) <= 20 {
		out["font"] = f
	}
	return out
}

func (b *Backend) TitleBar() M {
	b.mu.Lock()
	defer b.mu.Unlock()
	return CopyM(Or(Obj(b.state["titleBar"]), M{}))
}
