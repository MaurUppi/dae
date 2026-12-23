/*
 * SPDX-License-Identifier: AGPL-3.0-only
 * Copyright (c) 2026, daeuniverse Organization <dae@v2raya.org>
 */

package config_parser

import (
	"regexp"
	"slices"
	"strings"

	"github.com/antlr/antlr4/runtime/Go/antlr/v4"
	"github.com/daeuniverse/dae-config-dist/go/dae_config"
)

// gapPart divides the text between two tokens into white space, comments and
// text that the lexer dropped as an error.
var gapPart = regexp.MustCompile(`\s+|#[^\r\n]*|/\*(?s:.*?)\*/|\S[^\r\n]*`)

// MaskRule selects the values that MaskValues hides.
type MaskRule struct {
	Section  string // empty: the key in all sections
	Key      string
	Comments bool // hide the values in comments too
}

// MaskValues replaces each non-empty value of the keys with the placeholder in
// single quotes. A value includes the text that touches it. All other text stays
// the same. The content can be text that Parse refuses.
//
// Give all rules in one call. A second call reads text with new quotes, in which
// the lexer can find other tokens than in the original text.
func MaskValues(content, placeholder string, rules ...MaskRule) string {
	m := valueMasker{quoted: "'" + placeholder + "'"}
	for _, rule := range rules {
		if rule.Comments {
			m.comments = append(m.comments, regexp.MustCompile(`(\b`+regexp.QuoteMeta(rule.Key)+`\s*:\s*)(\S(?:[^\r\n]*\S)?)`))
		}
	}
	lexer := dae_config.Newdae_configLexer(antlr.NewInputStream(content))
	lexer.RemoveErrorListeners()

	// The token positions count runes. A conversion to runes and back would
	// change bytes that are not UTF-8.
	offsets := make([]int, 0, len(content)+1)
	for i := range content {
		offsets = append(offsets, i)
	}
	offsets = append(offsets, len(content))

	done, previous, section, depth := 0, "", "", 0
	for _, token := range lexer.GetAllTokens() {
		start, end := offsets[token.GetStart()], offsets[token.GetStop()+1]
		m.gap(content[done:start])
		text := content[start:end]
		switch text {
		case "{":
			if depth == 0 {
				section = previous
			}
			depth++
		case "}":
			depth--
		}
		m.token(text, text == ":" && slices.ContainsFunc(rules, func(rule MaskRule) bool {
			return previous == rule.Key && (rule.Section == "" || rule.Section == section)
		}))
		done, previous = end, text
	}
	m.gap(content[done:])
	m.flush()
	return m.out.String()
}

type valueMasker struct {
	quoted   string
	comments []*regexp.Regexp
	out      strings.Builder
	value    string // the part of the current value that was read
	want     bool   // a value can start here
	list     bool   // a comma continues the values of the key
}

// token reads one token. A value includes all text that touches it, because the
// lexer divides hun'te'r2 into three tokens.
func (m *valueMasker) token(text string, startsValue bool) {
	switch {
	case startsValue:
		m.flush()
		m.want, m.list = true, true
	case text == ",":
		m.flush()
		m.want = m.list
	case text == "{" || text == "}":
		m.flush()
		m.want, m.list = false, false
	case m.want || m.value != "":
		m.value += text
		m.want = false
		return
	default:
		m.list = false
	}
	m.out.WriteString(text)
}

// gap reads the text between two tokens.
func (m *valueMasker) gap(text string) {
	for _, part := range gapPart.FindAllString(text, -1) {
		skipped := strings.TrimSpace(part) == "" || part[0] == '#' || strings.HasPrefix(part, "/*")
		if !skipped && (m.want || m.value != "") {
			m.value += part
			m.want = false
			continue
		}
		m.flush()
		m.out.WriteString(m.maskLines(part))
	}
}

// maskLines hides the rest of the line after the key, because the text in a
// comment has no grammar.
func (m *valueMasker) maskLines(text string) string {
	end := ""
	if strings.HasPrefix(text, "/*") && strings.HasSuffix(text, "*/") {
		text, end = strings.TrimSuffix(text, "*/"), "*/"
	}
	for _, comment := range m.comments {
		text = comment.ReplaceAllStringFunc(text, func(match string) string {
			groups := comment.FindStringSubmatch(match)
			return groups[1] + m.mask(groups[2])
		})
	}
	return text + end
}

// flush writes the current value.
func (m *valueMasker) flush() {
	if m.value != "" {
		m.out.WriteString(m.mask(m.value))
		m.value = ""
	}
}

func (m *valueMasker) mask(value string) string {
	if value == "''" || value == `""` {
		return value
	}
	return m.quoted
}
