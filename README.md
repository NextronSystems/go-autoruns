# go-autoruns

Collect records of programs registered for persistence on the running system.

## Supported platforms

| Platform | Collected records |
| -------- | ----------------- |
| Windows  | `Run` / `RunOnce` registry keys (HKLM and HKCU, including `Wow6432Node`), services, Startup folders |
| macOS    | Launch daemons and launch agents (system and per user) that launchd starts automatically (`RunAtLoad`, `KeepAlive`, start intervals, watched paths, launch events) |
| Others   | None yet: `Autoruns()` returns an empty slice |

## Usage

```
go get github.com/NextronSystems/go-autoruns
```

Invoke the `Autoruns()` function, which will return a slice of `Autorun` structs
with the following properties:

```go
type Autorun struct {
	Type         string `json:"type"`
	Location     string `json:"location"`
	ImagePath    string `json:"image_path"`
	ImageName    string `json:"image_name"`
	Arguments    string `json:"arguments"`
	MD5          string `json:"md5"`
	SHA1         string `json:"sha1"`
	SHA256       string `json:"sha256"`
	Entry        string `json:"entry"`
	LaunchString string `json:"launch_string"`
}
```

The values are:

- `Type`: a description of the type of autorun record (`run_key`, `service`,
  `startup`, `launch_daemons`, `launch_agents` or `launch_agents_user`).
- `Location`: either a registry key or a file path where the record is stored.
- `ImagePath`: the file path to the executable registered for persistence.
- `ImageName`: just the file name of the executable.
- `Arguments`: any arguments passed to the executable.
- `MD5`: MD5 hash of the executable, empty if it could not be read.
- `SHA1`: SHA1 hash of the executable, empty if it could not be read.
- `SHA256`: SHA256 hash of the executable, empty if it could not be read.
- `Entry`: the name of the registry value, for `run_key` records.
- `LaunchString`: the full command line as registered, before it is split into
  `ImagePath` and `Arguments`.

Following is a working example:

```go
package main

import (
	"fmt"

	"github.com/NextronSystems/go-autoruns"
)

func main() {
	for _, autorun := range autoruns.Autoruns() {
		fmt.Println(autorun.Type)
		fmt.Println(autorun.Location)
		fmt.Println(autorun.ImagePath)
		fmt.Println(autorun.Arguments)
		fmt.Println("")
	}
}
```

## TODO

- Extend support for other autorun records on Windows (scheduled tasks, more registry keys).
- Extend support for other autorun records on Mac.
- Add support for Linux.
