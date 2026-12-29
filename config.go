package main

import (
	"bytes"
	"errors"
)

// Replace comments with whitespace so tokens on either side stay separate.
// Leave strings and JSON syntax validation to encoding/json.
func stripComments(b []byte) error {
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
		if quoted || b[i] != '/' || i+1 == len(b) {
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
