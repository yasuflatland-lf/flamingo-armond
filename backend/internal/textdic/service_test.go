package textdic_test

import (
	_ "embed"
	"strings"
	"sync"
	"testing"

	"backend/internal/textdic"
)

// Use rune code points to comply with the repository's ASCII-only source policy.
func jp(runes ...rune) string { return string(runes) }

var (
	defRingo = jp(0x308A, 0x3093, 0x3054)
	defDog   = jp(0x72AC)
	defCat   = jp(0x732B)
	defBird  = jp(0x9CE5)
	defFish  = jp(0x9B5A)
	defBook  = jp(0x672C)

	snipInyou   = jp(0x300C, 0x5F15, 0x7528, 0x300D)
	snipChushak = jp(0xFF08, 0x6CE8, 0x91C8, 0xFF09)
	snipHosoku  = jp(0x300E, 0x88DC, 0x8DB3, 0x300F)
	snipLabel   = jp(0x3010, 0x30E9, 0x30D9, 0x30EB, 0x3011)
	snipChu     = jp(0x3014, 0x6CE8, 0x3015)
	snipMemo    = jp(0x3008, 0x30E1, 0x30E2, 0x3009)
	snipBiko    = jp(0xFF08, 0x5099, 0x8003, 0xFF09)

	hiragana = jp(0x3072, 0x3089, 0x304C, 0x306A)
)

//go:embed testdata/notion_dict_repro.txt
var notionDictRepro string

func TestProcess_EmptyPayload(t *testing.T) {
	t.Parallel()

	words, errs := textdic.Process("")
	if len(words) != 0 {
		t.Errorf("expected 0 words, got %d", len(words))
	}
	if len(errs) != 1 {
		t.Fatalf("expected 1 validation error, got %d (%+v)", len(errs), errs)
	}
	if errs[0].Line != 1 {
		t.Errorf("Line: got %d want 1", errs[0].Line)
	}
	if errs[0].Message != "empty payload" {
		t.Errorf("Message: got %q want %q", errs[0].Message, "empty payload")
	}
	if errs[0].Kind != textdic.SkipKindHard {
		t.Errorf("Kind: got %v want SkipKindHard", errs[0].Kind)
	}
	if errs[0].Snippet != "" {
		t.Errorf("Snippet: got %q want empty (payload-level error has no snippet)", errs[0].Snippet)
	}
}

func TestProcess_BareCRSeparatesLines(t *testing.T) {
	t.Parallel()

	words, errs := textdic.Process("cat \u732b\rdog \u72ac")
	if len(errs) != 0 {
		t.Errorf("expected no validation errors, got %+v", errs)
	}
	want := []textdic.ParsedWord{
		{Front: "cat", Back: "\u732b", Line: 1},
		{Front: "dog", Back: "\u72ac", Line: 2},
	}
	if len(words) != len(want) {
		t.Fatalf("expected 2 words, got %d (%+v)", len(words), words)
	}
	for i, w := range want {
		if words[i] != w {
			t.Errorf("words[%d]: got %+v want %+v", i, words[i], w)
		}
	}
}

func TestProcess_RecoversFromUnrecognizedLineWithCRLF(t *testing.T) {
	t.Parallel()

	input := "good " + defDog + "\r\n" +
		"@broken\r\n" +
		"fine " + defCat + "\r\n"

	words, errs := textdic.Process(input)
	if len(words) != 2 {
		t.Fatalf("expected 2 words after recovery, got %d (%+v)", len(words), words)
	}
	if words[0].Line != 1 {
		t.Errorf("words[0].Line: got %d want 1", words[0].Line)
	}
	if words[1].Line != 3 {
		t.Errorf("words[1].Line: got %d want 3", words[1].Line)
	}
	if !hasValidationError(errs, 2, "unrecognized character '@'") {
		t.Errorf("expected unrecognized-character error on line 2, got %+v", errs)
	}
}

func TestProcess_UnrecognizedCharAtEOFWithoutNewline(t *testing.T) {
	t.Parallel()

	input := "good " + defDog + "\n" +
		"@"

	words, errs := textdic.Process(input)
	if len(words) != 1 {
		t.Fatalf("expected 1 word before EOF error, got %d (%+v)", len(words), words)
	}
	if words[0].Front != "good" {
		t.Errorf("words[0].Front: got %q want %q", words[0].Front, "good")
	}
	if !hasValidationError(errs, 2, "unrecognized character '@'") {
		t.Errorf("expected unrecognized-character error on line 2, got %+v", errs)
	}
}

func TestProcess_LineWithOnlyParenBackIsSkipped(t *testing.T) {
	t.Parallel()

	input := "(comment) only\n" +
		"fine " + defCat + "\n"

	words, errs := textdic.Process(input)
	if len(words) != 1 {
		t.Fatalf("expected 1 word after recovery, got %d (%+v)", len(words), words)
	}
	if words[0].Front != "fine" {
		t.Errorf("words[0].Front: got %q want %q", words[0].Front, "fine")
	}
	if !hasValidationError(errs, 1, "skipped: back-only line (no front)") {
		t.Errorf("expected skipped back-only line on line 1, got %+v", errs)
	}
}

func TestProcess_LineWithOnlyBracketBackIsSkipped(t *testing.T) {
	t.Parallel()

	input := "[bracket] only\n" +
		"fine " + defCat + "\n"

	words, errs := textdic.Process(input)
	if len(words) != 1 {
		t.Fatalf("expected 1 word after recovery, got %d (%+v)", len(words), words)
	}
	if words[0].Front != "fine" {
		t.Errorf("words[0].Front: got %q want %q", words[0].Front, "fine")
	}
	if !hasValidationError(errs, 1, "skipped: back-only line (no front)") {
		t.Errorf("expected skipped back-only line on line 1, got %+v", errs)
	}
}

func TestProcess_IdeographicSpaceBeforeBracketSplits(t *testing.T) {
	t.Parallel()

	wantBack := "(" + jp(0x5BB6, 0x5EAD) + ")"
	input := "breadwinner" + jp(0x3000) + wantBack + "\n"

	words, errs := textdic.Process(input)
	if len(errs) != 0 {
		t.Fatalf("expected no validation errors, got %+v", errs)
	}
	if len(words) != 1 {
		t.Fatalf("expected 1 word, got %d (%+v)", len(words), words)
	}
	if words[0].Front != "breadwinner" {
		t.Errorf("Front: got %q want %q", words[0].Front, "breadwinner")
	}
	if words[0].Back != wantBack {
		t.Errorf("Back: got %q want %q", words[0].Back, wantBack)
	}
	if words[0].Line != 1 {
		t.Errorf("Line: got %d want 1", words[0].Line)
	}
}

func TestProcess_NotionDictRepro(t *testing.T) {
	t.Parallel()

	words, errs := textdic.Process(notionDictRepro)

	wantWords := []textdic.ParsedWord{
		{Front: "alpha", Back: defRingo, Line: 1},
		{Front: "beta", Back: defDog, Line: 3},
		{Front: "gamma", Back: defCat, Line: 5},
		{Front: "delta", Back: defBird, Line: 7},
		{Front: "epsilon", Back: defFish, Line: 9},
		{Front: "zeta", Back: defBook, Line: 11},
		{Front: "eta", Back: defRingo, Line: 13},
		{Front: "theta", Back: defDog, Line: 15},
		{Front: "iota", Back: defCat, Line: 17},
		{Front: "kappa", Back: defBird, Line: 19},
		{Front: "alpha", Back: defRingo, Line: 21},
		{Front: "mu", Back: defFish, Line: 22},
		{Front: "nu", Back: defBook, Line: 24},
		{Front: "xi", Back: defRingo, Line: 26},
		{Front: "omicron", Back: defDog, Line: 27},
		{Front: "pi", Back: defCat, Line: 29},
		{Front: "rho", Back: defBird, Line: 31},
		{Front: "sigma", Back: defFish, Line: 32},
	}
	if len(words) != len(wantWords) {
		t.Fatalf("expected %d parsed words, got %d (%+v)", len(wantWords), len(words), words)
	}
	for i, want := range wantWords {
		if words[i] != want {
			t.Errorf("words[%d]: got %+v want %+v", i, words[i], want)
		}
	}

	type wantErr struct {
		line    int
		message string
		kind    textdic.SkipKind
		snippet string
	}
	wantErrs := []wantErr{
		{2, "skipped: front-only line (no definition)", textdic.SkipKindFrontOnly, "orphan-a"},
		{4, "skipped: back-only line (no front)", textdic.SkipKindBackOnly, defCat},
		{6, "skipped: back-only line (no front)", textdic.SkipKindBackOnly, snipInyou},
		{8, "skipped: back-only line (no front)", textdic.SkipKindBackOnly, snipChushak},
		{10, "skipped: front-only line (no definition)", textdic.SkipKindFrontOnly, "stray-front-10"},
		{12, "skipped: back-only line (no front)", textdic.SkipKindBackOnly, snipHosoku},
		{14, "skipped: front-only line (no definition)", textdic.SkipKindFrontOnly, "lambda-front"},
		{16, "skipped: back-only line (no front)", textdic.SkipKindBackOnly, snipLabel},
		{18, "skipped: front-only line (no definition)", textdic.SkipKindFrontOnly, "front-only-after-streak"},
		{20, "skipped: back-only line (no front)", textdic.SkipKindBackOnly, snipChu},
		{23, "skipped: front-only line (no definition)", textdic.SkipKindFrontOnly, "orphan-b"},
		{25, "skipped: back-only line (no front)", textdic.SkipKindBackOnly, snipMemo},
		{28, "skipped: front-only line (no definition)", textdic.SkipKindFrontOnly, "stray-front-28"},
		{30, "skipped: back-only line (no front)", textdic.SkipKindBackOnly, snipBiko},
	}
	if len(errs) != len(wantErrs) {
		t.Fatalf("expected %d validation errors, got %d (%+v)", len(wantErrs), len(errs), errs)
	}
	for i, want := range wantErrs {
		got := errs[i]
		if got.Line != want.line || got.Message != want.message || got.Kind != want.kind || got.Snippet != want.snippet {
			t.Errorf("errs[%d]: got {Line:%d Message:%q Kind:%v Snippet:%q} want {Line:%d Message:%q Kind:%v Snippet:%q}",
				i, got.Line, got.Message, got.Kind, got.Snippet,
				want.line, want.message, want.kind, want.snippet)
		}
	}
}

func TestProcess_LargePayloadParsesEveryEntry(t *testing.T) {
	t.Parallel()

	const bodyBytes = 1 << 20
	entry := "apple " + defRingo + "\n"
	repeats := bodyBytes / len(entry)
	body := strings.Repeat(entry, repeats)

	words, errs := textdic.Process(body)
	if len(errs) != 0 {
		t.Fatalf("expected no validation errors, got %d (%+v)", len(errs), errs[:1])
	}
	if len(words) != repeats {
		t.Errorf("expected %d parsed words, got %d", repeats, len(words))
	}
}

func TestProcess_LoneFrontAtEOFWithoutTrailingNewline(t *testing.T) {
	t.Parallel()

	_, errs := textdic.Process("orphan")
	if len(errs) != 1 {
		t.Fatalf("expected exactly 1 validation error, got %d (%+v)", len(errs), errs)
	}
	if errs[0].Line != 1 {
		t.Errorf("Line: got %d want 1", errs[0].Line)
	}
	if errs[0].Kind != textdic.SkipKindFrontOnly {
		t.Errorf("Kind: got %v, want SkipKindFrontOnly (lone-front entry must be tagged as front-only skip)", errs[0].Kind)
	}
}

func TestProcess_Concurrent(t *testing.T) {
	t.Parallel()

	input := "apple " + defRingo + "\n" + "dog " + defDog + "\n"

	const goroutines = 10
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			words, errs := textdic.Process(input)
			if len(errs) != 0 {
				t.Errorf("unexpected validation errors: %+v", errs)
				return
			}
			if len(words) != 2 {
				t.Errorf("expected 2 words, got %d", len(words))
			}
		}()
	}

	wg.Wait()
}

func TestProcess_SnippetExtraction(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		input    string
		wantKind textdic.SkipKind
		wantLine int
		wantSnip string
	}{
		{"front-only", "orphan\n", textdic.SkipKindFrontOnly, 1, "orphan"},
		{"back-only", hiragana + "\n", textdic.SkipKindBackOnly, 1, hiragana},
		{"unrecognized", "@broken line\n", textdic.SkipKindUnrecognized, 1, "@broken line"},
		{"unrecognized-eof", "@broken no nl", textdic.SkipKindUnrecognized, 1, "@broken no nl"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, errs := textdic.Process(tc.input)
			if len(errs) == 0 {
				t.Fatalf("expected at least one validation error, got none")
			}
			if tc.name == "unrecognized-eof" && len(errs) != 1 {
				t.Fatalf("unrecognized-eof: expected exactly 1 validation error, got %d: %+v", len(errs), errs)
			}
			got := errs[0]
			if got.Line != tc.wantLine {
				t.Errorf("Line: got %d want %d", got.Line, tc.wantLine)
			}
			if got.Kind != tc.wantKind {
				t.Errorf("Kind: got %v want %v", got.Kind, tc.wantKind)
			}
			if got.Snippet != tc.wantSnip {
				t.Errorf("Snippet: got %q want %q", got.Snippet, tc.wantSnip)
			}
		})
	}
}

func hasValidationError(errs []textdic.ValidationError, line int, contains string) bool {
	for _, e := range errs {
		if e.Line == line && strings.Contains(e.Message, contains) {
			return true
		}
	}
	return false
}

func TestProcess_BlankCRLFLineCountsOnce(t *testing.T) {
	t.Parallel()

	words, errs := textdic.Process("a " + defCat + "\r\n\r\nb " + defDog)
	if len(errs) != 0 || len(words) != 2 || words[0].Line != 1 || words[1].Line != 3 {
		t.Fatalf("want words on lines 1 and 3 and no errors, got words=%+v errs=%+v", words, errs)
	}

	_, errs = textdic.Process("\r\n[")
	if !hasValidationError(errs, 2, "skipped: back-only line (no front)") {
		t.Fatalf("want the back-only skip on line 2, got %+v", errs)
	}
}
