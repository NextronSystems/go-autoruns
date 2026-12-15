//go:build darwin
// +build darwin

package autoruns

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"

	"howett.net/plist"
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

func TestParsePlistsStartConditions(t *testing.T) {
	const keepAliveDict = `<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>`
	tests := []struct {
		name     string
		keys     string
		reported bool
	}{
		{"no start condition", ``, false},
		{"RunAtLoad", `<key>RunAtLoad</key><true/>`, true},
		{"RunAtLoad false", `<key>RunAtLoad</key><false/>`, false},
		{"RunAtLoad and KeepAlive false", `<key>RunAtLoad</key><true/><key>KeepAlive</key><false/>`, true},
		{"KeepAlive", `<key>KeepAlive</key><true/>`, true},
		{"KeepAlive false", `<key>KeepAlive</key><false/>`, false},
		{"KeepAlive dictionary", keepAliveDict, true},
		{"KeepAlive empty dictionary", `<key>KeepAlive</key><dict/>`, false},
		{"KeepAlive PathState", `<key>KeepAlive</key><dict><key>PathState</key><dict><key>/var/run/x</key><true/></dict></dict>`, true},
		{"KeepAlive OtherJobEnabled", `<key>KeepAlive</key><dict><key>OtherJobEnabled</key><dict><key>com.example.other</key><true/></dict></dict>`, true},
		{"KeepAlive NetworkState", `<key>KeepAlive</key><dict><key>NetworkState</key><true/></dict>`, false},
		{"KeepAlive dictionary and StartInterval", keepAliveDict + `<key>StartInterval</key><integer>3600</integer>`, true},
		{"AfterInitialDemand SuccessfulExit", `<key>KeepAlive</key><dict><key>AfterInitialDemand</key><true/><key>SuccessfulExit</key><false/></dict>`, false},
		{"AfterInitialDemand OtherJobEnabled", `<key>KeepAlive</key><dict><key>AfterInitialDemand</key><true/><key>OtherJobEnabled</key><dict><key>com.example.other</key><true/></dict></dict>`, false},
		{"AfterInitialDemand PathState", `<key>KeepAlive</key><dict><key>AfterInitialDemand</key><true/><key>PathState</key><dict><key>/var/run/x</key><true/></dict></dict>`, true},
		{"AfterInitialDemand and RunAtLoad", `<key>RunAtLoad</key><true/><key>KeepAlive</key><dict><key>AfterInitialDemand</key><true/><key>SuccessfulExit</key><false/></dict>`, true},
		{"AfterInitialDemand false", `<key>KeepAlive</key><dict><key>AfterInitialDemand</key><false/><key>SuccessfulExit</key><false/></dict>`, true},
		{"OnDemand false", `<key>OnDemand</key><false/>`, true},
		{"OnDemand", `<key>OnDemand</key><true/>`, false},
		{"StartOnMount", `<key>StartOnMount</key><true/>`, true},
		{"StartOnMount false", `<key>StartOnMount</key><false/>`, false},
		{"StartInterval", `<key>StartInterval</key><integer>3600</integer>`, true},
		{"StartInterval zero", `<key>StartInterval</key><integer>0</integer>`, false},
		{"StartInterval negative", `<key>StartInterval</key><integer>-1</integer>`, false},
		{"StartCalendarInterval dictionary", `<key>StartCalendarInterval</key><dict><key>Hour</key><integer>3</integer></dict>`, true},
		{"StartCalendarInterval array", `<key>StartCalendarInterval</key><array><dict><key>Hour</key><integer>3</integer></dict></array>`, true},
		{"StartCalendarInterval empty array", `<key>StartCalendarInterval</key><array/>`, false},
		{"WatchPaths", `<key>WatchPaths</key><array><string>/etc/hosts</string></array>`, true},
		{"WatchPaths empty", `<key>WatchPaths</key><array/>`, false},
		{"QueueDirectories", `<key>QueueDirectories</key><array><string>/var/spool/x</string></array>`, true},
		{"QueueDirectories empty", `<key>QueueDirectories</key><array/>`, false},
		{"LaunchEvents", `<key>LaunchEvents</key><dict><key>com.apple.iokit.matching</key><dict><key>com.example.device</key><dict><key>IOProviderClass</key><string>IOUSBDevice</string><key>idVendor</key><integer>1452</integer></dict></dict></dict>`, true},
		{"LaunchEvents empty", `<key>LaunchEvents</key><dict/>`, false},
		{"LaunchEvents subsystem without events", `<key>LaunchEvents</key><dict><key>com.apple.iokit.matching</key><dict/></dict>`, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>com.example.job</string>
<key>ProgramArguments</key><array><string>/bin/sh</string><string>-c</string><string>true</string></array>
` + test.keys + `
</dict></plist>`)

			// A job that fails to decode is not reported either, so make
			// sure that the expectation is met by the start conditions.
			var p Plist
			if _, err := plist.Unmarshal(content, &p); err != nil {
				t.Fatalf("decoding the job: %v", err)
			}
			if starts := p.startsAutomatically(); starts != test.reported {
				t.Errorf("startsAutomatically() = %v, want %v", starts, test.reported)
			}

			folder := t.TempDir()
			if err := os.WriteFile(filepath.Join(folder, "com.example.job.plist"), content, 0o644); err != nil {
				t.Fatal(err)
			}
			records := parsePlists("launch_daemons", []string{folder})
			var wantedRecords int
			if test.reported {
				wantedRecords = 1
			}
			if len(records) != wantedRecords {
				t.Errorf("parsePlists() returned %d records, want %d", len(records), wantedRecords)
			}
		})
	}
}
