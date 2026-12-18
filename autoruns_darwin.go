//+build darwin

package autoruns

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"

	"github.com/botherder/go-files"
	"howett.net/plist"
)

type Plist struct {
	Label            string   `plist:"Label"`
	Program          string   `plist:"Program"`
	ProgramArguments []string `plist:"ProgramArguments"`
	RunAtLoad        bool     `plist:"RunAtLoad"`
	WorkingDirectory string   `plist:"WorkingDirectory"`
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
			if !p.RunAtLoad {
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
