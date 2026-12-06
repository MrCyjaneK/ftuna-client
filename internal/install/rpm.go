package install

import (
	"fmt"
	"os/exec"
	"strings"
)

// Installed reads versions with rpm so a catalog refresh does not take the zypp lock.
func (d *DBus) Installed(names []string) ([]Found, error) {
	return queryInstalled(names)
}

func queryInstalled(names []string) ([]Found, error) {
	if len(names) == 0 {
		return nil, nil
	}
	args := append([]string{"-q", "--qf", "%{NAME}\t%{EPOCH}\t%{VERSION}-%{RELEASE}\t%{ARCH}\n"}, names...)
	cmd := exec.Command("rpm", args...)
	out, err := cmd.Output()
	if err != nil {
		if _, ok := err.(*exec.ExitError); !ok {
			return nil, err
		}
	}
	return parseRPMQuery(string(out)), nil
}

func parseRPMQuery(raw string) []Found {
	var found []Found
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "package ") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 4 || parts[0] == "" {
			continue
		}
		version := parts[2]
		if parts[1] != "" && parts[1] != "(none)" && parts[1] != "0" {
			version = parts[1] + ":" + version
		}
		id := fmt.Sprintf("%s;%s;%s;installed", parts[0], version, parts[3])
		found = append(found, Found{
			ID:      id,
			Name:    parts[0],
			Version: version,
			Arch:    parts[3],
			Data:    "installed",
		})
	}
	return found
}
