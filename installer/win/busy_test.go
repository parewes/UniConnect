//go:build windows

package win

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Установщик должен заменить .exe, даже если тот всё ещё запущен (раньше: «file is being used by another process»).
func TestUnzipOverRunningExe(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "UniConnect.exe")
	ping, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "PING.EXE"))
	if err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(target, ping, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(target, "-n", "20", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()
	time.Sleep(300 * time.Millisecond)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("UniConnect/UniConnect.exe")
	_, _ = w.Write([]byte("new version"))
	_ = zw.Close()
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if err := Unzip(zr, dir, true, nil, nil); err != nil {
		t.Fatalf("распаковка поверх запущенного exe: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != "new version" {
		t.Fatalf("файл не заменён: %d байт", len(got))
	}
}
