package main

import (
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	lockDest  = "org.nemomobile.devicelock"
	lockPath  = "/authenticator"
	lockCall  = "org.nemomobile.devicelock.Authenticator.RequestPermission"
	lockIface = "org.nemomobile.devicelock.client.Authenticator"

	// SecurityCode and Fingerprint, from NemoDeviceLock::Authenticator.
	lockMethods uint32 = 1 | 2
)

// lockClient receives the device-lock reply.
type lockClient struct {
	done chan string
}

func (c *lockClient) PermissionGranted(uint32) *dbus.Error {
	c.finish("ok")
	return nil
}

func (c *lockClient) Authenticated(dbus.Variant) *dbus.Error {
	c.finish("ok")
	return nil
}

func (c *lockClient) Aborted() *dbus.Error {
	c.finish("abort")
	return nil
}

func (c *lockClient) finish(result string) {
	select {
	case c.done <- result:
	default:
	}
}

// authorize asks the device lock before a package change. zypper is not running yet.
func authorize(conn *dbus.Conn) error {
	client := &lockClient{done: make(chan string, 1)}
	path := dbus.ObjectPath("/eu/ftuna/Helper/auth")
	if err := conn.Export(client, path, lockIface); err != nil {
		return err
	}
	defer conn.Export(nil, path, lockIface)
	call := conn.Object(lockDest, lockPath).Call(lockCall, 0, path, "FTuna wants to change installed software", map[string]dbus.Variant{}, lockMethods)
	if call.Err != nil {
		return call.Err
	}
	timer := time.NewTimer(3 * time.Minute)
	defer timer.Stop()
	select {
	case result := <-client.done:
		if result == "ok" {
			return nil
		}
		return fmt.Errorf("authentication cancelled")
	case <-timer.C:
		return fmt.Errorf("authentication timed out")
	}
}
