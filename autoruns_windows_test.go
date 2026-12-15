//go:build windows

package autoruns

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParsePath(t *testing.T) {
	dir := t.TempDir()
	app := writeFile(t, filepath.Join(dir, "My App", "app.exe"))
	cmd := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")

	tests := []struct {
		name, entry, executable, arguments string
	}{
		{"quoted", `"` + app + `" -a  -b `, app, "-a  -b"},
		{"quoted_without_arguments", `"` + app + `"`, app, ""},
		{"quoted_missing_file", `"C:\no\such file.exe" -a`, `C:\no\such file.exe`, "-a"},
		{"unquoted_with_spaces", app + " -a -b", app, "-a -b"},
		{"unquoted_without_arguments", app, app, ""},
		{"kernel_prefix", `\??\` + app, app, ""},
		{"systemroot_prefix", `\SystemRoot\System32\cmd.exe /c x`, cmd, "/c x"},
		{"system32_prefix", `system32\cmd.exe /c x`, cmd, "/c x"},
		{"environment_variable", `%SystemRoot%\System32\cmd.exe`, cmd, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			executable, arguments, err := parsePath(test.entry)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.EqualFold(executable, test.executable) || arguments != test.arguments {
				t.Errorf("got executable %q arguments %q, want %q %q", executable, arguments, test.executable, test.arguments)
			}
		})
	}
}

// Like CreateProcess, an unquoted command line resolves to the shortest prefix
// that names an existing executable.
func TestParsePathUnquotedPrefersShortestMatch(t *testing.T) {
	dir := t.TempDir()
	app := writeFile(t, filepath.Join(dir, "My App", "app.exe"))
	shorter := writeFile(t, filepath.Join(dir, "My.exe"))

	executable, arguments, err := parsePath(app + " -a")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(executable, shorter) || arguments != `App\app.exe -a` {
		t.Errorf("got executable %q arguments %q, want %q %q", executable, arguments, shorter, `App\app.exe -a`)
	}
}

func TestParsePathErrors(t *testing.T) {
	for _, entry := range []string{"", `"C:\unclosed quote.exe -a`, `C:\no\such file.exe -a`} {
		if executable, arguments, err := parsePath(entry); err == nil {
			t.Errorf("%q: expected an error, got executable %q arguments %q", entry, executable, arguments)
		}
	}
}

func TestStringToAutorun(t *testing.T) {
	app := writeFile(t, filepath.Join(t.TempDir(), "My App", "app.exe"))
	launch := `"` + app + `" -a`

	record := stringToAutorun("run_key", `LOCAL_MACHINE\Software\Test`, launch, true, "entry")
	want := Autorun{
		Type:         "run_key",
		Location:     `LOCAL_MACHINE\Software\Test`,
		ImagePath:    app,
		ImageName:    "app.exe",
		Arguments:    "-a",
		MD5:          "900150983cd24fb0d6963f7d28e17f72",
		SHA1:         "a9993e364706816aba3e25717850c26c9cd0d89d",
		SHA256:       "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		Entry:        "entry",
		LaunchString: launch,
	}
	if *record != want {
		t.Errorf("got %+v, want %+v", *record, want)
	}
}

func TestAutorunsDoesNotPanic(t *testing.T) {
	for _, record := range Autoruns() {
		if record.Type == "" || record.Location == "" {
			t.Errorf("incomplete record: %+v", *record)
		}
	}
}
