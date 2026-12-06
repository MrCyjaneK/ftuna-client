package install

import (
	"encoding/xml"
	"fmt"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	helperDest  = "eu.ftuna.Helper"
	helperPath  = "/eu/ftuna/Helper"
	helperIface = "eu.ftuna.Helper"
)

func (d *DBus) Refresh(alias string, force bool) error {
	args := []string{"refresh"}
	if force {
		args = append(args, "--force")
	}
	if alias != "" {
		args = append(args, alias)
	}
	_, err := d.zypper(false, args)
	return err
}

func (d *DBus) Resolve(names []string) ([]Found, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("no packages selected")
	}
	args := append([]string{"search", "-s", "-x"}, names...)
	out, err := d.zypper(false, args)
	if err != nil {
		return nil, err
	}
	return parseZypper(out), nil
}

func (d *DBus) Simulate(ids []string) ([]Found, error) {
	alias, specs, err := installSpecs(ids)
	if err != nil {
		return nil, err
	}
	args := append([]string{"install", "--dry-run", "--from", alias}, specs...)
	out, err := d.zypper(false, args)
	if err != nil {
		return nil, err
	}
	return parseZypper(out), nil
}

func (d *DBus) SimulateRemove(names []string) ([]Found, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("no packages selected")
	}
	out, err := d.zypper(false, append([]string{"remove", "--dry-run"}, names...))
	if err != nil {
		return nil, err
	}
	return parseZypper(out), nil
}

func (d *DBus) Install(ids []string) error {
	alias, specs, err := installSpecs(ids)
	if err != nil {
		return err
	}
	args := append([]string{"install", "--auto-agree-with-licenses", "--from", alias}, specs...)
	_, err = d.zypper(true, args)
	return err
}

func (d *DBus) Remove(names []string) error {
	if len(names) == 0 {
		return fmt.Errorf("no packages selected")
	}
	_, err := d.zypper(true, append([]string{"remove"}, names...))
	return err
}

func installSpecs(ids []string) (alias string, specs []string, err error) {
	if len(ids) == 0 {
		return "", nil, fmt.Errorf("no packages selected")
	}
	for _, id := range ids {
		row, ok := parsePackageID(id)
		if !ok || row.Data == "" || row.Data == "installed" {
			return "", nil, fmt.Errorf("bad package id")
		}
		if alias == "" {
			alias = row.Data
		}
		if row.Data != alias {
			return "", nil, fmt.Errorf("packages come from more than one repository")
		}
		specs = append(specs, row.Name+"="+row.Version)
	}
	return alias, specs, nil
}

func (d *DBus) zypper(modify bool, args []string) (string, error) {
	ch := make(chan *dbus.Signal, 64)
	d.conn.Signal(ch)
	defer d.conn.RemoveSignal(ch)
	if err := d.conn.AddMatchSignal(dbus.WithMatchInterface(helperIface)); err != nil {
		return "", err
	}
	defer d.conn.RemoveMatchSignal(dbus.WithMatchInterface(helperIface))

	type reply struct {
		code int32
		out  string
		err  error
	}
	done := make(chan reply, 1)
	go func() {
		var code int32
		var out string
		err := d.conn.Object(helperDest, dbus.ObjectPath(helperPath)).Call(helperIface+".Run", 0, modify, args).Store(&code, &out)
		done <- reply{code, out, err}
	}()

	var result reply
	var got bool
	timeout := time.NewTimer(15 * time.Minute)
	defer timeout.Stop()
	for !got {
		select {
		case sig := <-ch:
			if sig.Name == helperIface+".Progress" && len(sig.Body) >= 2 {
				name, _ := sig.Body[0].(string)
				d.report(name, int(signalInt(sig.Body[1])))
			}
			if sig.Name == helperIface+".Message" && len(sig.Body) >= 1 {
				if text, ok := sig.Body[0].(string); ok {
					d.report(text, -1)
				}
			}
		case result = <-done:
			got = true
		case <-timeout.C:
			return "", fmt.Errorf("zypper did not finish")
		}
	}
	if result.err != nil {
		return result.out, result.err
	}
	if err := commandError(int(result.code), result.out); err != nil {
		return result.out, err
	}
	return result.out, nil
}

func signalInt(v interface{}) int32 {
	switch n := v.(type) {
	case int32:
		return n
	case int:
		return int32(n)
	case uint32:
		if n > 1<<31-1 {
			return -1
		}
		return int32(n)
	default:
		return -1
	}
}

func commandError(code int, raw string) error {
	if code == 0 || code == 106 {
		return nil
	}
	if msg := lastError(raw); msg != "" {
		return fmt.Errorf("%s", msg)
	}
	return fmt.Errorf("zypper exited %d", code)
}

func lastError(raw string) string {
	dec := xml.NewDecoder(strings.NewReader(raw))
	var last string
	for {
		tok, err := dec.Token()
		if err != nil {
			return strings.TrimSpace(last)
		}
		el, ok := tok.(xml.StartElement)
		if !ok || el.Name.Local != "message" || xmlAttr(el, "type") != "error" {
			continue
		}
		var body string
		if err := dec.DecodeElement(&body, &el); err == nil {
			last = body
		}
	}
}

var summaryInfo = map[string]uint32{
	"to-install":               3,
	"to-remove":                4,
	"to-upgrade":               5,
	"to-upgrade-change-arch":   5,
	"to-change-arch":           5,
	"to-reinstall":             13,
	"to-downgrade":             14,
	"to-downgrade-change-arch": 14,
}

// parseZypper reads search results and an install summary.
// An installed solvable is also a build of the repository named on it.
// zypper reports that case as one row, status installed, repository set.
func parseZypper(raw string) []Found {
	dec := xml.NewDecoder(strings.NewReader(raw))
	var found []Found
	var section string
	inSearch := false
	for {
		tok, err := dec.Token()
		if err != nil {
			return found
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "search-result":
				inSearch = true
			case "install-summary":
				inSearch = false
			}
			if _, ok := summaryInfo[el.Name.Local]; ok {
				section = el.Name.Local
			}
			if el.Name.Local == "solvable" {
				if row, ok := solvable(el, inSearch, section); ok {
					found = append(found, row)
					if extra, ok := installedInRepo(el, inSearch, row); ok {
						found = append(found, extra)
					}
				}
			}
		case xml.EndElement:
			if el.Name.Local == section {
				section = ""
			}
			if el.Name.Local == "search-result" {
				inSearch = false
			}
		}
	}
}

func solvable(el xml.StartElement, search bool, section string) (Found, bool) {
	kind := xmlAttr(el, "kind")
	if kind == "" {
		kind = xmlAttr(el, "type")
	}
	if kind != "" && !packageKind(kind) {
		return Found{}, false
	}
	name := xmlAttr(el, "name")
	if name == "" {
		return Found{}, false
	}
	edition := xmlAttr(el, "edition")
	arch := xmlAttr(el, "arch")
	repo := xmlAttr(el, "repository")
	data := repo
	var info uint32
	if search {
		if xmlAttr(el, "status") == "installed" {
			data = "installed"
		}
	} else {
		info = summaryInfo[section]
		if info == 0 {
			return Found{}, false
		}
	}
	id := name + ";" + edition + ";" + arch + ";" + data
	return Found{
		ID:      id,
		Name:    name,
		Version: edition,
		Arch:    arch,
		Data:    data,
		Info:    info,
		Summary: xmlAttr(el, "summary"),
	}, true
}

// installedInRepo keeps the repository when zypper's only row for a build is the installed one.
func installedInRepo(el xml.StartElement, search bool, row Found) (Found, bool) {
	if !search || row.Data != "installed" {
		return Found{}, false
	}
	repo := xmlAttr(el, "repository")
	if repo == "" || repo == "@System" || strings.HasPrefix(repo, "(") {
		return Found{}, false
	}
	row.Data = repo
	row.ID = row.Name + ";" + row.Version + ";" + row.Arch + ";" + repo
	return row, true
}

// packageKind reports whether a solvable is an RPM. zypper translates kind,
// so a Polish phone sends pakiet instead of package. patch, pattern, product,
// and srcpackage stay in the C locale the helper forces.
func packageKind(kind string) bool {
	switch kind {
	case "patch", "pattern", "product", "srcpackage":
		return false
	default:
		return true
	}
}

func xmlAttr(el xml.StartElement, name string) string {
	for _, attr := range el.Attr {
		if attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}
