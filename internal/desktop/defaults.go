package desktop

// FileType is a group of MIME types that Platen opens, such as every image
// format, and the app that opens them.
type FileType struct {
	ID    string
	Label string
	// App is the name of the app that opens the group's first type, or ""
	// when none does.
	App string
	// Platen tells that Platen opens every type of the group.
	Platen bool
	// Restorable tells that Platen remembers the apps that opened the group
	// before Platen became its default.
	Restorable bool
	// Previous is the name of the app that opened the group's first type
	// before Platen, or "" when the system default opened it.
	Previous string
}

// DefaultApps lists the file types Platen can open by default.
type DefaultApps struct {
	// Installed tells that the system knows Platen's desktop entry, which
	// its package installs. Only an installed app can be a default.
	Installed bool
	Types     []FileType
}

// fileTypes are the groups of the file associations in mygo.config.ts.
var fileTypes = []struct {
	id, label string
	mimes     []string
}{
	{"markdown", "Markdown", []string{"text/markdown"}},
	{"tex", "TeX documents", []string{"text/x-tex"}},
	{"text", "Plain text", []string{"text/plain"}},
	{"pdf", "PDF documents", []string{"application/pdf"}},
	{"docx", "Word documents", []string{"application/vnd.openxmlformats-officedocument.wordprocessingml.document"}},
	{"pptx", "PowerPoint presentations", []string{"application/vnd.openxmlformats-officedocument.presentationml.presentation"}},
	{"svg", "SVG images", []string{"image/svg+xml"}},
	{"images", "Images", []string{"image/png", "image/jpeg", "image/webp", "image/gif", "image/avif", "image/bmp", "image/x-icon"}},
}

// DefaultApps returns the apps that open each file type Platen supports.
func (d *Desktop) DefaultApps() (DefaultApps, error) {
	return defaultApps()
}

// SetDefaultApp makes Platen the app that opens the file type groups with
// the given ids. It remembers the apps that opened them, for
// RestoreDefaultApp.
func (d *Desktop) SetDefaultApp(ids []string) error {
	return setDefaultApp(ids)
}

// RestoreDefaultApp gives the file type groups with the given ids back to
// the apps that opened them before Platen.
func (d *Desktop) RestoreDefaultApp(ids []string) error {
	return restoreDefaultApp(ids)
}
