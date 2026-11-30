// Intl.Segmenter follows the runtime ICU Unicode version. The backend uses
// domain.GraphemeCount (github.com/clipperhouse/uax29/v2, Unicode 17.0.0 data
// with the GB9c Indic conjunct rule).
// ICU versions using rules before Unicode 15.1 count conjuncts such as
// U+0915 U+094D U+0937 as two clusters. The stricter browser limit is
// acceptable because that difference only causes rejections in the browser.
const segmenter = new Intl.Segmenter(undefined, { granularity: "grapheme" });

export function graphemeCount(s: string): number {
  return Array.from(segmenter.segment(s)).length;
}
