package flashie

import (
	"os"
	"strings"
	"testing"
)

func TestParseSums(t *testing.T) {
	h := strings.Repeat("ab", 32)
	m := parseSums([]byte(h + " *x-desktop-amd64.iso\nSHA256 (Rocky-1-x86_64-dvd.iso) = " + h + "\n"))
	if m["x-desktop-amd64.iso"] != h || m["Rocky-1-x86_64-dvd.iso"] != h {
		t.Fatal(m)
	}
}

// Live check against the real download sites (needs internet):
// FLASHIE_LIVE=1 go test -run TestLivePC -v
func TestLivePC(t *testing.T) {
	if os.Getenv("FLASHIE_LIVE") == "" {
		t.Skip("set FLASHIE_LIVE=1")
	}
	for _, d := range distros {
		items, err := d.get()
		if err != nil {
			t.Errorf("%s: %v", d.name, err)
			continue
		}
		for _, it := range items {
			t.Logf("%-12s %-40s %s sha=%s", d.name, it.Name, it.URL, it.DownloadSHA[:8])
		}
	}
	l, err := builtinList("builtin://win11")
	if err != nil {
		t.Errorf("win11 languages: %v", err)
	} else {
		t.Logf("win11: %d languages, first %s %s", len(l), l[0].Name, l[0].URL)
		for _, it := range l {
			if strings.Contains(it.Name, "English (United Kingdom)") || strings.Contains(it.Name, "English International") {
				u, err := resolveMSDL(it.URL)
				t.Logf("resolve %s -> %v %v", it.Name, u != "", err)
				if u != "" {
					t.Logf("link host+path: %s", strings.SplitN(u, "?", 2)[0])
				}
			}
		}
	}
}
