// Package rules loads the built-in cleanup rules, checks them and matches files
// against them.
package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"laytzpc-cleaner/internal/winapi"
)

// Risk is one of the two labels that the user sees.
type Risk string

const (
	Safe   Risk = "safe"
	Review Risk = "review"
)

const schemaVersion = 1

// Location is a folder that a rule cleans.
type Location struct {
	BasePath string
	include  []pattern
	exclude  []pattern
}

// Rule describes one kind of file that can be cleaned.
type Rule struct {
	ID             string
	Category       string
	Name           string
	Description    string
	Locations      []Location
	MinAge         time.Duration
	Risk           Risk
	RequiresAdmin  bool
	DefaultEnabled bool
	SkipIfRunning  []string
}

// The fields are pointers so that a missing one can be told from an empty one.
type ruleFile struct {
	SchemaVersion *int            `json:"schemaVersion"`
	ID            *string         `json:"id"`
	Category      *string         `json:"category"`
	Name          *string         `json:"name"`
	Description   *string         `json:"description"`
	Locations     *[]locationFile `json:"locations"`
	MinAgeHours   *int            `json:"minAgeHours"`
	Risk          *Risk           `json:"risk"`
	RequiresAdmin *bool           `json:"requiresAdmin"`
	Default       *bool           `json:"defaultEnabled"`
	SkipIfRunning *[]string       `json:"skipIfRunning"`
}

type locationFile struct {
	BasePath *string   `json:"basePath"`
	Include  *[]string `json:"include"`
	Exclude  *[]string `json:"exclude"`
}

// Load reads every rule. Invalid rules are left out and reported, so one bad
// rule never affects the others.
func Load(files fs.FS) (rules []Rule, problems []error) {
	names, err := fs.Glob(files, "*.json")
	if err != nil {
		return nil, []error{err}
	}
	seen := map[string]bool{}
	for _, name := range names {
		data, err := fs.ReadFile(files, name)
		if err == nil {
			var rule Rule
			if rule, err = parse(data); err == nil {
				if seen[rule.ID] {
					err = fmt.Errorf("the ID %q is used twice", rule.ID)
				} else {
					seen[rule.ID] = true
					rules = append(rules, rule)
				}
			}
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("rule %s was disabled: %w", name, err))
		}
	}
	return rules, problems
}

var validID = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var validProgram = regexp.MustCompile(`(?i)^[^\\/:*?"<>|]+\.exe$`)

func parse(data []byte) (Rule, error) {
	var f ruleFile
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&f); err != nil {
		return Rule{}, err
	}
	if d.More() {
		return Rule{}, errors.New("there is extra text after the rule")
	}
	switch {
	case f.SchemaVersion == nil:
		return Rule{}, errors.New("schemaVersion is missing")
	case *f.SchemaVersion != schemaVersion:
		return Rule{}, fmt.Errorf("schemaVersion %d is not supported", *f.SchemaVersion)
	case f.ID == nil || !validID.MatchString(*f.ID):
		return Rule{}, errors.New("id is missing or invalid")
	case f.Category == nil || !validID.MatchString(*f.Category):
		return Rule{}, errors.New("category is missing or invalid")
	case f.Name == nil || strings.TrimSpace(*f.Name) == "":
		return Rule{}, errors.New("name is missing")
	case f.Description == nil || strings.TrimSpace(*f.Description) == "":
		return Rule{}, errors.New("description is missing")
	case f.Locations == nil || len(*f.Locations) == 0:
		return Rule{}, errors.New("locations is missing or empty")
	case f.MinAgeHours == nil || *f.MinAgeHours < 0:
		return Rule{}, errors.New("minAgeHours is missing or negative")
	case f.Risk == nil || (*f.Risk != Safe && *f.Risk != Review):
		return Rule{}, errors.New("risk must be safe or review")
	case f.RequiresAdmin == nil:
		return Rule{}, errors.New("requiresAdmin is missing")
	case f.Default == nil:
		return Rule{}, errors.New("defaultEnabled is missing")
	case f.SkipIfRunning == nil:
		return Rule{}, errors.New("skipIfRunning is missing")
	}
	for _, program := range *f.SkipIfRunning {
		if !validProgram.MatchString(program) {
			return Rule{}, fmt.Errorf("skipIfRunning has an invalid program name %q", program)
		}
	}
	r := Rule{ID: *f.ID, Category: *f.Category, Name: *f.Name, Description: *f.Description,
		MinAge: time.Duration(*f.MinAgeHours) * time.Hour, Risk: *f.Risk, RequiresAdmin: *f.RequiresAdmin,
		DefaultEnabled: *f.Default, SkipIfRunning: *f.SkipIfRunning}
	for _, l := range *f.Locations {
		loc, err := parseLocation(l, r.RequiresAdmin)
		if err != nil {
			return Rule{}, err
		}
		r.Locations = append(r.Locations, loc)
	}
	return r, nil
}

func parseLocation(l locationFile, admin bool) (Location, error) {
	if l.BasePath == nil || l.Include == nil || l.Exclude == nil {
		return Location{}, errors.New("a location needs basePath, include and exclude")
	}
	if len(*l.Include) == 0 {
		return Location{}, errors.New("include is empty")
	}
	if err := checkBase(*l.BasePath, admin); err != nil {
		return Location{}, err
	}
	loc := Location{BasePath: *l.BasePath}
	for _, set := range []struct {
		from []string
		to   *[]pattern
	}{{*l.Include, &loc.include}, {*l.Exclude, &loc.exclude}} {
		for _, text := range set.from {
			p, err := parsePattern(text)
			if err != nil {
				return Location{}, err
			}
			*set.to = append(*set.to, p)
		}
	}
	return loc, nil
}

// Where a rule may start. Admin rules may only use the Windows folder, which
// the elevated helper asks Windows for.
var userVariables = []string{"TEMP", "LOCALAPPDATA"}

const windowsFolder = "{Windows}"

func checkBase(base string, admin bool) error {
	start, rest, _ := strings.Cut(base, `\`)
	if admin {
		if start != windowsFolder || rest == "" {
			return fmt.Errorf("an admin rule must start inside %s, not %q", windowsFolder, base)
		}
	} else if name := strings.Trim(start, "%"); start != "%"+name+"%" || !slices.Contains(userVariables, name) {
		return fmt.Errorf("basePath %q must start with a known variable", base)
	} else if rest == "" && name != "TEMP" {
		return fmt.Errorf("basePath %q covers far too much", base)
	}
	if strings.ContainsAny(rest, `/:*?"<>|%`) {
		return fmt.Errorf("basePath %q has characters that aren't allowed", base)
	}
	if rest != "" {
		for part := range strings.SplitSeq(rest, `\`) {
			if strings.Trim(part, ". ") == "" {
				return fmt.Errorf("basePath %q has an empty or dotted part", base)
			}
		}
	}
	return nil
}

// Expand returns the location's folder on this PC. It fails if a variable is
// missing, empty or not a full path.
func (l Location) Expand(getenv func(string) string, windows func() (string, error)) (string, error) {
	start, rest, _ := strings.Cut(l.BasePath, `\`)
	var folder string
	if start == windowsFolder {
		var err error
		if folder, err = windows(); err != nil {
			return "", err
		}
	} else {
		name := strings.Trim(start, "%")
		folder = strings.TrimSpace(getenv(name))
		if folder == "" {
			return "", fmt.Errorf("the environment variable %s is missing or empty", name)
		}
	}
	if !filepath.IsAbs(folder) || strings.HasPrefix(folder, `\\`) || strings.Contains(folder, "%") {
		return "", fmt.Errorf("%s doesn't point to a folder on this PC", start)
	}
	return filepath.Join(folder, rest), nil
}

// IsSystem reports whether the location is inside the Windows folder.
func (l Location) IsSystem() bool { return strings.HasPrefix(l.BasePath, windowsFolder) }

// IsTemp reports whether the location is whatever TEMP is set to.
func (l Location) IsTemp() bool { return l.BasePath == "%TEMP%" }

// Match reports whether the location covers a path, given relative to its
// folder. exclude always wins.
func (l Location) Match(relative string, _ bool) bool {
	parts := split(relative)
	if len(parts) == 0 {
		return false
	}
	for _, p := range l.exclude {
		// Excluding a folder also excludes what is inside it.
		for n := 1; n <= len(parts); n++ {
			if p.match(parts[:n]) {
				return false
			}
		}
	}
	return slices.ContainsFunc(l.include, func(p pattern) bool { return p.match(parts) })
}

// MayContain reports whether anything inside a subfolder could match. It lets a
// search skip folders that the rule has nothing to do with.
func (l Location) MayContain(relative string) bool {
	parts := split(relative)
	return slices.ContainsFunc(l.include, func(p pattern) bool { return p.leadsTo(parts) })
}

// OldEnough reports whether an item may be cleaned, using the later of its
// created and modified dates. An unknown date is never old enough.
func (r *Rule) OldEnough(e *winapi.DirEntry, now time.Time) bool {
	if r.MinAge == 0 {
		return true
	}
	if e.Created <= 0 || e.Modified <= 0 {
		return false
	}
	return now.Sub(winapi.FileTimeToTime(max(e.Created, e.Modified))) >= r.MinAge
}
