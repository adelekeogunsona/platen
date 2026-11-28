package files

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
)

const (
	scanBlockBytes = 1 << 20
	maxMatches     = 10000
)

// SearchResult lists where a query occurs in a file. Matches holds the first
// ten thousand; Total counts them all.
type SearchResult struct {
	Matches []Match
	Total   int
}

// Match is one occurrence of a search query.
type Match struct {
	Offset int64
	Line   int
}

func openSized(path string) (*os.File, os.FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, describe(err)
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, describe(err)
	}
	return f, info, nil
}

// search finds query in the file at path, read in blocks of 1 MB.
func search(ctx context.Context, path, query string, matchCase bool) (SearchResult, error) {
	res := SearchResult{Matches: []Match{}}
	if query == "" {
		return res, nil
	}
	f, _, err := openSized(path)
	if err != nil {
		return res, err
	}
	defer f.Close()

	needle := []byte(query)
	if !matchCase {
		needle = asciiLower(needle)
	}
	overlap := len(needle) - 1
	buf := make([]byte, scanBlockBytes+overlap)
	line := 1
	for pos := int64(0); ; pos += scanBlockBytes {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		n, err := f.ReadAt(buf, pos)
		if err != nil && !errors.Is(err, io.EOF) {
			return res, err
		}
		block := buf[:n]
		if !matchCase {
			block = asciiLower(block)
		}
		owned := min(n, scanBlockBytes)
		counted := 0
		for from := 0; from < owned; {
			i := bytes.Index(block[from:], needle)
			if i < 0 || from+i >= owned {
				break
			}
			at := from + i
			line += bytes.Count(block[counted:at], []byte{'\n'})
			counted = at
			res.Total++
			if len(res.Matches) < maxMatches {
				res.Matches = append(res.Matches, Match{Offset: pos + int64(at), Line: line})
			}
			from = at + max(len(needle), 1)
		}
		line += bytes.Count(block[counted:owned], []byte{'\n'})
		if n < len(buf) {
			return res, nil
		}
	}
}

// asciiLower lowercases ASCII letters in place and keeps every other byte,
// so offsets match the file.
func asciiLower(b []byte) []byte {
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return b
}
