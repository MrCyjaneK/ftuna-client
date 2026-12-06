package main

import (
	"fmt"
	"strings"
)

// modifies reports whether the command installs or removes packages.
// A dry-run install does not.
func modifies(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "remove":
		for _, arg := range args[1:] {
			if arg == "--dry-run" {
				return false
			}
		}
		return true
	case "install":
		for _, arg := range args[1:] {
			if arg == "--dry-run" {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// validate allows refresh, search, install, and remove with a fixed set of flags.
// Operands cannot start with '-'.
func validate(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing zypper command")
	}
	switch args[0] {
	case "refresh":
		return validateRefresh(args[1:])
	case "search":
		return validateSearch(args[1:])
	case "install":
		return validateInstall(args[1:])
	case "remove":
		return validateRemove(args[1:])
	default:
		return fmt.Errorf("zypper %s is not allowed", args[0])
	}
}

func validateRefresh(args []string) error {
	force := false
	var alias string
	for _, arg := range args {
		switch arg {
		case "--force":
			force = true
		default:
			if strings.HasPrefix(arg, "-") || alias != "" || !token(arg) {
				return fmt.Errorf("bad refresh argument %q", arg)
			}
			alias = arg
		}
	}
	_ = force
	return nil
}

func validateSearch(args []string) error {
	details, exact := false, false
	var names []string
	for _, arg := range args {
		switch arg {
		case "-s", "--details":
			details = true
		case "-x", "--match-exact":
			exact = true
		default:
			if strings.HasPrefix(arg, "-") || !token(arg) {
				return fmt.Errorf("bad search argument %q", arg)
			}
			names = append(names, arg)
		}
	}
	if !details || !exact || len(names) == 0 {
		return fmt.Errorf("search needs -s -x and a package name")
	}
	return nil
}

func validateInstall(args []string) error {
	var from string
	var specs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--dry-run", "--auto-agree-with-licenses":
		case "--from":
			if i+1 >= len(args) || !token(args[i+1]) {
				return fmt.Errorf("install --from needs a repository alias")
			}
			i++
			from = args[i]
		default:
			if strings.HasPrefix(arg, "-") || !spec(arg) {
				return fmt.Errorf("bad install argument %q", arg)
			}
			specs = append(specs, arg)
		}
	}
	if from == "" || len(specs) == 0 {
		return fmt.Errorf("install needs --from and a package")
	}
	return nil
}

func validateRemove(args []string) error {
	var names []string
	for _, arg := range args {
		if arg == "--dry-run" {
			continue
		}
		if strings.HasPrefix(arg, "-") || !token(arg) {
			return fmt.Errorf("bad package name %q", arg)
		}
		names = append(names, arg)
	}
	if len(names) == 0 {
		return fmt.Errorf("remove needs a package name")
	}
	return nil
}

func token(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") {
		return false
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '+' || r == '~' || r == ':' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func spec(s string) bool {
	name, edition, ok := strings.Cut(s, "=")
	return ok && token(name) && token(edition)
}
