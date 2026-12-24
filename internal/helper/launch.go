package helper

import (
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/appinfo"
	"laytzpc-cleaner/internal/launch"
)

// The two programs that work together. Both are in the same folder.
const (
	appProgram    = appinfo.ID + ".exe"
	helperProgram = launch.HelperProgram
)

// Launch starts the helper, which makes Windows show its admin prompt, and
// connects to it.
func Launch() (*Client, error) {
	l, err := listen()
	if err != nil {
		return nil, err
	}
	process, err := launch.Helper(fmt.Sprintf("%s %d", l.name, os.Getpid()))
	if err != nil {
		l.close()
		switch {
		case errors.Is(err, launch.ErrDeclined):
			return nil, ErrDeclined
		case errors.Is(err, launch.ErrMissing):
			return nil, ErrMissing
		}
		return nil, err
	}
	defer windows.CloseHandle(process)
	conn, err := l.accept(process, 30*time.Second)
	if err != nil {
		l.close() // the helper closes by itself when it can't connect
		return nil, fmt.Errorf("the helper didn't connect: %v", err)
	}
	return NewClient(conn), nil
}
