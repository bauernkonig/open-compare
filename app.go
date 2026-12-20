//go:build wails

package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/bauernkonig/open-compare/internal/service"
)

// App is the Wails binding surface for the GUI. It is a thin shell:
// every method delegates to internal/service (extract + diff + render)
// and surfaces the underlying Go error unchanged. No diff, extraction,
// or rendering logic lives here or in the frontend.
type App struct {
	ctx context.Context
}

// NewApp creates a new App application struct.
func NewApp() *App {
	return &App{}
}

// startup is called when the app starts. The context is saved so we
// can call the runtime methods (native file dialogs).
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// PickDocument opens a native file dialog restricted to the supported
// inputs (.docx, .pdf) and returns the chosen path, or "" if cancelled.
func (a *App) PickDocument() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                "Choose document",
		Filters:              []runtime.FileFilter{{DisplayName: "Documents (*.docx, *.pdf)", Pattern: "*.docx;*.pdf"}},
		CanCreateDirectories: false,
	})
}

// PickRedlineOutput opens a native save dialog for the tracked-changes
// .docx and returns the chosen path, or "" if cancelled.
func (a *App) PickRedlineOutput() (string, error) {
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save tracked-changes document",
		Filters:         []runtime.FileFilter{{DisplayName: "Word document (*.docx)", Pattern: "*.docx"}},
		DefaultFilename: "redline.docx",
	})
}

// Engines returns the available diff engines ("structural", "text").
func (a *App) Engines() []string {
	return service.Engines()
}

// Compare extracts and diffs left and right with the named engine and
// returns the GUI-facing report. Errors from extract/diff are returned
// as-is so the UI can show the underlying Go error.
func (a *App) Compare(leftPath, rightPath, engine string) (service.Report, error) {
	cs, strategy, err := service.Compare(leftPath, rightPath, engine)
	if err != nil {
		return service.Report{}, err
	}
	return service.ToReport(cs, strategy.Name()), nil
}

// GenerateRedline writes a tracked-changes .docx from the left
// document. It re-runs the same extract+diff as Compare, so the
// redline always matches the report the user just saw. Render errors
// (e.g. non-.docx left document) are returned as-is.
func (a *App) GenerateRedline(leftPath, rightPath, engine, outPath string) error {
	return service.GenerateRedline(leftPath, rightPath, engine, outPath)
}
