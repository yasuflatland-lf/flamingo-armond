package textdic

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestSplitLine_DecidedRows(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		line, front, back string
	}{
		{"T-shirt T\u30b7\u30e3\u30c4", "T-shirt", "T\u30b7\u30e3\u30c4"},
		{"X-ray X\u7dda", "X-ray", "X\u7dda"},
		{"3D 3\u6b21\u5143", "3D", "3\u6b21\u5143"},
		{"the USA\u30a2\u30e1\u30ea\u30ab", "the", "USA\u30a2\u30e1\u30ea\u30ab"},
		{"vitamin C\u30d3\u30bf\u30df\u30f3", "vitamin", "C\u30d3\u30bf\u30df\u30f3"},
		{"red apple:\u8d64\u3044\u308a\u3093\u3054", "red", "apple:\u8d64\u3044\u308a\u3093\u3054"},
		{"banana\ta yellow fruit", "banana", "a yellow fruit"},
		{"apple\tapple (the fruit)", "apple", "apple (the fruit)"},
		{"apple\u3000red fruit", "apple", "red fruit"},
		{"New\u3000York \u30cb\u30e5\u30fc\u30e8\u30fc\u30af", "New", "York \u30cb\u30e5\u30fc\u30e8\u30fc\u30af"},
		{"New York\u30cb\u30e5\u30fc\u30e8\u30fc\u30af", "New York", "\u30cb\u30e5\u30fc\u30e8\u30fc\u30af"},
		{"Mt. Fuji\u5bcc\u58eb\u5c71", "Mt. Fuji", "\u5bcc\u58eb\u5c71"},
		{"look up\u8abf\u3079\u308b", "look up", "\u8abf\u3079\u308b"},
		{"web meeting web\u4f1a\u8b70", "web meeting web", "\u4f1a\u8b70"},
		{"run \u8d70\u308b\u3000\u8d70\u3063\u305f", "run", "\u8d70\u308b\u3000\u8d70\u3063\u305f"},
		{"apple\t\u308a\u3093\u3054", "apple", "\u308a\u3093\u3054"},
		{"IT engineer IT \u7cfb\u306e\u6280\u8853\u8005", "IT engineer IT", "\u7cfb\u306e\u6280\u8853\u8005"},
		{"T\u30b7\u30e3\u30c4", "T", "\u30b7\u30e3\u30c4"},
		{"apple (the fruit)", "apple", "(the fruit)"},
		{"\u308a\u3093\u3054 apple", "", "\u308a\u3093\u3054 apple"},
		{"\u308a\u3093\u3054\tapple", "", "\u308a\u3093\u3054\tapple"},
		{"primary breadwinner (\u72ac)", "primary breadwinner", "(\u72ac)"},
		{"take(s) \u72ac", "take(s)", "\u72ac"},
		{"just a front", "just a front", ""},
		{"[verb]", "", "[verb]"},
		{"word [verb]", "word", "[verb]"},
		{"word (note)\tback", "word (note)", "back"},
		{"a \u00e9\u00fc\u732b", "a \u00e9\u00fc", "\u732b"},
		{"go \u00e9\u732b", "go", "\u00e9\u732b"},
		{"go \u732b\tcat", "go", "\u732b\tcat"},
		{"a\xff\tb\xfe", "a\xff", "b\xfe"},
	} {
		t.Run(tc.line, func(t *testing.T) {
			front, back := splitLine(tc.line)
			require.Equal(t, tc.front, front)
			require.Equal(t, tc.back, back)
		})
	}
}

func TestSplitLine_Property_NothingLostOrRepeated(t *testing.T) {
	t.Parallel()
	lines := rapid.OneOf(rapid.String(), rapid.Map(rapid.SliceOf(rapid.SampledFrom(
		[]string{"a", "X", " ", "\t", "\u3000", "\u732b", "(", "[", "\xff"},
	)), func(parts []string) string { return strings.Join(parts, "") }))
	rapid.Check(t, func(t *rapid.T) {
		line := strings.TrimSpace(lines.Draw(t, "line"))
		if line == "" || strings.ContainsAny(line, "\r\n") {
			return
		}
		front, back := splitLine(line)
		require.True(t, strings.HasPrefix(line, front))
		require.True(t, strings.HasSuffix(line, back))
		require.LessOrEqual(t, len(front)+len(back), len(line))
		require.Empty(t, strings.TrimSpace(line[len(front):len(line)-len(back)]))
	})
}

func TestSplitLine_Property_SeparatorBeforeJapaneseWins(t *testing.T) {
	t.Parallel()
	fronts := rapid.String().Filter(func(s string) bool {
		return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n\t\u3000") && strings.IndexFunc(s, isJapanese) < 0
	})
	backs := rapid.String().Filter(func(s string) bool { return !strings.ContainsAny(s, "\r\n") })
	rapid.Check(t, func(t *rapid.T) {
		f := fronts.Draw(t, "front")
		b := backs.Draw(t, "back")
		sep := rapid.SampledFrom([]string{"\t", "\u3000"}).Draw(t, "separator")
		front, back := splitLine(f + sep + b)
		require.Equal(t, strings.TrimSpace(f), front)
		require.Equal(t, strings.TrimSpace(b), back)
	})
}
