package setup

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulikunitz/xz"
)

func TestUntarXZ(t *testing.T) {
	var buf bytes.Buffer
	xw, _ := xz.NewWriter(&buf)
	tw := tar.NewWriter(xw)
	add := func(name string, mode int64, body string) {
		tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.WriteHeader(&tar.Header{Name: "./bin/", Mode: 0o755, Typeflag: tar.TypeDir})
	add("./bin/java", 0o755, "#!fake")
	add("./lib/server/libjvm.so", 0o644, "so")
	tw.WriteHeader(&tar.Header{Name: "./lib/evil", Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink})
	tw.Close()
	xw.Close()
	dir := t.TempDir()
	src := filepath.Join(dir, "j.tar.xz")
	os.WriteFile(src, buf.Bytes(), 0o644)
	out := filepath.Join(dir, "jre")
	if err := untarxz(src, out); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(out, "bin", "java"))
	if err != nil || st.Mode()&0o100 == 0 {
		t.Fatalf("java not executable: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(out, "lib", "evil")); err == nil {
		t.Error("absolute symlink should be skipped")
	}
	env := strings.Join(AndroidJavaEnv(filepath.Join(out, "bin", "java"), dir), " ")
	if !strings.Contains(env, filepath.Join(out, "lib", "server")) || !strings.Contains(env, "TMPDIR=") {
		t.Errorf("env: %s", env)
	}
}

func TestSafeJVMFlags(t *testing.T) {
	in := []string{"-XX:+UseG1GC", "-XX:G1HeapRegionSize=8M", "-XX:+AlwaysPreTouch", "-XX:MaxTenuringThreshold=1",
		"-jar", "-Dfoo=bar", "-XX:+UseG1GC; rm -rf /", "-XX:OnOutOfMemoryError=reboot now", "-Xmx999G", "-XX:+UnlockExperimentalVMOptions"}
	got := strings.Join(SafeJVMFlags(in), " ")
	want := "-XX:+UseG1GC -XX:G1HeapRegionSize=8M -XX:MaxTenuringThreshold=1 -XX:+UnlockExperimentalVMOptions"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
