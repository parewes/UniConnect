package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	. "github.com/parewes/UniConnect/desktop/logic"
)

// Три сборки одного ядра UniConnect Core лежат рядом с программой (папка bin) вместе с описанием cores.json: какой файл к
// какому профилю относится, его размер и контрольная сумма. Работает тот, что выбран в настройках (coreProfile); файлы при
// переключении не подменяются, поэтому вернуться к прежнему можно всегда.

const (
	coreLite     = "lite"
	coreAdaptive = "adaptive" // стандартный
	coreFull     = "full"
)

// errSwap — работающее ядро нельзя перенастроить на ходу: вместо него запускается другое.
var errSwap = &errRestart{"core"}

var coreProfiles = []struct{ ID, Name, About string }{
	{coreLite, "Лёгкое (Core Lite)", "Самое маленькое: современные протоколы, TUN, правила, DNS и группы серверов. Обхода блокировок без сервера в нём нет."},
	{coreAdaptive, "Стандартное (Core Lite Adaptive)", "Подходит почти всем: всё, что в лёгком, и собственный обход блокировок, который сам подбирает, как открыть сервис без сервера."},
	{coreFull, "Полное (Core Full)", "Всё из стандартного, рабочие VPN (OpenVPN, OpenConnect, IKEv2, L2TP/IPsec) и редкие протоколы: Snell, ShadowsocksR, Hysteria 1, Mieru, Sudoku, gost relay, restls. Нужно, если сервер с другим ядром не заработал."},
}

func coreProfileName(id string) string {
	for _, p := range coreProfiles {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

type coreFile struct {
	Profile string `json:"profile"`
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	Packed  int64  `json:"packed"` // сколько занимает при скачивании
}

type coreManifest struct {
	Version string     `json:"version"`
	Cores   []coreFile `json:"cores"`
}

func (c *Core) binDirs() []string {
	return []string{filepath.Join(c.RootDir, "bin"), c.RootDir, filepath.Join(c.RootDir, "app", "bin")}
}

// manifest — описание ядер рядом с программой; nil — его нет (одно ядро, как раньше).
func (c *Core) manifest() (*coreManifest, string) {
	for _, dir := range c.binDirs() {
		b, err := os.ReadFile(filepath.Join(dir, "cores.json"))
		if err != nil {
			continue
		}
		var m coreManifest
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		m.Cores = slices.DeleteFunc(m.Cores, func(f coreFile) bool {
			return f.File == "" || f.File != filepath.Base(f.File) || len(f.SHA256) != 64 || !slices.ContainsFunc(coreProfiles, func(p struct{ ID, Name, About string }) bool { return p.ID == f.Profile })
		})
		if len(m.Cores) > 0 {
			return &m, dir
		}
	}
	return nil, ""
}

// fileOf — файл профиля; «» — такого профиля рядом с программой нет.
func (c *Core) fileOf(profile string) (string, *coreFile) {
	m, dir := c.manifest()
	if m == nil {
		return "", nil
	}
	for i := range m.Cores {
		if f := filepath.Join(dir, m.Cores[i].File); m.Cores[i].Profile == profile && exists(f) {
			return f, &m.Cores[i]
		}
	}
	return "", nil
}

// Profile — профиль, который работает или запустится: выбранный, а если его файла нет — стандартный или любой другой.
func (c *Core) Profile() string {
	c.mu.Lock()
	want := c.want
	c.mu.Unlock()
	for _, p := range []string{want, coreAdaptive, coreFull, coreLite} {
		if f, _ := c.fileOf(p); p != "" && f != "" {
			return p
		}
	}
	return ""
}

// SetProfile — каким ядром пользоваться дальше. Работающего ядра не касается.
func (c *Core) SetProfile(p string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.want != p {
		c.want, c.ver, c.feats = p, "", nil
	}
}

// Verify — тот ли это файл, что описан в cores.json. Сумма считается один раз для каждого состояния файла.
func (c *Core) Verify(file string) error {
	m, dir := c.manifest()
	if m == nil || filepath.Dir(file) != dir {
		return nil // прежняя установка с одним ядром: сравнить не с чем
	}
	i := slices.IndexFunc(m.Cores, func(f coreFile) bool { return f.File == filepath.Base(file) })
	if i < 0 {
		return nil
	}
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	key := fmt.Sprint(file, " ", info.Size(), " ", info.ModTime().UnixNano(), " ", m.Cores[i].SHA256)
	c.mu.Lock()
	good := c.checked == key
	c.mu.Unlock()
	if good {
		return nil
	}
	sum, err := fileSum(file)
	if err != nil {
		return err
	}
	if !strings.EqualFold(sum, m.Cores[i].SHA256) {
		return fmt.Errorf("Файл ядра %s повреждён или подменён: контрольная сумма не совпадает. Переустановите программу.", m.Cores[i].File)
	}
	c.mu.Lock()
	c.checked = key
	c.mu.Unlock()
	return nil
}

func fileSum(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ask1 — вывод одной команды ядра.
func ask1(bin string, wait time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	hideWindow(cmd)
	return cmd.Output()
}

// protocolsOf — что умеет файл ядра, словами для окна.
func protocolsOf(bin string) (names, features []string) {
	out, err := ask1(bin, 8*time.Second, "protocols")
	if err != nil {
		return
	}
	var list []M
	if json.Unmarshal(out, &list) != nil {
		return
	}
	for _, p := range list {
		name, _, _ := strings.Cut(Str(p["name"]), ":")
		switch Str(p["kind"]) {
		case "protocol", "":
			names = append(names, name)
		case "transport", "multiplexer":
			features = append(features, name)
		}
	}
	return
}

// unusable — какие из серверов это ядро не запустит: id → почему.
func (b *Backend) unusable(bin string, servers []M) (map[string]string, error) {
	cfg, warnings := ServersConfig(servers)
	out := map[string]string{}
	for id, why := range warnings {
		out[id] = why
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	_ = os.MkdirAll(b.core.Dir, 0o755)
	f, err := os.CreateTemp(b.core.Dir, "servers-*.json") // в файле ключи серверов: он живёт долю секунды
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	raw, err := ask1(bin, 20*time.Second, "engines", "-c", f.Name())
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, errors.New(strings.TrimSpace(reANSI.ReplaceAllString(string(exit.Stderr), "")))
		}
		return nil, err
	}
	var list []M
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	for _, e := range list {
		if why := Str(e["why"]); why != "" {
			id, _, _ := strings.Cut(Str(e["tag"]), "-via") // мост цепочки: не работает и сервер за ним
			out[id] = why
		}
	}
	return out, nil
}

// whyRu — причина ядра по-русски.
func whyRu(why string) string {
	if what, ok := strings.CutSuffix(why, " is only in UniConnect Core Full"); ok {
		what = strings.TrimPrefix(what[strings.LastIndex(what, ": ")+1:], " ")
		what = strings.TrimPrefix(what, "the protocol ")
		return what + " есть только в UniConnect Core Full"
	}
	return why
}

// CoreProfiles — ядра для настроек: что это, сколько весит, что умеет и какие ваши серверы с ним не заработают.
func (b *Backend) CoreProfiles() (M, error) {
	m, _ := b.core.manifest()
	if m == nil {
		return M{"single": true, "version": b.core.Version(), "list": L{}}, nil
	}
	b.mu.Lock()
	servers := withoutGroups(b.servers())
	b.mu.Unlock()
	current := b.core.Profile()
	list := L{}
	for _, p := range coreProfiles {
		x := M{"id": p.ID, "name": p.Name, "about": p.About, "current": p.ID == current, "here": false}
		file, f := b.core.fileOf(p.ID)
		if f == nil {
			list = append(list, x)
			continue
		}
		x["here"], x["size"], x["packed"], x["file"] = true, f.Size, f.Packed, f.File
		if err := b.core.Verify(file); err != nil {
			x["error"] = err.Error()
			list = append(list, x)
			continue
		}
		names, features := protocolsOf(file)
		x["protocols"], x["features"] = ToL(names), ToL(features)
		if missing, err := b.unusable(file, servers); err != nil {
			x["error"] = "Ядро не ответило: " + strings.SplitN(err.Error(), "\n", 2)[0]
		} else {
			lost := L{}
			for _, s := range servers {
				if why := missing[Str(s["id"])]; why != "" {
					lost = append(lost, M{"id": s["id"], "name": s["name"], "why": whyRu(why)})
				}
			}
			x["missing"] = lost
		}
		list = append(list, x)
	}
	arch := map[string]string{"amd64": "x64", "arm64": "ARM64"}[runtime.GOARCH]
	return M{"single": false, "version": m.Version, "arch": OrS(arch, runtime.GOARCH), "os": osName, "current": current, "list": list}, nil
}

// SetCoreProfile — перейти на другое ядро. Сначала проверяется файл и то, что выбранный сервер в новом ядре есть; настройки,
// подписки и маршруты не меняются. VPN при этом перезапускается (соединения через него открываются заново), прямой выход на эти
// секунды закрыт. Не запустилось новое — возвращается прежнее.
func (b *Backend) SetCoreProfile(id string) (M, error) {
	if !slices.ContainsFunc(coreProfiles, func(p struct{ ID, Name, About string }) bool { return p.ID == id }) {
		return nil, errors.New("Такого ядра нет")
	}
	file, _ := b.core.fileOf(id)
	if file == "" {
		return nil, fmt.Errorf("Файла %s рядом с программой нет. Переустановите программу или скачайте полный комплект.", coreProfileName(id))
	}
	if err := b.core.Verify(file); err != nil {
		return nil, err
	}
	before := b.core.Profile()
	if id == before {
		return b.CoreProfiles()
	}
	b.mu.Lock()
	servers := withoutGroups(b.servers())
	selected := Str(b.state["selectedServerId"])
	z := Obj(b.state["zapret"])
	own := isWindows && Truthy(z["enabled"]) && zOwnEngine(z)
	b.mu.Unlock()
	missing, err := b.unusable(file, servers)
	if err != nil {
		return nil, fmt.Errorf("%s не ответило: %s", coreProfileName(id), strings.SplitN(err.Error(), "\n", 2)[0])
	}
	if why := missing[selected]; why != "" {
		return nil, fmt.Errorf("Выбранный сервер в %s не заработает: %s. Выберите другой сервер или оставьте нынешнее ядро.", coreProfileName(id), whyRu(why))
	}
	if own && id == coreLite {
		return nil, errors.New("Сейчас сервисы открывает собственный адаптивный модуль, а в Core Lite его нет. Выключите Zapret или выберите Core Lite Adaptive.")
	}
	b.keepProfile(id)
	b.Log(fmt.Sprintf("Ядро: %s вместо %s.", coreProfileName(id), coreProfileName(before)))
	if b.statusState() == "on" {
		b.coreSwap.Store(true)
		err := b.Connect()
		b.coreSwap.Store(false)
		b.mu.Lock()
		failed := Str(b.status["state"]) != "on" || Str(b.status["notApplied"]) != ""
		b.mu.Unlock()
		if err != nil || failed {
			b.keepProfile(before)
			b.Log("Новое ядро не запустилось, возвращаю " + coreProfileName(before) + ".")
			b.coreSwap.Store(true)
			again := b.Connect()
			b.coreSwap.Store(false)
			if err == nil {
				err = errors.New("VPN с новым ядром не заработал")
			}
			if again != nil {
				return nil, fmt.Errorf("%v. Прежнее ядро тоже не запустилось: %v", err, again)
			}
			return nil, fmt.Errorf("%s не запустилось (%s). Работает прежнее ядро.", coreProfileName(id), strings.SplitN(err.Error(), "\n", 2)[0])
		}
	}
	b.pushState()
	return b.CoreProfiles()
}

func (b *Backend) keepProfile(id string) {
	b.mu.Lock()
	b.settings()["coreProfile"] = id
	b.mu.Unlock()
	b.core.SetProfile(id)
	b.saveAndPush()
}
