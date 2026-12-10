package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeBase(t *testing.T) {
	cases := []struct{ in, port, want string }{
		{"192.168.1.9", "32400", "http://192.168.1.9:32400"},
		{"192.168.1.9:8282", "8181", "http://192.168.1.9:8282"},
		{" 192.168.1.9:8282/ ", "8181", "http://192.168.1.9:8282"},
		{"192.168.1.9:8282/home", "8181", "http://192.168.1.9:8282/home"},
		{"plexboy", "32400", "http://plexboy:32400"},
		{"http://192.168.1.9:32400", "32400", "http://192.168.1.9:32400"},
		{"https://plex.example.com", "32400", "https://plex.example.com"},
		{"http://192.168.1.9:8282/home/", "8181", "http://192.168.1.9:8282/home"},
		{"", "32400", ""},
	}
	for _, c := range cases {
		if got := normalizeBase(c.in, c.port); got != c.want {
			t.Errorf("normalizeBase(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestLoadFileConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.ini")
	// What NSIS writes, plus a BOM and CRLF line endings for good measure.
	ini := "\xef\xbb\xbf[Plex]\r\nURL=192.168.1.9:32400\r\nToken=abc\r\n\r\n[Tautulli]\r\nURL=192.168.1.9:8282\r\nAPIKey= def \r\n"
	if err := os.WriteFile(p, []byte(ini), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MEDIAREFRESH_CONFIG", p)
	fc := loadFileConfig()
	if fc.PlexURL != "192.168.1.9:32400" || fc.PlexToken != "abc" || fc.TautulliURL != "192.168.1.9:8282" || fc.TautulliKey != "def" {
		t.Errorf("unexpected config: %+v", fc)
	}
}
