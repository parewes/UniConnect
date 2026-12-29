// licpack кладёт рядом с программой лицензии всего, что внутри неё: папка licenses.
//
//	go run ./tools/licpack -core <исходники uniconnect-core> -to <UniConnect/licenses>
//	go run ./tools/licpack -core <…> -to <папка> -targets windows/amd64,linux/arm64    # ещё и для ядер других систем
//
// Библиотеки берутся не из списка, а из самой сборки (go list): что попало в файл, то и в libraries.txt. Библиотека без текста
// лицензии останавливает сборку. Запускать из папки desktop.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func main() {
	core := flag.String("core", "", "исходники uniconnect-core")
	to := flag.String("to", "", "куда положить")
	targets := flag.String("targets", "windows/amd64", "для каких систем собраны ядра, через запятую")
	flag.Parse()
	if err := pack(*core, *to, strings.Split(*targets, ",")); err != nil {
		fmt.Fprintln(os.Stderr, "licpack:", err)
		os.Exit(1)
	}
}

type module struct {
	Path, Version, Dir string
	Main               bool
	Replace            *module
}

type pkg struct {
	Dir        string
	EmbedFiles []string
	Module     *module
}

// library — чужая библиотека: где используется и тексты её лицензий, от корня к вложенным папкам.
type library struct {
	name  string // путь и версия
	dir   string
	in    []string
	files []string
}

var reLicence = regexp.MustCompile(`(?i)^(licen[cs]e|copying|copyright|unlicense|notice|patents)([._-][^.]*)?(\.(md|txt|libyaml))?$`)

// packages — из каких пакетов состоит программа, если собрать её так.
func packages(dir, target, tags, main string) ([]pkg, error) {
	goos, goarch, ok := strings.Cut(target, "/")
	if !ok {
		return nil, fmt.Errorf("не система и процессор: %q", target)
	}
	cmd := exec.Command("go", "list", "-deps", "-tags", tags, "-json=Dir,EmbedFiles,Module", main)
	cmd.Dir, cmd.Stderr = dir, os.Stderr
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list %s, %s: %w", main, target, err)
	}
	var list []pkg
	for d := json.NewDecoder(bytes.NewReader(out)); ; {
		var p pkg
		if err := d.Decode(&p); errors.Is(err, io.EOF) {
			return list, nil
		} else if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
}

// licences — файлы лицензий в папке dir и во всех выше неё, до корня библиотеки.
func licences(root, dir string) (out []string) {
	for {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if !e.IsDir() && reLicence.MatchString(e.Name()) {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
		if dir == root || len(dir) <= len(root) {
			return
		}
		dir = filepath.Dir(dir)
	}
}

func collect(libs map[string]*library, list []pkg, who string) {
	for _, p := range list {
		m := p.Module
		if m == nil || m.Main {
			continue
		}
		if m.Replace != nil {
			m = m.Replace
		}
		l := libs[m.Path]
		if l == nil {
			l = &library{name: strings.TrimSpace(m.Path + " " + m.Version), dir: m.Dir}
			libs[m.Path] = l
		}
		if !slices.Contains(l.in, who) {
			l.in = append(l.in, who)
		}
		dirs := []string{p.Dir}
		for _, f := range p.EmbedFiles { // у вложенного в программу файла бывает своя лицензия, рядом с ним
			dirs = append(dirs, filepath.Dir(filepath.Join(p.Dir, filepath.FromSlash(f))))
		}
		for _, d := range dirs {
			for _, f := range licences(m.Dir, d) {
				if !slices.Contains(l.files, f) {
					l.files = append(l.files, f)
				}
			}
		}
	}
}

func read(file string) (string, error) {
	b, err := os.ReadFile(file)
	return strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n")), err
}

// libraries — содержание и тексты; одинаковые тексты не повторяются.
func libraries(libs map[string]*library) (string, error) {
	var names []string
	for n := range libs {
		names = append(names, n)
	}
	slices.Sort(names)
	number, texts, index := map[string]int{}, []string{}, strings.Builder{}
	for _, n := range names {
		l := libs[n]
		if len(l.files) == 0 {
			return "", fmt.Errorf("у библиотеки %s нет текста лицензии", l.name)
		}
		slices.SortFunc(l.files, func(a, b string) int {
			if d := strings.Count(filepath.ToSlash(a), "/") - strings.Count(filepath.ToSlash(b), "/"); d != 0 {
				return d
			}
			return strings.Compare(a, b)
		})
		var refs []string
		for _, f := range l.files {
			t, err := read(f)
			if err != nil {
				return "", err
			}
			if number[t] == 0 {
				rel, _ := filepath.Rel(l.dir, f)
				texts = append(texts, fmt.Sprintf("%s: %s\n\n%s", l.name, filepath.ToSlash(rel), t))
				number[t] = len(texts)
			}
			if ref := fmt.Sprintf("[%d]", number[t]); !slices.Contains(refs, ref) {
				refs = append(refs, ref)
			}
		}
		fmt.Fprintf(&index, "%s\n    %s; тексты: %s\n", l.name, strings.Join(l.in, ", "), strings.Join(refs, " "))
	}
	out := strings.Builder{}
	fmt.Fprintf(&out, "Чужие библиотеки внутри UniConnect и UniConnect Core: %d. Список составлен по самой сборке.\nНомер в скобках — номер текста лицензии ниже.\n\n%s", len(names), index.String())
	for i, t := range texts {
		fmt.Fprintf(&out, "\n%s\n[%d] %s\n", strings.Repeat("=", 100), i+1, t)
	}
	return out.String(), nil
}

// source — ссылка на исходный код ровно этой сборки.
func source(dir, repo string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return "https://github.com/parewes/" + repo
	}
	return "https://github.com/parewes/" + repo + "/tree/" + strings.TrimSpace(string(out))
}

const about = `Лицензии всего, что лежит в папке программы

UniConnect (UniConnect.exe и установщик)
    Лицензия MIT: файл LICENSE рядом с программой.
    Исходный код: %s

UniConnect Core (bin\uniconnect-core-*.exe)
    GNU GPL версии 3: GPL-3.0.txt. Чей труд в нём использован: NOTICE-core.txt.
    Исходный код этой сборки: %s
    Собрать из него такие же файлы, байт в байт: scripts/build.sh.
    Это отдельная программа: UniConnect запускает её и передаёт ей настройки.

Библиотеки внутри обеих программ
    Список и тексты: libraries.txt. Язык Go и его стандартная библиотека: Go.txt.

WinDivert 2.2.2-A (bin\windivert), автор basil00
    LGPL-3.0 или GPL-2.0: текст лежит рядом с файлами. Файлы автора, без изменений: https://github.com/basil00/WinDivert

Wintun 0.14.1 (внутри ядра), WireGuard LLC
    Wintun.txt. Файл автора, без изменений: https://www.wintun.net

TG WS Proxy, автор Flowseal
    MIT: TG-WS-Proxy.txt. По его коду написан Telegram через WebSocket: https://github.com/Flowseal/tg-ws-proxy

WireGuard for Windows, WireGuard LLC
    MIT: WireGuard-for-Windows.txt. Оттуда обвязка фильтров Windows: https://git.zx2c4.com/wireguard-windows

Noto Color Emoji, Google
    SIL Open Font License 1.1: Noto-Emoji.txt. Это флаги в списке серверов: https://github.com/googlefonts/noto-emoji

Twemoji Country Flags
    Флаги внутри текста: часть шрифта Twemoji Mozilla, в которой оставлены только они.
    Рисунки: Copyright Twitter, Inc and other contributors, CC BY 4.0, https://creativecommons.org/licenses/by/4.0/

Simple Icons
    Значки сервисов, CC0 1.0: https://simpleicons.org. Сами знаки принадлежат их владельцам.

Списки адресов стран (geoip-*.srs внутри программы)
    Собраны проектами russia-v2ray-rules-dat (GPL-3.0, https://github.com/runetfreedom/russia-v2ray-rules-dat)
    и geoip (CC BY-SA 4.0 и GPL-3.0, https://github.com/Loyalsoldier/geoip).
    This product includes GeoLite2 data created by MaxMind, available from https://www.maxmind.com.
`

func pack(core, to string, targets []string) error {
	if core == "" || to == "" {
		return errors.New("нужны -core и -to")
	}
	libs := map[string]*library{}
	own, err := packages(".", "windows/amd64", "", "./cmd/uniconnect")
	if err != nil {
		return err
	}
	collect(libs, own, "UniConnect")
	for _, t := range targets {
		for _, p := range []struct{ tags, name string }{{"lite", "Core Lite"}, {"", "Core Lite Adaptive"}, {"full", "Core Full"}} {
			list, err := packages(core, t, p.tags, "./cmd/uniconnect-core")
			if err != nil {
				return err
			}
			if goos, _, _ := strings.Cut(t, "/"); len(targets) > 1 {
				p.name += map[string]string{"windows": " для Windows", "linux": " для Linux"}[goos]
			}
			collect(libs, list, p.name)
		}
	}
	text, err := libraries(libs)
	if err != nil {
		return err
	}
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	files := map[string]string{"README.txt": fmt.Sprintf(about, source(".", "UniConnect"), source(core, "uniconnect-core")), "libraries.txt": text}
	for name, from := range map[string][]string{
		"GPL-3.0.txt":               {filepath.Join(core, "LICENSE")},
		"NOTICE-core.txt":           {filepath.Join(core, "NOTICE")},
		"Go.txt":                    {filepath.Join(strings.TrimSpace(string(root)), "LICENSE"), filepath.Join(strings.TrimSpace(string(root)), "PATENTS")},
		"Wintun.txt":                {"../installer/licenses/Wintun.txt"},
		"Noto-Emoji.txt":            {"../installer/licenses/Noto-Emoji.txt"},
		"TG-WS-Proxy.txt":           {"../zapret/LICENSE-tg-ws-proxy.txt"},
		"WireGuard-for-Windows.txt": {"wfp/LICENSE-wireguard-windows.txt"},
	} {
		var parts []string
		for _, f := range from {
			t, err := read(filepath.FromSlash(f))
			if err != nil {
				return err
			}
			if t == "" {
				return fmt.Errorf("%s пуст", f)
			}
			parts = append(parts, t)
		}
		files[name] = strings.Join(parts, "\n\n")
	}
	if !strings.Contains(files["GPL-3.0.txt"], "GNU GENERAL PUBLIC LICENSE") || !strings.Contains(files["GPL-3.0.txt"], "END OF TERMS AND CONDITIONS") {
		return errors.New("LICENSE ядра — не полный текст GPL")
	}
	for name, t := range files {
		if err := os.WriteFile(filepath.Join(to, name), []byte(strings.TrimSpace(t)+"\n"), 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("лицензии: %s, чужих библиотек %d\n", to, len(libs))
	return nil
}
