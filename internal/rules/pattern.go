package rules

import (
	"fmt"
	"strings"
)

// pattern is a path split into names. "**" stands for any number of folders.
type pattern []string

func parsePattern(text string) (pattern, error) {
	if text == "" || strings.ContainsAny(text, "\\:?\"<>|%\x00") {
		return nil, fmt.Errorf("the pattern %q is empty or has characters that aren't allowed", text)
	}
	parts := pattern(strings.Split(strings.ToUpper(text), "/"))
	for _, part := range parts {
		if strings.Trim(part, ". ") == "" {
			return nil, fmt.Errorf("the pattern %q has an empty or dotted part", text)
		}
		if part != "**" && strings.Contains(part, "**") {
			return nil, fmt.Errorf("the pattern %q uses ** inside a name", text)
		}
	}
	return parts, nil
}

func split(path string) []string {
	return strings.FieldsFunc(strings.ToUpper(path), func(r rune) bool { return r == '\\' || r == '/' })
}

func (p pattern) match(path []string) bool {
	for len(p) > 0 && p[0] != "**" {
		if len(path) == 0 || !matchName(p[0], path[0]) {
			return false
		}
		p, path = p[1:], path[1:]
	}
	if len(p) == 0 {
		return len(path) == 0
	}
	if len(p) == 1 {
		return len(path) > 0 // a final ** covers everything inside
	}
	for n := range len(path) + 1 {
		if p[1:].match(path[n:]) {
			return true
		}
	}
	return false
}

// leadsTo reports whether something inside the folder path could match.
func (p pattern) leadsTo(path []string) bool {
	for i, name := range path {
		if i >= len(p) {
			return false
		}
		if p[i] == "**" {
			return true
		}
		if !matchName(p[i], name) {
			return false
		}
	}
	return len(p) > len(path)
}

// matchName compares one name with a pattern in which * stands for any text.
func matchName(p, name string) bool {
	first, rest, star := strings.Cut(p, "*")
	if !star {
		return p == name
	}
	if !strings.HasPrefix(name, first) {
		return false
	}
	name = name[len(first):]
	for {
		part, next, more := strings.Cut(rest, "*")
		if !more {
			return strings.HasSuffix(name, part)
		}
		at := strings.Index(name, part)
		if at < 0 {
			return false
		}
		name, rest = name[at+len(part):], next
	}
}
