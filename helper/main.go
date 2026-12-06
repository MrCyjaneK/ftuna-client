// Command ftuna-helper runs an allowlisted zypper on the system bus.
// Install and remove ask the device lock before zypper starts.
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/godbus/dbus/v5"
)

const (
	dest  = "eu.ftuna.Helper"
	path  = "/eu/ftuna/Helper"
	iface = "eu.ftuna.Helper"
)

// Service is the one D-Bus object.
type Service struct {
	conn *dbus.Conn
	run  func(args []string, progress func(string, int), message func(string)) (int, string, error)
	auth func() error
}

func main() {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer conn.Close()
	svc := &Service{conn: conn, run: runZypper, auth: func() error { return authorize(conn) }}
	if err := conn.Export(svc, path, iface); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err := conn.RequestName(dest, dbus.NameFlagDoNotQueue); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	select {}
}

// Run executes one allowlisted zypper command.
// modify must be true only for install and remove. A dry-run is not a modify.
func (s *Service) Run(modify bool, args []string) (int32, string, *dbus.Error) {
	if err := validate(args); err != nil {
		return 0, "", dbus.MakeFailedError(err)
	}
	if modify != modifies(args) {
		return 0, "", dbus.MakeFailedError(fmt.Errorf("modify does not match the command"))
	}
	if modify {
		if err := s.auth(); err != nil {
			return 0, "", dbus.MakeFailedError(err)
		}
	}
	code, out, err := s.run(args, s.emitProgress, s.emitMessage)
	if err != nil && out == "" {
		return 0, "", dbus.MakeFailedError(err)
	}
	return int32(code), out, nil
}

func (s *Service) emitProgress(name string, value int) {
	s.conn.Emit(path, iface+".Progress", name, int32(value))
}

func (s *Service) emitMessage(text string) {
	s.conn.Emit(path, iface+".Message", text)
}

func runZypper(args []string, progress func(string, int), message func(string)) (int, string, error) {
	cmd := exec.Command("zypper", append([]string{"--non-interactive", "--xmlout"}, args...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var buf bytes.Buffer
	scan := &progressScan{progress: progress, message: message}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, "", err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return 0, "", err
	}
	_, copyErr := io.Copy(io.MultiWriter(&buf, scan), stdout)
	scan.drain()
	waitErr := cmd.Wait()
	out := buf.String()
	if copyErr != nil {
		return 0, out, copyErr
	}
	if waitErr == nil {
		return 0, out, nil
	}
	if exit, ok := waitErr.(*exec.ExitError); ok {
		return exit.ExitCode(), out, nil
	}
	if stderr.Len() > 0 && out == "" {
		return 1, stderr.String(), nil
	}
	return 1, out, waitErr
}
