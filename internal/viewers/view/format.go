package view

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// FormatBytes writes a size as "512 B", "4.2 KB" or "38 MB".
func FormatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB"}
	v := float64(n) / 1024
	u := 0
	for v >= 1024 && u < len(units)-1 {
		v /= 1024
		u++
	}
	if v < 10 {
		return fmt.Sprintf("%.1f %s", v, units[u])
	}
	return fmt.Sprintf("%d %s", int(math.Round(v)), units[u])
}

// FormatProgress writes "Loaded 4 of 412 MB", both sizes in the unit of
// the larger.
func FormatProgress(loaded, total int64) string {
	mb := total >= 1<<20
	div, unit := float64(1024), "KB"
	if mb {
		div, unit = 1<<20, "MB"
	}
	f := func(n int64) string {
		v := float64(n) / div
		if v < 10 && v != math.Trunc(v) {
			return fmt.Sprintf("%.1f", v)
		}
		return fmt.Sprint(int(math.Round(v)))
	}
	return fmt.Sprintf("Loaded %s of %s %s", f(loaded), f(total), unit)
}

// FormatWhen writes when a file was opened: "Just now", "2 hours ago",
// "Yesterday", "Mon" or "12 Oct".
func FormatWhen(ms int64, now time.Time) string {
	at := time.UnixMilli(ms)
	diff := now.Sub(at)
	switch {
	case diff < time.Minute:
		return "Just now"
	case diff < time.Hour:
		return plural(int(diff/time.Minute), "minute") + " ago"
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !at.Before(today):
		return plural(int(diff/time.Hour), "hour") + " ago"
	case !at.Before(today.AddDate(0, 0, -1)):
		return "Yesterday"
	case !at.Before(today.AddDate(0, 0, -6)):
		return at.Format("Mon")
	}
	return at.Format("2 Jan")
}

func plural(n int, unit string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", unit)
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// DecodeText decodes UTF-8, or Latin-1 when the bytes are not valid UTF-8,
// and names the encoding.
func DecodeText(data []byte) (text, encoding string) {
	if utf8.Valid(data) {
		return string(data), "UTF-8"
	}
	runes := make([]rune, len(data))
	for i, b := range data {
		runes[i] = rune(b)
	}
	return string(runes), "Latin-1"
}

// Extension returns the lower-case extension of a file name, without the
// dot.
func Extension(name string) string {
	ext := filepath.Ext(name)
	if ext == "" || ext == name {
		return ""
	}
	return strings.ToLower(ext[1:])
}

// GroupDigits writes 1234567 as "1,234,567".
func GroupDigits(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
