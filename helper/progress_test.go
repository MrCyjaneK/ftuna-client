package main

import "testing"

func TestProgressScan(t *testing.T) {
	var names []string
	var values []int
	var messages []string
	s := &progressScan{
		progress: func(name string, value int) {
			names = append(names, name)
			values = append(values, value)
		},
		message: func(text string) { messages = append(messages, text) },
	}
	chunk := `<progress id="read" name="Reading installed packages"/>` +
		`<progress id="read" name="Reading installed packages" value="40"/>` +
		`<download url="http://example/rpm" percent="15" rate="1"/>` +
		`<message type="info">The repository has &apos;rpm&apos;.</message>`
	if _, err := s.Write([]byte(chunk[:40])); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write([]byte(chunk[40:])); err != nil {
		t.Fatal(err)
	}
	s.drain()
	if len(names) != 3 || names[0] != "Reading installed packages" || values[0] != -1 || values[1] != 40 || names[2] != "Downloading" || values[2] != 15 {
		t.Fatalf("progress %v %v", names, values)
	}
	if len(messages) != 1 || messages[0] != "The repository has 'rpm'." {
		t.Fatalf("messages %v", messages)
	}
}
