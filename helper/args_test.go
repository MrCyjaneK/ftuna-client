package main

import (
	"errors"
	"testing"
)

var errCancelled = errors.New("authentication cancelled")

func TestModifiesOnlyInstallAndRemove(t *testing.T) {
	if modifies([]string{"refresh", "--force", "ftuna"}) {
		t.Fatal("refresh")
	}
	if modifies([]string{"search", "-s", "-x", "rpm"}) {
		t.Fatal("search")
	}
	if modifies([]string{"install", "--dry-run", "--from", "chum", "rpm=1-1"}) {
		t.Fatal("dry-run")
	}
	if !modifies([]string{"install", "--from", "chum", "rpm=1-1"}) {
		t.Fatal("install")
	}
	if modifies([]string{"remove", "--dry-run", "rpm"}) {
		t.Fatal("remove dry-run")
	}
	if !modifies([]string{"remove", "rpm"}) {
		t.Fatal("remove")
	}
}

func TestValidateRejectsAShell(t *testing.T) {
	bad := [][]string{
		{"refresh", ";rm"},
		{"search", "-s", "-x", "--foo"},
		{"install", "--from", "chum", "-evil"},
		{"remove", "ok", "--force"},
		{"dup"},
		{"install", "rpm=1-1"},
	}
	for _, args := range bad {
		if err := validate(args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestValidateAllowsTheFourCommands(t *testing.T) {
	ok := [][]string{
		{"refresh"},
		{"refresh", "--force", "ftuna-repo"},
		{"search", "-s", "-x", "rpm"},
		{"install", "--dry-run", "--auto-agree-with-licenses", "--from", "chum", "rpm=1.0-1"},
		{"remove", "--dry-run", "harbour-demo"},
		{"remove", "harbour-demo"},
	}
	for _, args := range ok {
		if err := validate(args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

func TestRunDoesNotStartZypperWhenAuthFails(t *testing.T) {
	started := false
	svc := &Service{
		auth: func() error { return errCancelled },
		run: func(args []string, progress func(string, int), message func(string)) (int, string, error) {
			started = true
			return 0, "", nil
		},
	}
	if _, _, err := svc.Run(true, []string{"remove", "rpm"}); err == nil {
		t.Fatal("expected authentication to fail")
	}
	if started {
		t.Fatal("zypper started")
	}
	if _, _, err := svc.Run(false, []string{"refresh"}); err != nil {
		t.Fatal(err)
	}
	if !started {
		t.Fatal("refresh did not run")
	}
}
