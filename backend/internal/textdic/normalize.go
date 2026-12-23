package textdic

import "strings"

var lineBreakReplacer = strings.NewReplacer(
	"\v", "\n",
	"\f", "\n",
	"\u0085", "\n",
	"\u2028", "\n",
	"\u2029", "\n",
)

func normalizeInput(input string) string {
	return lineBreakReplacer.Replace(strings.TrimPrefix(input, "\ufeff"))
}
