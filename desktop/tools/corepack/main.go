// corepack кладёт три сборки UniConnect Core рядом с программой и пишет их описание, bin/cores.json: по нему программа узнаёт
// профиль, размер и контрольную сумму каждого файла (desktop/app/cores.go).
//
//	go run ./tools/corepack -from <папка со сборками и SHA256SUMS> -to <UniConnect/bin> [-os windows] [-arch amd64]
//
// Файл, чья сумма не совпала с SHA256SUMS, не берётся.
package main

import (
	"bufio"
	"compress/flate"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type entry struct {
	Profile string `json:"profile"`
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	Packed  int64  `json:"packed"`
}

type counter int64

func (c *counter) Write(p []byte) (int, error) { *c += counter(len(p)); return len(p), nil }

func main() {
	from := flag.String("from", "", "папка со сборками ядра")
	to := flag.String("to", "", "папка bin программы")
	system := flag.String("os", runtime.GOOS, "")
	arch := flag.String("arch", runtime.GOARCH, "")
	flag.Parse()
	if err := pack(*from, *to, *system, *arch); err != nil {
		fmt.Fprintln(os.Stderr, "corepack:", err)
		os.Exit(1)
	}
}

func sums(file string) (map[string]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	for s := bufio.NewScanner(f); s.Scan(); {
		if sum, name, ok := strings.Cut(strings.TrimSpace(s.Text()), " "); ok {
			out[strings.TrimLeft(name, " *")] = strings.ToLower(sum)
		}
	}
	return out, nil
}

func pack(from, to, system, arch string) error {
	want, err := sums(filepath.Join(from, "SHA256SUMS"))
	if err != nil {
		return err
	}
	name, ext := map[string]string{"amd64": "x64"}[arch], ""
	if name == "" {
		name = arch
	}
	if system == "windows" {
		ext = ".exe"
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	version := ""
	var list []entry
	for _, profile := range []string{"lite", "adaptive", "full"} {
		found, _ := filepath.Glob(filepath.Join(from, fmt.Sprintf("uniconnect-core-%s-*-%s-%s%s", profile, system, name, ext)))
		if len(found) != 1 {
			return fmt.Errorf("%s для %s/%s: файлов %d, а нужен один", profile, system, name, len(found))
		}
		file := filepath.Base(found[0])
		v := strings.TrimSuffix(strings.TrimPrefix(file, "uniconnect-core-"+profile+"-"), "-"+system+"-"+name+ext)
		if version != "" && v != version {
			return fmt.Errorf("разные версии: %s и %s", version, v)
		}
		version = v
		e, err := copyCore(found[0], filepath.Join(to, file))
		if err != nil {
			return err
		}
		if want[file] == "" || e.SHA256 != want[file] {
			return fmt.Errorf("%s: контрольная сумма не та, что в SHA256SUMS", file)
		}
		e.Profile, e.File = profile, file
		list = append(list, e)
		fmt.Printf("%s: %.1f МБ, сжатый %.1f МБ\n", file, float64(e.Size)/(1<<20), float64(e.Packed)/(1<<20))
	}
	b, err := json.MarshalIndent(struct {
		Version string  `json:"version"`
		Cores   []entry `json:"cores"`
	}{version, list}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(to, "cores.json"), append(b, '\n'), 0o644)
}

func copyCore(from, to string) (e entry, err error) {
	in, err := os.Open(from)
	if err != nil {
		return
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return
	}
	h, packed := sha256.New(), counter(0)
	z, _ := flate.NewWriter(&packed, flate.BestCompression)
	if e.Size, err = io.Copy(io.MultiWriter(out, h, z), in); err == nil {
		err = z.Close()
	}
	if e2 := out.Close(); err == nil {
		err = e2
	}
	e.SHA256, e.Packed = hex.EncodeToString(h.Sum(nil)), int64(packed)
	return
}
