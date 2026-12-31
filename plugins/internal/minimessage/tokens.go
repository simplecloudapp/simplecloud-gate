package minimessage

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// The tokenizer follows Adventure's TokenParser step by step, so that broken or unusual input ends up as the same text.

const escape = '\\'

var errLegacyFormatting = errors.New("legacy formatting codes (§) are not supported in MiniMessage")

type tokenType int

const (
	textToken tokenType = iota
	openTag
	openCloseTag
	closeTag
)

type token struct {
	start, end int
	kind       tokenType
	parts      []span
}

// span is a tag's name or one of its arguments.
type span struct{ start, end int }

func tokenize(message string) ([]token, error) {
	var tokens []token
	err := scan(message, func(start, end int, kind tokenType) {
		tokens = append(tokens, token{start: start, end: end, kind: kind})
	})
	if err != nil {
		return nil, err
	}
	for i := range tokens {
		if tokens[i].kind != textToken {
			tokens[i].parts = splitTag(message, tokens[i])
		}
	}
	return tokens, nil
}

type scanState int

const (
	inText scanState = iota
	inTag
	inString
)

// scan splits the message into text and tags.
func scan(message string, accept func(start, end int, kind tokenType)) error {
	state := inText
	escaped := false
	tokenEnd := 0
	marker := -1
	var quote byte
	for i := 0; i < len(message); i++ {
		if isLegacyCode(message[i:]) {
			return errLegacyFormatting
		}
		char := message[i]
		if escaped {
			escaped = false
			continue
		}
		if char == escape && i+1 < len(message) {
			next := message[i+1]
			switch state {
			case inText:
				escaped = next == '<' || next == escape
			case inString:
				escaped = next == quote || next == escape
			case inTag:
				if next == '<' {
					escaped = true
					state = inText
				}
			}
			if escaped {
				continue
			}
		}
		switch state {
		case inText:
			if char == '<' {
				marker = i
				state = inTag
			}
		case inTag:
			switch char {
			case '>':
				state = inText
				if i == marker+1 {
					break
				}
				if tokenEnd != marker {
					accept(tokenEnd, marker, textToken)
				}
				tokenEnd = i + 1
				accept(marker, tokenEnd, tagType(message[marker:tokenEnd]))
			case '<':
				marker = i
			case '\'', '"':
				quote = char
				if strings.IndexByte(message[i+1:], char) != -1 {
					state = inString
				}
			}
		case inString:
			if char == quote {
				state = inTag
			}
		}
		if i == len(message)-1 && state == inTag {
			// The tag is never closed. Its first character is text, but there may be tags after it.
			i = marker
			state = inText
		}
	}
	if tokenEnd != len(message) || message == "" {
		accept(tokenEnd, len(message), textToken)
	}
	return nil
}

func tagType(tag string) tokenType {
	switch {
	case tag[1] == '/':
		return closeTag
	case tag[len(tag)-2] == '/':
		return openCloseTag
	default:
		return openTag
	}
}

func isLegacyCode(text string) bool {
	after, found := strings.CutPrefix(text, "§")
	if !found || after == "" {
		return false
	}
	code := after[0] | 0x20
	return after[0] >= '0' && after[0] <= '9' || code >= 'a' && code <= 'f' || code >= 'k' && code <= 'o' || code == 'r'
}

// splitTag splits a tag at its colons.
func splitTag(message string, tag token) []span {
	start, end := tag.start+1, tag.end-1
	switch tag.kind {
	case closeTag:
		start++
	case openCloseTag:
		end--
	}
	var parts []span
	var quote byte
	escaped := false
	marker := start
	for i := start; i < end; i++ {
		char := message[i]
		if escaped {
			escaped = false
			continue
		}
		if char == escape && i+1 < len(message) {
			next := message[i+1]
			if quote == 0 {
				escaped = next == '<' || next == escape
			} else {
				escaped = next == quote || next == escape
			}
			if escaped {
				continue
			}
		}
		switch {
		case quote != 0:
			if char == quote {
				quote = 0
			}
		case char == ':':
			if strings.HasPrefix(message[i+1:], "//") {
				break // A URL doesn't need quotes.
			}
			parts = append(parts, span{marker, i})
			marker = i + 1
		case char == '\'' || char == '"':
			quote = char
		}
	}
	if len(parts) == 0 {
		return []span{{start, end}}
	}
	if last := parts[len(parts)-1]; last.end != end {
		parts = append(parts, span{last.end + 1, end})
	}
	return parts
}

// unquote returns an argument without its quotes. Only a quoted argument can contain escaped characters.
func unquote(text string) string {
	if len(text) < 2 || text[0] != '\'' && text[0] != '"' {
		return text
	}
	quote := text[0]
	inner := text[1:]
	if last := len(inner) - 1; inner[last] == '\'' || inner[last] == '"' {
		inner = inner[:last]
	}
	return unescape(inner, quote)
}

// unescape removes the backslash in front of the given character and in front of another backslash.
func unescape(text string, char byte) string {
	if strings.IndexByte(text, escape) == -1 {
		return text
	}
	var result strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == escape && i+1 < len(text) && (text[i+1] == char || text[i+1] == escape) {
			i++
		}
		result.WriteByte(text[i])
	}
	return result.String()
}

func isTagName(name string) bool {
	if name != "" && strings.IndexByte("!?#", name[0]) != -1 {
		name = name[1:]
	}
	for _, char := range strings.ToLower(name) {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '_' && char != '-' {
			return false
		}
	}
	return true
}

func length(text string) int {
	return utf8.RuneCountInString(text)
}
