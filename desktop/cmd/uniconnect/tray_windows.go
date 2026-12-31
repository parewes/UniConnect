package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"fyne.io/systray"

	. "github.com/parewes/UniConnect/desktop/logic"
	"github.com/parewes/UniConnect/desktop/traymenu"
)

/* ---------- меню трея: одно содержание, два вида ----------
   Обычно меню рисуем сами, в цветах темы (traymenu). Меню Windows с теми же пунктами остаётся запасным: для высокой контрастности и на
   случай, если своё не открылось. */

var reFlag = regexp.MustCompile(`^\s*[\x{1F1E6}-\x{1F1FF}]{2}\s*`)

func flagless(name string) string { return OrS(reFlag.ReplaceAllString(name, ""), name) }

func trayObjs(v any) []M {
	var out []M
	for _, x := range Arr(v) {
		if m := Obj(x); m != nil {
			out = append(out, m)
		}
	}
	return out
}

// trayModel — что сейчас показать в меню.
func trayModel(st M) traymenu.Menu {
	state := Str(Path(st, "status", "state"))
	on := state == "on" || state == "connecting"
	mainOff := state == "on" && Truthy(Path(st, "status", "mainOff"))
	routes, sel, name := Int(Path(st, "status", "routes")), Str(st["selectedServerId"]), ""
	var servers []traymenu.Item
	for _, x := range trayObjs(st["servers"]) {
		id := Str(x["id"])
		if id == sel {
			name = flagless(Str(x["name"]))
		}
		if Truthy(x["supported"]) {
			servers = append(servers, traymenu.Item{Title: flagless(Str(x["name"])), Checked: id == sel, Do: func() { _ = backend.SelectServer(id) }})
		}
	}
	m := traymenu.Menu{Title: "UniConnect", State: map[string]string{"on": "Подключено", "connecting": "Подключение…", "error": "Ошибка подключения"}[state], Tone: map[string]string{"on": "on", "connecting": "wait", "error": "bad"}[state]}
	if m.State == "" {
		m.State = "Отключено"
	}
	main := traymenu.Item{Icon: "power", Title: "Подключить", Main: true, Do: func() { _ = backend.Toggle() }}
	switch {
	case mainOff:
		m.State, m.Tone, main.Title = "VPN выключен", "", "Включить VPN"
		if routes > 0 {
			m.State += fmt.Sprintf(" · маршрутов: %d", routes)
		}
	case on:
		main.Title, main.Danger = "Отключить VPN", true
		if routes > 0 {
			main.Note = "маршруты останутся"
		}
	}
	if name != "" && !mainOff {
		m.State += " · " + name
	}
	warp := Truthy(Path(st, "warp", "on"))
	m.Items = []traymenu.Item{main,
		{Icon: "window", Title: "Открыть UniConnect", Do: showWindow},
		{Icon: "wand", Title: "Авто-выбор сервера", Disabled: len(servers) == 0, Do: func() {
			backend.Log("Подключаюсь: «Авто-выбор сервера» в трее.")
			_, _ = backend.AutoConnect(M{})
		}}}
	if len(servers) > 0 {
		m.Items = append(m.Items, traymenu.Item{Icon: "servers", Title: "Сервер", Note: name, Sub: servers})
	}
	m.Items = append(m.Items, traymenu.Item{Icon: "globe", Title: "WARP", Switch: &warp, Do: func() { _, _ = backend.SetWarp(!warp, nil) }})
	exit := traymenu.Item{Icon: "exit", Title: "Выход", Danger: true, Gap: true, Do: systray.Quit}
	if on {
		m.Items = append(m.Items, traymenu.Item{Icon: "stop", Title: "Выключить всё", Note: "VPN и маршруты", Gap: true, Do: func() { backend.Disconnect() }})
		exit.Note, exit.Gap = "VPN отключится", false
	}
	m.Items = append(m.Items, exit)
	return m
}

/* ---- своё меню ---- */

var trayPlain atomic.Bool // своё меню не открылось: до перезапуска программы работает обычное

// styleTray — правая кнопка открывает своё меню, а если человеку нужна высокая контрастность — меню Windows.
func styleTray() {
	if trayPlain.Load() || traymenu.Plain() {
		systray.SetOnSecondaryTapped(nil)
		return
	}
	systray.SetOnSecondaryTapped(func() {
		go func() {
			m := trayModel(backend.PublicState())
			m.Picture = trayPicture()
			if err := traymenu.Show(m, traymenu.LookFrom(Obj(backend.TitleBar()["menu"]))); err != nil {
				backend.Log(err.Error() + ". Дальше в трее будет обычное меню Windows.")
				trayPlain.Store(true)
				styleTray()
			}
		}()
	})
}

// trayPicture — значок программы, выбранный в «Оформлении».
func trayPicture() image.Image {
	b, err := os.ReadFile(filepath.Join(backend.IconDir(), "app.ico"))
	if err == nil {
		b = biggestPNG(b)
	}
	if len(b) == 0 {
		b, _ = webFS.ReadFile("web/assets/icon.png")
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return img
}

// biggestPNG — самая крупная картинка из файла ICO; картинки в нём лежат в PNG (так их пишет app.SetAppIcon).
func biggestPNG(ico []byte) (best []byte) {
	if len(ico) < 6 {
		return nil
	}
	for i := range int(binary.LittleEndian.Uint16(ico[4:])) {
		at := 6 + i*16
		if at+16 > len(ico) {
			return
		}
		size, from := int(binary.LittleEndian.Uint32(ico[at+8:])), int(binary.LittleEndian.Uint32(ico[at+12:]))
		if size > len(best) && from > 0 && size > 0 && from <= len(ico)-size && bytes.HasPrefix(ico[from:], []byte("\x89PNG")) {
			best = ico[from : from+size]
		}
	}
	return
}

/* ---- запасное меню Windows ---- */

var (
	trayMu   sync.Mutex
	traySig  string
	trayDone chan struct{}
)

// onClick — обработчик пункта меню; при перестройке меню старые обработчики завершаются.
func onClick(it *systray.MenuItem, done chan struct{}, fn func()) {
	if fn == nil {
		return
	}
	go func() {
		for {
			select {
			case <-it.ClickedCh:
				go func() {
					defer func() { _ = recover() }()
					fn()
				}()
			case <-done:
				return
			}
		}
	}()
}

func buildTrayMenu(st M) {
	m := trayModel(st)
	var sig strings.Builder
	sig.WriteString(m.State)
	for _, it := range m.Items {
		fmt.Fprint(&sig, "|", it.Title, it.Note, it.Disabled, it.Switch != nil && *it.Switch)
		for _, x := range it.Sub {
			fmt.Fprint(&sig, ";", x.Title, x.Checked)
		}
	}
	trayMu.Lock()
	defer trayMu.Unlock()
	if sig.String() == traySig {
		return
	}
	traySig = sig.String()
	if trayDone != nil {
		close(trayDone)
	}
	done := make(chan struct{})
	trayDone = done
	systray.ResetMenu()
	systray.AddMenuItem(m.Title+": "+m.State, "").Disable()
	systray.AddSeparator()
	for _, it := range m.Items {
		if it.Gap {
			systray.AddSeparator()
		}
		title := it.Title
		if it.Note != "" && len(it.Sub) == 0 {
			title += " (" + it.Note + ")"
		}
		var row *systray.MenuItem
		if it.Switch != nil {
			row = systray.AddMenuItemCheckbox(title, "", *it.Switch)
		} else {
			row = systray.AddMenuItem(title, "")
		}
		if it.Disabled {
			row.Disable()
		}
		for i, x := range it.Sub {
			if i == 40 { // длиннее меню Windows на экран не помещается
				break
			}
			onClick(row.AddSubMenuItemCheckbox(x.Title, "", x.Checked), done, x.Do)
		}
		onClick(row, done, it.Do)
	}
}
