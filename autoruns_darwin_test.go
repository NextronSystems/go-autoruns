//+build darwin

package autoruns

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

func TestParsePlistsProgramKey(t *testing.T) {
	const header = `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>Label</key><string>x</string><key>RunAtLoad</key><true/>`
	const footer = `</dict></plist>`
	tests := []struct {
		name, body, image, arguments string
	}{
		{"program_only", `<key>Program</key><string>/bin/prog</string>`, "/bin/prog", ""},
		{"arguments_only", `<key>ProgramArguments</key><array><string>/bin/arg0</string><string>-v</string></array>`, "/bin/arg0", "-v"},
		{"both", `<key>Program</key><string>/bin/prog</string><key>ProgramArguments</key><array><string>arg0</string><string>-v</string></array>`, "/bin/prog", "-v"},
		{"neither", ``, "", ""},
		{"name_in_stdpath", `<key>ProgramArguments</key><array><string>sh</string><string>-c</string></array>`, "/bin/sh", "-c"},
		{"name_not_in_stdpath", `<key>ProgramArguments</key><array><string>no-such-program</string></array>`, "no-such-program", ""},
		{"relative_to_root", `<key>ProgramArguments</key><array><string>sub/prog</string></array>`, "/sub/prog", ""},
		{"relative_with_dot_dot", `<key>WorkingDirectory</key><string>/work/</string><key>ProgramArguments</key><array><string>link/../prog</string></array>`, "/work/link/../prog", ""},
		{"relative_to_working_directory", `<key>WorkingDirectory</key><string>/work</string><key>ProgramArguments</key><array><string>sub/prog</string></array>`, "/work/sub/prog", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir, err := ioutil.TempDir("", "plists")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			if err := ioutil.WriteFile(filepath.Join(dir, "x.plist"), []byte(header+test.body+footer), 0600); err != nil {
				t.Fatal(err)
			}
			records := parsePlists("launch_agents", []string{dir})
			if test.image == "" {
				if len(records) != 0 {
					t.Fatalf("expected no records, got %d", len(records))
				}
				return
			}
			if len(records) != 1 {
				t.Fatalf("expected 1 record, got %d", len(records))
			}
			if records[0].ImagePath != test.image || records[0].Arguments != test.arguments {
				t.Errorf("got image %q arguments %q, want %q %q", records[0].ImagePath, records[0].Arguments, test.image, test.arguments)
			}
		})
	}
}
