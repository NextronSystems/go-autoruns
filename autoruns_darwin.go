//go:build darwin
// +build darwin

package autoruns

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"

	"github.com/botherder/go-files"
	"howett.net/plist"
)

// KeepAliveConditions is the dictionary form of the KeepAlive key. launchd
// starts the job and restarts it after it exits as long as one of the
// conditions holds; otherwise the job only runs on demand. See launchd.plist(5):
// https://keith.github.io/xcode-man-pages/launchd.plist.5.html#KeepAlive
//
// It is restricted to the keys that decide whether launchd starts the job.
type KeepAliveConditions struct {
	// AfterInitialDemand defers every condition except PathState until the
	// job has been launched once for another reason.
	AfterInitialDemand bool            `plist:"AfterInitialDemand"`
	SuccessfulExit     *bool           `plist:"SuccessfulExit"`
	PathState          map[string]bool `plist:"PathState"`
	OtherJobEnabled    map[string]bool `plist:"OtherJobEnabled"`
}

// KeepAlive is the value of the KeepAlive key: a boolean, or a dictionary of
// conditions under which launchd keeps the job alive.
type KeepAlive struct {
	// Always is the boolean form.
	Always bool
	// Conditions is the dictionary form.
	Conditions KeepAliveConditions
}

// UnmarshalPlist decodes a boolean into Always and a dictionary into
// Conditions.
func (k *KeepAlive) UnmarshalPlist(unmarshal func(interface{}) error) error {
	if unmarshal(&k.Always) == nil {
		return nil
	}
	return unmarshal(&k.Conditions)
}

// startsJob reports whether launchd starts the job to keep it alive.
//
// Approximation: PathState and OtherJobEnabled count if they have any entry.
// Whether the path exists or the other job is enabled is not evaluated.
func (k *KeepAlive) startsJob() bool {
	if k.Always {
		return true
	}
	c := k.Conditions
	if len(c.PathState) > 0 {
		return true
	}
	// AfterInitialDemand defers the remaining conditions until something
	// else has launched the job.
	if c.AfterInitialDemand {
		return false
	}
	// SuccessfulExit implies RunAtLoad whatever its value, since the job has
	// to run once before it has an exit status.
	return c.SuccessfulExit != nil || len(c.OtherJobEnabled) > 0
}

// Plist holds the keys of a launchd job definition that are read here, typed
// as https://keith.github.io/xcode-man-pages/launchd.plist.5.html documents them.
// It is not a complete list, but restricted to the ones that are relevant for
// autoruns.
type Plist struct {
	Label            string    `plist:"Label"`
	Program          string    `plist:"Program"`
	ProgramArguments []string  `plist:"ProgramArguments"`
	RunAtLoad        bool      `plist:"RunAtLoad"`
	WorkingDirectory string    `plist:"WorkingDirectory"`
	KeepAlive        KeepAlive `plist:"KeepAlive"`
	OnDemand         *bool     `plist:"OnDemand"`
	StartOnMount     bool      `plist:"StartOnMount"`
	StartInterval    int       `plist:"StartInterval"`
	// StartCalendarInterval is a dictionary or an array of dictionaries.
	StartCalendarInterval interface{} `plist:"StartCalendarInterval"`
	WatchPaths            []string    `plist:"WatchPaths"`
	QueueDirectories      []string    `plist:"QueueDirectories"`
	// LaunchEvents maps an event subsystem to its named event descriptors.
	LaunchEvents map[string]map[string]map[string]interface{} `plist:"LaunchEvents"`
}

// resolveArgv0 returns the path of the executable that launchd starts for a
// job without the Program key. launchd passes the first element of
// ProgramArguments to execvp(3): a name without a slash is looked up in
// _PATH_STDPATH, any other relative path is relative to the working directory
// of the job. A name that is in none of the _PATH_STDPATH directories is
// returned unchanged.
//
// Paths are concatenated without lexical cleaning: removing a ".." element
// lexically names a different file if the element before it is a symlink.
// See launchd.plist(5):
// https://keith.github.io/xcode-man-pages/launchd.plist.5.html#ProgramArguments
func resolveArgv0(argv0, workingDirectory string) string {
	if filepath.IsAbs(argv0) {
		return argv0
	}
	if strings.Contains(argv0, "/") {
		if workingDirectory == "" {
			workingDirectory = "/"
		}
		return strings.TrimSuffix(workingDirectory, "/") + "/" + argv0
	}
	// _PATH_STDPATH is defined in paths.h of Apple's Libc:
	// https://github.com/apple-oss-distributions/Libc/blob/main/include/paths.h#L67
	for _, dir := range []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"} {
		candidate := dir + "/" + argv0
		// Like execvp(3), skip entries that cannot be executed.
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
			return candidate
		}
	}
	return argv0
}

// startsAutomatically reports whether launchd starts the job without a
// request from a client: at load, to keep it alive, on a schedule, when a
// watched path changes, when a filesystem is mounted, or on a system event.
// Jobs that are only started through their sockets or Mach services do not
// count.
//
// whether launchd loads the job at all (Disabled,
// LimitLoadToHosts, LimitLoadToSessionType, launchctl overrides) is not
// considered.
func (p *Plist) startsAutomatically() bool {
	switch interval := p.StartCalendarInterval.(type) {
	case map[string]interface{}:
		// Keys missing from the dictionary are wildcards, so an empty one
		// is a schedule as well.
		return true
	case []interface{}:
		// Approximation: the elements are not checked to be dictionaries.
		if len(interval) > 0 {
			return true
		}
	}
	// An event subsystem only starts the job if it has a named event.
	//
	// Approximation: any named event counts. Neither the subsystem nor the
	// event descriptor is checked for an event that can actually occur.
	for _, events := range p.LaunchEvents {
		if len(events) > 0 {
			return true
		}
	}
	// Approximation: StartInterval has no upper bound here, and the entries of
	// WatchPaths and QueueDirectories are not checked to be usable paths.
	return p.RunAtLoad ||
		p.KeepAlive.startsJob() ||
		// OnDemand set to false is equivalent to KeepAlive set to true.
		p.OnDemand != nil && !*p.OnDemand ||
		p.StartOnMount ||
		p.StartInterval > 0 ||
		len(p.WatchPaths) > 0 ||
		len(p.QueueDirectories) > 0
}

func parsePlists(entryType string, folders []string) (records []*Autorun) {
	for _, folder := range folders {
		// Check if the folders exists.
		if _, err := os.Stat(folder); os.IsNotExist(err) {
			continue
		}

		// Get list of files in folder.
		filesList, err := ioutil.ReadDir(folder)
		if err != nil {
			continue
		}

		// Loop through all files in folder.
		for _, fileEntry := range filesList {
			// Open the plist file.
			filePath := filepath.Join(folder, fileEntry.Name())
			reader, err := os.Open(filePath)
			if err != nil {
				continue
			}

			// Parse the plist file.
			var p Plist
			decoder := plist.NewDecoder(reader)
			err = decoder.Decode(&p)
			reader.Close()
			if err != nil {
				continue
			}

			if p.Program == "" && len(p.ProgramArguments) == 0 {
				continue
			}

			// We skip those that do not start automatically.
			if !p.startsAutomatically() {
				continue
			}

			// launchd executes Program if it is set; ProgramArguments then only
			// provides argv, with its first element being argv[0]. If Program is
			// missing, the first element of ProgramArguments is executed instead.
			// See launchd.plist(5):
			// https://keith.github.io/xcode-man-pages/launchd.plist.5.html#Program
			imagePath := p.Program
			if imagePath == "" {
				imagePath = resolveArgv0(p.ProgramArguments[0], p.WorkingDirectory)
			}
			arguments := ""
			if len(p.ProgramArguments) > 1 {
				arguments = strings.Join(p.ProgramArguments[1:], " ")
			}

			md5, _ := files.HashFile(imagePath, "md5")
			sha1, _ := files.HashFile(imagePath, "sha1")
			sha256, _ := files.HashFile(imagePath, "sha256")

			newAutorun := Autorun{
				Type:         entryType,
				Location:     filePath,
				ImagePath:    imagePath,
				ImageName:    filepath.Base(imagePath),
				Arguments:    arguments,
				MD5:          md5,
				SHA1:         sha1,
				SHA256:       sha256,
				LaunchString: imagePath,
			}
			if arguments != "" {
				newAutorun.LaunchString += " " + arguments
			}

			// Add new record to list.
			records = append(records, &newAutorun)
		}
	}

	return
}

// This function just invokes all the platform-dependant functions.
func getAutoruns() (records []*Autorun) {
	// Startup and run as root.
	launchDaemons := []string{
		"/Library/LaunchDaemons",
		"/System/Library/LaunchDaemons",
	}
	// Launch when any user logs in.
	launchAgents := []string{
		"/Library/LaunchAgents",
		"/System/Library/LaunchAgents",
	}
	// Launch when specific user logs in
	launchAgentsUser := []string{}
	if files, err := ioutil.ReadDir("/Users"); err == nil {
		for _, f := range files {
			if f.IsDir() {
				launchAgentsUser = append(launchAgentsUser, filepath.Join("/Users", f.Name(), "Library", "LaunchAgents"))
			}

		}
	}

	records = append(records, parsePlists("launch_daemons", launchDaemons)...)
	records = append(records, parsePlists("launch_agents", launchAgents)...)
	records = append(records, parsePlists("launch_agents_user", launchAgentsUser)...)

	return
}
