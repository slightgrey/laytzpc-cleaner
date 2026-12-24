// Package rules holds the built-in cleanup rules. They are part of the program
// and can't be changed from outside.
package rules

import "embed"

// Files holds one JSON file per rule. See docs/safety-rules.md for the format.
//
//go:embed *.json
var Files embed.FS
