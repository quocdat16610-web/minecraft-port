package setup

import (
	"os"
	"testing"
)

func TestLiveVersions(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip()
	}
	vs, err := Versions()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs[:8] {
		t.Logf("%+v", v)
	}
	r, ok := Recommended(vs)
	t.Logf("recommended %+v %v", r, ok)
}
