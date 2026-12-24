// Package cleaner coordinates a cleanup: finding files, showing a preview and
// reporting results. It never deletes anything itself; see package safety.
package cleaner

import (
	"slices"

	"laytzpc-cleaner/internal/rules"
)

// RecycleBin is the ID of the one category that isn't based on rules.
const RecycleBin = "recycle-bin"

// Category is one card on the Clean Up screen.
type Category struct {
	ID             string
	Name           string
	Description    string
	Risk           rules.Risk
	DefaultEnabled bool
	RequiresAdmin  bool
}

// Categories in the order they are shown. Labels and defaults of rule-based
// categories come from their rules.
var categoryText = []Category{
	{ID: "user-temp", Name: "Temporary files left by apps",
		Description: "Files that apps made for short-term use and didn't clean up. Only files older than 24 hours are included. Apps recreate what they need."},
	{ID: "display-caches", Name: "Thumbnails and graphics cache",
		Description: "Small picture previews and prepared graphics data. Windows makes them again when needed. File Explorer usually keeps some of these files in use, so it's normal that a few are skipped."},
	{ID: "crash-reports", Name: "Crash dumps and error reports",
		Description: "Records of apps that crashed. They only help the people who make those apps. Your own files are not included."},
	{ID: "browser-caches", Name: "Browser caches",
		Description: "Copies of website files kept to load pages faster. Bookmarks, passwords, history and sign-ins are not touched. Websites may load a little slower the first time."},
	{ID: "windows-temp", Name: "Temporary files left by Windows",
		Description: "Files that Windows and installers made for short-term use. Only files older than 24 hours are included."},
	{ID: "windows-update", Name: "Downloaded Windows updates",
		Description: "Update files that Windows already downloaded. Windows downloads them again if it still needs them, which uses your internet connection."},
	{ID: RecycleBin, Name: "Recycle Bin", Risk: rules.Review,
		Description: "Everything you deleted that is still in the Recycle Bin. After emptying it, those files can't be restored."},
}

// AdminCategories lists the categories that only the admin helper can clean.
func AdminCategories(all []rules.Rule) []Category {
	return categories(slices.DeleteFunc(slices.Clone(all), func(r rules.Rule) bool { return !r.RequiresAdmin }), false)
}

// categories lists the categories that have at least one rule.
func categories(all []rules.Rule, withBin bool) []Category {
	var list []Category
	for _, c := range categoryText {
		if c.ID == RecycleBin {
			if withBin {
				list = append(list, c)
			}
			continue
		}
		in := rulesOf(all, c.ID)
		if len(in) == 0 {
			continue
		}
		// If rules ever disagree, the more careful choice wins.
		c.Risk, c.DefaultEnabled = rules.Safe, true
		for _, r := range in {
			if r.Risk != rules.Safe {
				c.Risk = rules.Review
			}
			c.DefaultEnabled = c.DefaultEnabled && r.DefaultEnabled
			c.RequiresAdmin = c.RequiresAdmin || r.RequiresAdmin
		}
		list = append(list, c)
	}
	return list
}

func rulesOf(all []rules.Rule, category string) []rules.Rule {
	return slices.DeleteFunc(slices.Clone(all), func(r rules.Rule) bool { return r.Category != category })
}
