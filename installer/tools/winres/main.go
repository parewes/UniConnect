// winres: собирает .syso с ресурсами Windows (иконка, манифест, сведения о версии) без внешних утилит.
// Go-линковщик сам подхватывает *.syso из папки пакета.
//
//	go run ./tools/winres -ico icon.ico -manifest app.manifest -desc "UniConnect" -version 0.7.0 -o setup/rsrc_windows_amd64.syso
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	rtManifest  = 24
	lang        = 0x0409
)

type res struct {
	typ, id uint16
	data    []byte
}

func le(v ...any) []byte {
	var b bytes.Buffer
	for _, x := range v {
		binary.Write(&b, binary.LittleEndian, x)
	}
	return b.Bytes()
}

// ---------- иконка ----------
func iconResources(ico []byte) ([]res, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		return nil, fmt.Errorf("не .ico файл")
	}
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	var out []res
	group := le(uint16(0), uint16(1), uint16(n))
	for i := 0; i < n; i++ {
		e := ico[6+16*i : 6+16*i+16]
		size := binary.LittleEndian.Uint32(e[8:])
		off := binary.LittleEndian.Uint32(e[12:])
		if int(off+size) > len(ico) {
			return nil, fmt.Errorf("битая запись иконки %d", i)
		}
		id := uint16(i + 1)
		out = append(out, res{rtIcon, id, ico[off : off+size]})
		group = append(group, e[:8]...)        // ширина, высота, цвета, резерв, плоскости, бит
		group = append(group, le(size, id)...) // размер и номер ресурса вместо смещения
	}
	return append(out, res{rtGroupIcon, 1, group}), nil
}

// ---------- сведения о версии (VS_VERSIONINFO) ----------
type vnode struct {
	key      string
	value    []byte
	valueLen uint16 // в словах для текста, в байтах для двоичных данных
	text     bool
	children []vnode
}

func u16z(s string) []byte {
	r := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(r)*2+2)
	for _, c := range r {
		b = append(b, byte(c), byte(c>>8))
	}
	return append(b, 0, 0)
}

func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func (n vnode) bytes() []byte {
	typ := uint16(0)
	if n.text {
		typ = 1
	}
	b := append(le(uint16(0), n.valueLen, typ), u16z(n.key)...)
	b = pad4(b)
	b = append(b, n.value...)
	for _, c := range n.children {
		b = pad4(b)
		b = append(b, c.bytes()...)
	}
	binary.LittleEndian.PutUint16(b, uint16(len(b)))
	return b
}

func versionResource(ver, desc, product, file string) []byte {
	p := strings.Split(ver, ".")
	num := func(i int) uint32 {
		if i < len(p) {
			v, _ := strconv.Atoi(p[i])
			return uint32(v)
		}
		return 0
	}
	ms, ls := num(0)<<16|num(1), num(2)<<16|num(3)
	fixed := le(uint32(0xFEEF04BD), uint32(0x00010000), ms, ls, ms, ls, uint32(0x3F), uint32(0), uint32(0x40004), uint32(1), uint32(0), uint32(0), uint32(0))
	str := func(k, v string) vnode {
		val := u16z(v)
		return vnode{key: k, value: val, valueLen: uint16(len(val) / 2), text: true}
	}
	table := vnode{key: "040904b0", text: true, children: []vnode{
		str("CompanyName", "UniConnect"), str("FileDescription", desc), str("FileVersion", ver),
		str("InternalName", file), str("LegalCopyright", "UniConnect"), str("OriginalFilename", file+".exe"),
		str("ProductName", product), str("ProductVersion", ver),
	}}
	root := vnode{key: "VS_VERSION_INFO", value: fixed, valueLen: uint16(len(fixed)), children: []vnode{
		{key: "StringFileInfo", text: true, children: []vnode{table}},
		{key: "VarFileInfo", text: true, children: []vnode{{key: "Translation", value: le(uint16(lang), uint16(0x04b0)), valueLen: 4}}},
	}}
	return root.bytes()
}

// ---------- дерево ресурсов и объектный файл COFF ----------
func build(items []res) (data []byte, relocs []uint32) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].typ != items[j].typ {
			return items[i].typ < items[j].typ
		}
		return items[i].id < items[j].id
	})
	var types []uint16
	byType := map[uint16][]res{}
	for _, r := range items {
		if len(byType[r.typ]) == 0 {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], r)
	}
	// раскладка: корень → каталоги типов → каталоги языков → записи данных → сами данные
	off := 16 + 8*len(types)
	typeDir := map[uint16]int{}
	for _, t := range types {
		typeDir[t] = off
		off += 16 + 8*len(byType[t])
	}
	langDir := make([]int, len(items))
	for i := range items {
		langDir[i] = off
		off += 16 + 8
	}
	entry := make([]int, len(items))
	for i := range items {
		entry[i] = off
		off += 16
	}
	blob := make([]int, len(items))
	for i, r := range items {
		for off%8 != 0 {
			off++
		}
		blob[i] = off
		off += len(r.data)
	}
	buf := make([]byte, off)
	dir := func(at, ids int) {
		copy(buf[at:], le(uint32(0), uint32(0), uint16(0), uint16(0), uint16(0), uint16(ids)))
	}
	put := func(at int, a, b uint32) {
		binary.LittleEndian.PutUint32(buf[at:], a)
		binary.LittleEndian.PutUint32(buf[at+4:], b)
	}
	dir(0, len(types))
	idx := 0
	for ti, t := range types {
		put(16+8*ti, uint32(t), uint32(typeDir[t])|0x80000000)
		dir(typeDir[t], len(byType[t]))
		for ni := range byType[t] {
			r := items[idx]
			put(typeDir[t]+16+8*ni, uint32(r.id), uint32(langDir[idx])|0x80000000)
			dir(langDir[idx], 1)
			put(langDir[idx]+16, lang, uint32(entry[idx]))
			copy(buf[entry[idx]:], le(uint32(blob[idx]), uint32(len(r.data)), uint32(0), uint32(0)))
			relocs = append(relocs, uint32(entry[idx])) // адрес данных (RVA) поправит линковщик
			copy(buf[blob[idx]:], r.data)
			idx++
		}
	}
	return buf, relocs
}

// archMachine: тип машины и тип перемещения (ADDR32NB) для x64 и ARM64.
func archMachine(arch string) (uint16, uint16) {
	if arch == "arm64" {
		return 0xAA64, 2 // IMAGE_FILE_MACHINE_ARM64, IMAGE_REL_ARM64_ADDR32NB
	}
	return 0x8664, 3 // IMAGE_FILE_MACHINE_AMD64, IMAGE_REL_AMD64_ADDR32NB
}

func coff(data []byte, relocs []uint32, arch string) []byte {
	machine, relType := archMachine(arch)
	const hdr, sec = 20, 40
	rawAt := hdr + sec
	relAt := rawAt + len(data)
	symAt := relAt + 10*len(relocs)
	var b bytes.Buffer
	b.Write(le(machine, uint16(1), uint32(0), uint32(symAt), uint32(1), uint16(0), uint16(0)))
	b.Write([]byte(".rsrc\x00\x00\x00"))
	b.Write(le(uint32(0), uint32(0), uint32(len(data)), uint32(rawAt), uint32(relAt), uint32(0), uint16(len(relocs)), uint16(0), uint32(0x40000040)))
	b.Write(data)
	for _, r := range relocs {
		b.Write(le(r, uint32(0), relType))
	}
	b.Write([]byte(".rsrc\x00\x00\x00"))
	b.Write(le(uint32(0), int16(1), uint16(0), uint8(3), uint8(0)))
	b.Write(le(uint32(4))) // пустая таблица строк
	return b.Bytes()
}

func main() {
	ico := flag.String("ico", "", ".ico")
	man := flag.String("manifest", "", "манифест")
	desc := flag.String("desc", "UniConnect", "описание файла")
	product := flag.String("product", "UniConnect", "название продукта")
	file := flag.String("file", "UniConnect", "имя файла без .exe")
	ver := flag.String("version", "1.0.0.0", "версия")
	arch := flag.String("arch", "amd64", "amd64 или arm64")
	out := flag.String("o", "rsrc_windows_amd64.syso", "куда писать")
	flag.Parse()
	var items []res
	if *ico != "" {
		b, err := os.ReadFile(*ico)
		must(err)
		r, err := iconResources(b)
		must(err)
		items = append(items, r...)
	}
	if *man != "" {
		b, err := os.ReadFile(*man)
		must(err)
		items = append(items, res{rtManifest, 1, b})
	}
	items = append(items, res{rtVersion, 1, versionResource(*ver, *desc, *product, *file)})
	data, rel := build(items)
	must(os.WriteFile(*out, coff(data, rel, *arch), 0o644))
	fmt.Printf("%s: %d ресурсов, %d байт\n", *out, len(items), len(data))
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "winres:", err)
		os.Exit(1)
	}
}
