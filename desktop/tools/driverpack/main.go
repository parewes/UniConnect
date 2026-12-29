// driverpack кладёт рядом с программой драйвер WinDivert для собственного Zapret: bin/windivert.
//
//	go run ./tools/driverpack -to <UniConnect/bin/windivert> [-zip WinDivert-2.2.2-A.zip]
//
// Берётся только архив автора (https://github.com/basil00/WinDivert, LGPL-3.0 или GPL-2.0). Суммы обоих файлов те же, что
// проверяет само ядро перед загрузкой (uni/adaptive/wire_windows.go): другой файл сюда не попадёт.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"time"
)

const link = "https://github.com/basil00/WinDivert/releases/download/v2.2.2/WinDivert-2.2.2-A.zip"

var want = map[string]string{ // путь в архиве после первой папки: сумма; пустая — текст лицензии
	"x64/WinDivert.dll":   "c1e060ee19444a259b2162f8af0f3fe8c4428a1c6f694dce20de194ac8d7d9a2",
	"x64/WinDivert64.sys": "8da085332782708d8767bcace5327a6ec7283c17cfb85e40b03cd2323a90ddc2",
	"LICENSE":             "",
}

func main() {
	to := flag.String("to", "", "куда положить")
	file := flag.String("zip", "", "уже скачанный архив автора")
	flag.Parse()
	if err := pack(*to, *file); err != nil {
		fmt.Fprintln(os.Stderr, "driverpack:", err)
		os.Exit(1)
	}
}

func fetch(file string) ([]byte, error) {
	if file != "" {
		return os.ReadFile(file)
	}
	var last error
	for i := range 4 {
		time.Sleep(time.Duration(i) * 3 * time.Second)
		res, err := (&http.Client{Timeout: 2 * time.Minute}).Get(link)
		if last = err; err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
		res.Body.Close()
		if err == nil && res.StatusCode == http.StatusOK {
			return b, nil
		}
		last = fmt.Errorf("HTTP %d, %v", res.StatusCode, err)
	}
	return nil, last
}

func pack(to, file string) error {
	if to == "" {
		return errors.New("не сказано, куда класть (-to)")
	}
	b, err := fetch(file)
	if err != nil {
		return err
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	found := 0
	for _, f := range z.File {
		_, name := path.Split(f.Name)
		for p, sum := range want {
			if ok, _ := path.Match("*/"+p, f.Name); !ok {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			data, err := io.ReadAll(io.LimitReader(r, 8<<20))
			r.Close()
			if err != nil {
				return err
			}
			if got := sha256.Sum256(data); sum != "" && hex.EncodeToString(got[:]) != sum {
				return fmt.Errorf("%s: контрольная сумма не та, что у файла автора", f.Name)
			}
			if err := os.WriteFile(filepath.Join(to, name), data, 0o644); err != nil {
				return err
			}
			found++
		}
	}
	if found != len(want) {
		return fmt.Errorf("в архиве нет нужных файлов: нашлось %d из %d", found, len(want))
	}
	fmt.Println("WinDivert 2.2.2-A:", to)
	return nil
}
