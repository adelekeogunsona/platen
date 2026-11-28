package desktop

import (
	"os/exec"
	"slices"
	"strings"
	"sync"
)

// FontList holds installed system font families discovered via fontconfig.
type FontList struct {
	All  []string
	Mono []string
}

var (
	fontsOnce sync.Once
	fontsList FontList
)

// SystemFonts returns sorted lists of installed system font families.
func (d *Desktop) SystemFonts() FontList {
	fontsOnce.Do(func() {
		fontsList = FontList{
			All:  fcList(":"),
			Mono: fcList(":spacing=100"),
		}
	})
	return fontsList
}

func fcList(pattern string) []string {
	out, err := exec.Command("fc-list", pattern, "family").Output()
	if err != nil {
		return []string{}
	}
	seen := map[string]struct{}{}
	for _, line := range strings.Split(string(out), "\n") {
		for _, part := range strings.Split(line, ",") {
			name := strings.TrimSpace(part)
			if name != "" {
				seen[name] = struct{}{}
			}
		}
	}
	list := make([]string, 0, len(seen))
	for name := range seen {
		list = append(list, name)
	}
	slices.SortFunc(list, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	return list
}
