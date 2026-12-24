package textdic

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type lexToken struct {
	tok  int
	str  string
	line int
}

type lexer struct {
	rest      string
	lineNo    int
	tokenLine int
	pending   []lexToken
	errors    []parseError
}

func newLexer(input string) *lexer {
	return &lexer{rest: input, lineNo: 1, tokenLine: 1}
}

func (l *lexer) Lex(lval *yySymType) int {
	if len(l.pending) == 0 {
		if l.rest == "" {
			return 0
		}
		line := l.rest
		if i := strings.IndexAny(line, "\r\n"); i >= 0 {
			l.rest = line[i+1:]
			if line[i] == '\r' {
				l.rest = strings.TrimPrefix(l.rest, "\n")
			}
			line = line[:i]
		} else {
			l.rest = ""
		}
		l.queueLine(strings.TrimSpace(line))
		l.lineNo++
	}

	token := l.pending[0]
	l.pending = l.pending[1:]
	lval.str, lval.line = token.str, token.line
	l.tokenLine = token.line
	return token.tok
}

func (l *lexer) queueLine(line string) {
	l.pending = make([]lexToken, 0, 3)
	if first, _ := utf8.DecodeRuneInString(line); line != "" && !canStartLine(first) {
		l.errors = append(l.errors, parseError{
			Line:    l.lineNo,
			Message: fmt.Sprintf("unrecognized character %q", first),
			Kind:    SkipKindUnrecognized,
			Snippet: line,
		})
	} else if line != "" {
		front, back := splitLine(line)
		if front != "" {
			l.pending = append(l.pending, lexToken{WORD, front, l.lineNo})
		}
		if back != "" {
			l.pending = append(l.pending, lexToken{DEFINITION, back, l.lineNo})
		}
	}
	l.pending = append(l.pending, lexToken{NEWLINE, "", l.lineNo})
}

// lineNo may have advanced past the offending line terminator.
func (l *lexer) Error(e string) {
	line := l.tokenLine
	if line < 1 {
		line = l.lineNo
	}
	l.errors = append(l.errors, parseError{Line: line, Message: e, Kind: SkipKindHard, Snippet: ""})
}
