package plugins

import (
	"os"
	"testing"
)

func TestLiveInstall(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip()
	}
	m := &Manager{Dir: t.TempDir(), Log: t.Logf}
	hits, err := m.Search("chunky", "26.3")
	if err != nil || len(hits) == 0 {
		t.Fatal(hits, err)
	}
	t.Logf("search: %s (%s)", hits[0].Title, hits[0].Slug)
	done, err := m.Install("worldguard", "26.3")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("installed: %v", done)
	for _, p := range m.List() {
		t.Logf("list: %+v", p)
	}
	if err := m.Remove("worldguard.jar"); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove("Geyser-Spigot.jar"); err == nil {
		t.Fatal("core plugin removable")
	}
	if len(m.List()) != 1 {
		t.Fatalf("after remove: %+v", m.List())
	}
}
