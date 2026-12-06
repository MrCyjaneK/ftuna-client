package main

import (
	"strings"
)

// progressScan reads zypper XML as it arrives and reports progress and messages.
type progressScan struct {
	buf      strings.Builder
	progress func(name string, value int)
	message  func(text string)
}

func (s *progressScan) Write(p []byte) (int, error) {
	s.buf.Write(p)
	s.drain()
	return len(p), nil
}

func (s *progressScan) drain() {
	text := s.buf.String()
	used := 0
	for used < len(text) {
		rest := text[used:]
		start := strings.IndexByte(rest, '<')
		if start < 0 {
			used = len(text)
			break
		}
		used += start
		rest = text[used:]
		end := strings.IndexByte(rest, '>')
		if end < 0 {
			break
		}
		if strings.HasPrefix(rest, "<message") {
			closeAt := strings.Index(rest, "</message>")
			if closeAt < 0 {
				break
			}
			s.emitMessage(rest[:closeAt+len("</message>")])
			used += closeAt + len("</message>")
			continue
		}
		s.emitTag(rest[:end+1])
		used += end + 1
	}
	s.buf.Reset()
	if used < len(text) {
		s.buf.WriteString(text[used:])
	}
}

func (s *progressScan) emitTag(tag string) {
	if s.progress == nil {
		return
	}
	switch {
	case strings.HasPrefix(tag, "<progress"):
		name := attr(tag, "name")
		if name == "" {
			return
		}
		value := -1
		if raw, ok := attrOK(tag, "value"); ok {
			value = atoi(raw)
		}
		s.progress(name, value)
	case strings.HasPrefix(tag, "<download"):
		if raw, ok := attrOK(tag, "percent"); ok {
			s.progress("Downloading", atoi(raw))
		}
	}
}

func (s *progressScan) emitMessage(tag string) {
	if s.message == nil {
		return
	}
	gt := strings.IndexByte(tag, '>')
	if gt < 0 || attr(tag, "type") == "" {
		return
	}
	body := tag[gt+1:]
	if i := strings.Index(body, "</message>"); i >= 0 {
		body = body[:i]
	}
	body = unescape(strings.TrimSpace(body))
	if body != "" {
		s.message(body)
	}
}

func attr(tag, key string) string {
	v, _ := attrOK(tag, key)
	return v
}

func attrOK(tag, key string) (string, bool) {
	needle := key + `="`
	i := strings.Index(tag, needle)
	if i < 0 {
		return "", false
	}
	rest := tag[i+len(needle):]
	j := strings.IndexByte(rest, '"')
	if j < 0 {
		return "", false
	}
	return unescape(rest[:j]), true
}

func atoi(s string) int {
	n := 0
	if s == "" {
		return -1
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	if n > 100 {
		return -1
	}
	return n
}

func unescape(s string) string {
	r := strings.NewReplacer(
		"&apos;", "'",
		"&quot;", `"`,
		"&lt;", "<",
		"&gt;", ">",
		"&amp;", "&",
	)
	return r.Replace(s)
}
