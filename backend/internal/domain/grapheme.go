package domain

import "github.com/clipperhouse/uax29/v2/graphemes"

// GraphemeCount returns the number of extended grapheme clusters in s under
// UAX #29 as implemented by github.com/clipperhouse/uax29/v2/graphemes
// (Unicode 17.0.0 data, including the Unicode 15.1 GB9c Indic conjunct rule).
// Every length-capped text value object counts through this function so the
// backend has one grapheme rule. Invalid UTF-8 bytes count one cluster each.
//
// The frontend uses Intl.Segmenter, which follows the runtime ICU Unicode
// version. ICU versions using rules before Unicode 15.1 count conjuncts such
// as U+0915 U+094D U+0937 as two clusters. This stricter browser limit is
// acceptable because that difference only causes rejections in the browser.
func GraphemeCount(s string) int {
	count := 0
	iter := graphemes.FromString(s)
	for iter.Next() {
		count++
	}
	return count
}
