// mktar собирает .tar.gz из папки с правами Unix: исполняемые файлы (UniConnect, bin/uniconnect-core) получают 0755.
// Нужен потому, что на Windows tar.exe не умеет ставить бит запуска, и после распаковки в Linux/macOS программа не запустилась бы.
//
//	go run ./tools/mktar -dir <папка с UniConnect/> -o UniConnect-2.0.0-linux-x64.tar.gz
package main

import (
	"archive/tar"
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	dir := flag.String("dir", "", "папка, внутри которой лежит UniConnect/")
	out := flag.String("o", "", "куда писать .tar.gz")
	flag.Parse()
	if *dir == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	f, err := os.Create(*out)
	must(err)
	defer f.Close()
	gz, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	tw := tar.NewWriter(gz)
	n := 0
	must(filepath.WalkDir(*dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == *dir {
			return err
		}
		rel, _ := filepath.Rel(*dir, p)
		rel = filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		h := &tar.Header{Name: rel, ModTime: info.ModTime(), Uid: 0, Gid: 0, Uname: "root", Gname: "root"}
		switch {
		case d.IsDir():
			h.Typeflag, h.Name, h.Mode = tar.TypeDir, rel+"/", 0o755
			return tw.WriteHeader(h)
		case !d.Type().IsRegular():
			return nil
		}
		h.Typeflag, h.Size, h.Mode = tar.TypeReg, info.Size(), 0o644
		if base := filepath.Base(rel); base == "UniConnect" || strings.HasPrefix(base, "uniconnect-core") || strings.HasSuffix(base, ".sh") {
			h.Mode = 0o755
		}
		must(tw.WriteHeader(h))
		src, err := os.Open(p)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(tw, src)
		n++
		return err
	}))
	must(tw.Close())
	must(gz.Close())
	fmt.Printf("%s: %d файлов\n", *out, n)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "mktar:", err)
		os.Exit(1)
	}
}
