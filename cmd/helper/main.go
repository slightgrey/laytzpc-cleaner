// The admin helper. The app starts it when the user wants to clean something
// that needs admin permission. It has no window.
package main

import (
	"os"

	"laytzpc-cleaner/internal/helper"
)

func main() {
	if helper.Main(os.Args[1:]) != nil {
		os.Exit(1)
	}
}
