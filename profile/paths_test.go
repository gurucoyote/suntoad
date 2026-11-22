package profile

import (
	"errors"
	"path/filepath"
	"testing"
)

// TestStateHomeForSystem covers the place a profile lands on all three
// systems, decided on one machine.
func TestStateHomeForSystem(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	home := func() (string, error) { return "/home/martin", nil }

	cases := []struct {
		name string
		goos string
		env  map[string]string
		want string
	}{
		{"linux, XDG gesetzt", "linux", map[string]string{"XDG_STATE_HOME": "/xdg/state"}, "/xdg/state/suntoad"},
		{"linux, ohne XDG", "linux", map[string]string{}, "/home/martin/.local/state/suntoad"},
		{"macos", "darwin", map[string]string{}, "/home/martin/Library/Application Support/suntoad"},
		{"windows, LOCALAPPDATA gesetzt", "windows", map[string]string{"LOCALAPPDATA": `C:\Users\martin\AppData\Local`}, filepath.Join(`C:\Users\martin\AppData\Local`, "suntoad")},
		{"windows, ohne LOCALAPPDATA", "windows", map[string]string{}, filepath.Join("/home/martin", "AppData", "Local", "suntoad")},
		{"Ueberschreiben gilt ueberall", "darwin", map[string]string{"SUNTOAD_STATE_HOME": "/daten"}, "/daten/suntoad"},
		{"Ueberschreiben schlaegt XDG", "linux", map[string]string{"XDG_STATE_HOME": "/xdg", "SUNTOAD_STATE_HOME": "/daten"}, "/daten/suntoad"},
	}
	for _, c := range cases {
		got, err := stateHomeFor(c.goos, env(c.env), home)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestStateHomeNeedsAHome reports an error instead of writing into the
// current directory when the home directory cannot be found.
func TestStateHomeNeedsAHome(t *testing.T) {
	none := func() (string, error) { return "", errors.New("kein Zuhause") }
	empty := func(string) string { return "" }
	for _, goos := range []string{"linux", "darwin", "windows"} {
		if _, err := stateHomeFor(goos, empty, none); err == nil {
			t.Errorf("%s: no error without a home directory", goos)
		}
	}
}

// TestDirEndsInProfileName keeps the layout: <base>/<name>.
func TestDirEndsInProfileName(t *testing.T) {
	t.Setenv("SUNTOAD_STATE_HOME", t.TempDir())
	dir, err := Dir("arbeit")
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if filepath.Base(dir) != "arbeit" || filepath.Base(filepath.Dir(dir)) != AppName {
		t.Errorf("dir = %q, want .../%s/arbeit", dir, AppName)
	}
	if _, err := Dir(""); err == nil {
		t.Errorf("an empty profile name was accepted")
	}
}
