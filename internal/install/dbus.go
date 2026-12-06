package install

import (
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	ssuDest  = "org.nemo.ssu"
	ssuPath  = "/org/nemo/ssu"
	ssuIface = "org.nemo.ssu"

	// SSU modifyRepo actions. Disable keeps the URL and drops the repository out of the enabled list.
	ssuDisable = 2
	ssuEnable  = 3
)

// DBus talks to org.nemo.ssu and the ftuna helper on the system bus.
type DBus struct {
	conn     *dbus.Conn
	mu       sync.Mutex
	progress func(label string, percent int)
}

// SetProgress receives status text and a percentage from 0 to 100
// while zypper is running. percent is negative when the event has no percentage.
func (d *DBus) SetProgress(fn func(label string, percent int)) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.progress = fn
	d.mu.Unlock()
}

func (d *DBus) report(label string, percent int) {
	d.mu.Lock()
	fn := d.progress
	d.mu.Unlock()
	if fn != nil {
		fn(label, percent)
	}
}

func Connect() (*DBus, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, err
	}
	return &DBus{conn: conn}, nil
}

func (d *DBus) Close() error {
	if d == nil || d.conn == nil {
		return nil
	}
	return d.conn.Close()
}

func (d *DBus) ListRepos() ([]Repo, error) {
	var rows []struct {
		Alias string
		URL   string
		Props map[string]dbus.Variant
	}
	err := d.conn.Object(ssuDest, ssuPath).Call(ssuIface+".listRepos", 0, false).Store(&rows)
	if err != nil {
		return nil, err
	}
	out := make([]Repo, 0, len(rows))
	for _, row := range rows {
		out = append(out, Repo{Alias: row.Alias, URL: row.URL})
	}
	return out, nil
}

func (d *DBus) AddRepo(alias, raw string) error {
	return d.conn.Object(ssuDest, ssuPath).Call(ssuIface+".addRepo", 0, alias, raw).Store()
}

func (d *DBus) EnableRepo(alias string) error {
	return d.modifyRepo(ssuEnable, alias)
}

func (d *DBus) DisableRepo(alias string) error {
	return d.modifyRepo(ssuDisable, alias)
}

func (d *DBus) modifyRepo(action int, alias string) error {
	return d.conn.Object(ssuDest, ssuPath).Call(ssuIface+".modifyRepo", 0, int32(action), alias).Store()
}

func parsePackageID(id string) (Found, bool) {
	parts := strings.SplitN(id, ";", 4)
	if len(parts) < 3 || parts[0] == "" {
		return Found{}, false
	}
	row := Found{ID: id, Name: parts[0], Version: parts[1], Arch: parts[2]}
	if len(parts) == 4 {
		row.Data = parts[3]
	}
	return row, true
}
