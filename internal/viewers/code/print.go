package code

import (
	"platen/internal/viewers/view"
	"platen/internal/web"
)

// PrintJob prints the text as highlighted code. name is the file name
// that picks the highlighting.
func (e *Editor) PrintJob(name string) *view.PrintJob {
	text, language := e.St.Buffer.String(), e.Language
	return &view.PrintJob{Layout: web.PrintLayout(e.host.Window(), e.host.View().Palette, func(*web.Page) any {
		return web.CodeLayout(text, name, language)
	})}
}
