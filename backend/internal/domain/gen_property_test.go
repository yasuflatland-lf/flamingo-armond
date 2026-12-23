package domain

import (
	"strings"
	"time"

	"pgregory.net/rapid"
)

// Exercise whitespace strings.TrimSpace removes (U+3000, NBSP, U+0085) and retains (ZWSP, U+FEFF).
var textAtoms = []string{
	"\x00", "\x01", "\u00ad",
	" ", "\t", "\n", "\r\n", "\u3000", "\u00a0", "\u200b", "\u0301",
	"a", "Z", "!", "_", "%", "\\", "\u732b", "e\u0301", "\U0001F44D",
	"\U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466", "\ufeff", "\u0085",
}

func genText(maxAtoms, capHint int) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		atoms := rapid.SliceOfN(rapid.SampledFrom(textAtoms), 0, maxAtoms).Draw(t, "atoms")
		s := strings.Join(atoms, "")
		if capHint > 0 && rapid.IntRange(0, 3).Draw(t, "pad") == 0 {
			n := rapid.IntRange(capHint-1, capHint+1).Draw(t, "n")
			unit := rapid.SampledFrom([]string{"a", "\U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466"}).Draw(t, "unit")
			s = strings.Repeat(unit, n) + s
		}
		return s
	})
}

func genInstant() *rapid.Generator[time.Time] {
	zones := []*time.Location{time.UTC, time.FixedZone("p09", 9*3600), time.FixedZone("m11", -11*3600), time.FixedZone("p14", 14*3600)}
	return rapid.Custom(func(t *rapid.T) time.Time {
		day := drawUniform(t, "day", 36525)
		midnight := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(day))
		var offset time.Duration
		if drawUniform(t, "boundary", 4) == 0 {
			offset = rapid.SampledFrom([]time.Duration{-time.Second, -time.Microsecond, -time.Nanosecond, 0, time.Nanosecond, time.Microsecond, time.Second}).Draw(t, "offset")
		} else {
			offset = time.Duration(drawUniform(t, "ns", int64(24*time.Hour)))
		}
		return midnight.Add(offset).In(rapid.SampledFrom(zones).Draw(t, "zone"))
	})
}

func drawUniform(t *rapid.T, label string, n int64) int64 {
	const size int64 = 1 << 62
	for {
		var v int64
		for _, bit := range rapid.SliceOfN(rapid.Bool(), 62, 62).Draw(t, label) {
			v <<= 1
			if bit {
				v++
			}
		}
		if v < size-size%n {
			return v % n
		}
	}
}
