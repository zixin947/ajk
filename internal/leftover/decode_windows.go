package leftover

import (
	"bytes"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

// Decode reads a text in any of the ways programs on Windows write one: UTF-8,
// two bytes for each letter, or what this computer is set to.
func Decode(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xef, 0xbb, 0xbf}):
		return string(b[3:])
	case bytes.HasPrefix(b, []byte{0xff, 0xfe}):
		return Wide(b[2:], false)
	case bytes.HasPrefix(b, []byte{0xfe, 0xff}):
		return Wide(b[2:], true)
	case len(b) == 0 || utf8.Valid(b):
		return string(b)
	}
	page := windows.GetACP()
	if page == 65001 {
		page = 936
	}
	u := make([]uint16, len(b))
	n, err := windows.MultiByteToWideChar(page, 0, &b[0], int32(len(b)), &u[0], int32(len(u)))
	if err != nil {
		return string(b)
	}
	return string(utf16.Decode(u[:n]))
}

// Wide reads two bytes for each letter.
func Wide(b []byte, big bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if big {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return string(utf16.Decode(u))
}

// shortcut is all the text in a .lnk, whatever way each part is written in.
func shortcut(b []byte) string {
	clean := func(s string) string {
		return string(bytes.Map(func(r rune) rune {
			if r < ' ' || r == utf8.RuneError {
				return '\n'
			}
			return r
		}, []byte(s)))
	}
	out := clean(Decode(bytes.ReplaceAll(b, []byte{0}, []byte{'\n'})))
	for from := 0; from < min(2, len(b)); from++ {
		out += "\n" + clean(Wide(b[from:], false))
	}
	return out
}
