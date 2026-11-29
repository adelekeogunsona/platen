// Package code is the text editor every editable viewer shares: the
// design's editor colors, the find bar, the minimap, line endings and
// indentation, loading, reloading and the cursor status.
package code

import (
	"github.com/egoist/mygo/ui/editor"

	"platen/internal/ui/theme"
)

var (
	themeOf     *theme.Tokens
	cachedTheme *editor.Theme
)

// Theme is the editor's colors on the design tokens: paper ground, a quiet
// gutter, an accent caret, and the syn-* colors for code.
func Theme(t *theme.Tokens) *editor.Theme {
	if t == themeOf {
		return cachedTheme
	}
	th := &editor.Theme{
		Background:        t.Paper,
		Text:              t.Ink,
		LineNumber:        t.InkFaint,
		ActiveLineNumber:  t.Ink,
		ActiveLine:        t.Ink.Alpha(0.04),
		Selection:         t.Selection,
		InactiveSelection: t.Selection,
		Cursor:            t.Accent,
		MatchingBracket:   t.Accent.Alpha(0.16),
		Match:             t.Selection,
		CurrentMatch:      t.Accent.Alpha(0.42),
		Occurrence:        t.Accent.Alpha(0.12),
		IndentGuide:       t.LineSoft,
		ActiveIndentGuide: t.Line,
		WrapGuide:         t.LineSoft,
		Whitespace:        t.InkFaint,
		Error:             t.Danger,
		Warning:           t.Warning,
		Info:              t.Accent,
		Hint:              t.InkMuted,
		Added:             t.Success,
		Deleted:           t.Danger,
		Modified:          t.Warning,
	}
	set := func(c editor.TokenStyle, kinds ...editor.TokenKind) {
		for _, k := range kinds {
			th.Tokens[k] = c
		}
	}
	set(editor.TokenStyle{Color: t.SynKeyword}, editor.TokenKeyword, editor.TokenMeta)
	set(editor.TokenStyle{Color: t.SynString}, editor.TokenString, editor.TokenRegexp, editor.TokenInserted, editor.TokenCode)
	set(editor.TokenStyle{Color: t.SynNumber}, editor.TokenNumber, editor.TokenConstant, editor.TokenEscape)
	set(editor.TokenStyle{Color: t.SynComment}, editor.TokenComment)
	set(editor.TokenStyle{Color: t.SynFunction}, editor.TokenFunction)
	set(editor.TokenStyle{Color: t.SynType}, editor.TokenType, editor.TokenTag)
	set(editor.TokenStyle{Color: t.SynProperty}, editor.TokenProperty, editor.TokenAttribute)
	set(editor.TokenStyle{Color: t.Ink, Bold: true}, editor.TokenHeading)
	set(editor.TokenStyle{Italic: true}, editor.TokenEmphasis)
	set(editor.TokenStyle{Bold: true}, editor.TokenStrong)
	set(editor.TokenStyle{Color: t.Accent}, editor.TokenLink)
	set(editor.TokenStyle{Color: t.Danger}, editor.TokenDeleted, editor.TokenInvalid)
	themeOf, cachedTheme = t, th
	return th
}

// TokenColor is the color the editor gives a kind of token.
func TokenColor(t *theme.Tokens, k editor.TokenKind) (c editor.TokenStyle) {
	c = Theme(t).Tokens[k]
	if c.Color == (editor.TokenStyle{}).Color {
		c.Color = t.Ink
	}
	return c
}

var (
	proseOf     *theme.Tokens
	cachedProse *editor.Theme
)

// ProseTheme is Theme for text set as prose: code and struck text in the
// ink of the words around them, the marks that show on caret lines faint.
func ProseTheme(t *theme.Tokens) *editor.Theme {
	if t == proseOf {
		return cachedProse
	}
	th := *Theme(t)
	th.Tokens[editor.TokenCode] = editor.TokenStyle{Color: t.Ink}
	th.Tokens[editor.TokenDeleted] = editor.TokenStyle{Color: t.InkMuted}
	th.Tokens[editor.TokenMeta] = editor.TokenStyle{Color: t.InkFaint}
	th.Tokens[editor.TokenPunctuation] = editor.TokenStyle{Color: t.InkFaint}
	proseOf, cachedProse = t, &th
	return cachedProse
}
