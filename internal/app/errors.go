package app

import (
	"errors"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/scanner"
)

// plain turns an engine error into a message for the user that says what
// happened and what to do next.
func plain(err error) error {
	switch {
	case errors.Is(err, scanner.ErrNetworkDrive):
		return errors.New("Network drives aren't supported. Choose a folder on this PC.")
	case errors.Is(err, scanner.ErrNotFolder):
		return errors.New("That isn't a folder. Choose a drive or folder to scan.")
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return errors.New("Windows doesn't allow this app to open that folder. Choose another one.")
	case errors.Is(err, windows.ERROR_FILE_NOT_FOUND), errors.Is(err, windows.ERROR_PATH_NOT_FOUND), errors.Is(err, windows.ERROR_NOT_READY):
		return errors.New("That folder or drive isn't there any more. Check that it's connected, then try again.")
	}
	return errors.New("Windows reported a problem: " + err.Error())
}
