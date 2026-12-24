package app

import "github.com/wailsapp/wails/v3/pkg/application"

func init() {
	application.RegisterEvent[ScanProgress](EventScanProgress)
	application.RegisterEvent[ScanFinished](EventScanFinished)
	application.RegisterEvent[CleanProgress](EventCleanProgress)
	application.RegisterEvent[bool](EventAdminEnded)
}

// WailsHost connects the services to the running desktop app.
type WailsHost struct{}

// Emit sends an event to the UI.
func (WailsHost) Emit(event string, data any) { application.Get().Event.Emit(event, data) }

// ChooseFolder shows the Windows folder picker.
func (WailsHost) ChooseFolder(title string) (string, error) {
	return application.Get().Dialog.OpenFile().SetTitle(title).
		CanChooseDirectories(true).CanChooseFiles(false).PromptForSingleSelection()
}

// ChooseFile shows the Windows file picker.
func (WailsHost) ChooseFile(title string) (string, error) {
	return application.Get().Dialog.OpenFile().SetTitle(title).
		CanChooseDirectories(false).CanChooseFiles(true).PromptForSingleSelection()
}

// CopyText puts text on the clipboard.
func (WailsHost) CopyText(text string) bool { return application.Get().Clipboard.SetText(text) }

// Quit closes the app.
func (WailsHost) Quit() { application.Get().Quit() }
