package main

import (
	"bytes"
	"errors"
)

// Replace comments and trailing commas with whitespace, preserving offsets.
// Leave strings and JSON syntax validation to encoding/json.
func normalizeConfig(b []byte) error {
	quoted := false
	for i := 0; i < len(b); i++ {
		if quoted && b[i] == '\\' {
			i++ // Skip the escaped character, including escaped quotes.
			continue
		}
		if b[i] == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		if b[i] == ']' || b[i] == '}' {
			// Earlier comments have already been blanked. Keep [,] and {,} invalid.
			prefix := bytes.TrimRight(b[:i], " \t\r\n")
			if n := len(prefix); n > 0 && prefix[n-1] == ',' {
				before := bytes.TrimRight(prefix[:n-1], " \t\r\n")
				if len(before) > 0 && before[len(before)-1] != '[' && before[len(before)-1] != '{' {
					prefix[n-1] = ' '
				}
			}
			continue
		}
		if b[i] != '/' || i+1 == len(b) {
			continue
		}
		start := i
		switch b[i+1] {
		case '/':
			for i < len(b) && b[i] != '\n' && b[i] != '\r' {
				i++
			}
		case '*':
			end := bytes.Index(b[i+2:], []byte("*/"))
			if end < 0 {
				return errors.New("unterminated block comment")
			}
			i += end + 4
		default:
			continue
		}
		for j := start; j < i; j++ {
			b[j] = ' '
		}
		i--
	}
	return nil
}
