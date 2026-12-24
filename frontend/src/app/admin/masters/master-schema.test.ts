import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { fieldIssue } from "@/schemas/field-issue";
import { CARDGROUP_NAME_MAX, DESCRIPTION_MAX } from "@/schemas/limits";
import { assertBoundedTextLaw, assertTextRejectionLaw, GO_SPACES } from "@/test/text-arbitraries";
import { masterDescriptionSchema, masterNameSchema, masterSortOrderSchema } from "./master-schema";

const INT32_MIN = -(2n ** 31n);
const INT32_MAX = 2n ** 31n - 1n;

describe("masterNameSchema", () => {
  it(`accepts 1..${CARDGROUP_NAME_MAX} graphemes after Go TrimSpace and outputs the trimmed name (property)`, () => {
    assertBoundedTextLaw(
      (name) => masterNameSchema.safeParse(name),
      (d: string) => d,
      {
        max: CARDGROUP_NAME_MAX,
        required: true,
      },
    );
  });

  it("rejects an invisible-only or unstorable name (property)", () => {
    assertTextRejectionLaw((name) => masterNameSchema.safeParse(name), {
      required: fieldIssue("required"),
      unstorable: fieldIssue("unsavable"),
    });
  });
});

describe("masterDescriptionSchema", () => {
  it(`accepts 0..${DESCRIPTION_MAX} graphemes after Go TrimSpace and outputs the trimmed text (property)`, () => {
    assertBoundedTextLaw(
      (description) => masterDescriptionSchema.safeParse(description),
      (d: string) => d,
      {
        max: DESCRIPTION_MAX,
      },
    );
  });

  it("rejects an unstorable description (property)", () => {
    assertTextRejectionLaw((description) => masterDescriptionSchema.safeParse(description), {
      unstorable: fieldIssue("unsavable"),
    });
  });

  it("preserves an invisible description", () => {
    expect(masterDescriptionSchema.parse("\u200B")).toBe("\u200B");
  });

  it("counts description graphemes after Go trim", () => {
    const trailingNel = `${"a".repeat(DESCRIPTION_MAX)}\u0085`;
    const trailingBom = `${"a".repeat(DESCRIPTION_MAX)}\uFEFF`;
    expect(masterDescriptionSchema.safeParse(trailingNel).success).toBe(true);
    expect(masterDescriptionSchema.safeParse(trailingBom).success).toBe(false);
  });
});

describe("masterSortOrderSchema", () => {
  it("accepts an optionally padded base-10 integer iff it fits int32 (property)", () => {
    const pad = fc.string({ unit: fc.constantFrom(...GO_SPACES), maxLength: 2 });
    const n = fc.oneof(
      fc.bigInt({ min: INT32_MIN - 2n, max: INT32_MIN + 2n }),
      fc.bigInt({ min: INT32_MAX - 2n, max: INT32_MAX + 2n }),
      fc.bigInt({ min: -(2n ** 40n), max: 2n ** 40n }),
    );
    fc.assert(
      fc.property(pad, n, pad, (lead, value, trail) => {
        const ok = masterSortOrderSchema.safeParse(lead + value.toString() + trail).success;
        return ok === (value >= INT32_MIN && value <= INT32_MAX);
      }),
    );
  });

  it("accepts an empty or Go-whitespace-only value (property)", () => {
    fc.assert(
      fc.property(
        fc.string({ unit: fc.constantFrom(...GO_SPACES), maxLength: 3 }),
        (s) => masterSortOrderSchema.safeParse(s).success,
      ),
    );
  });

  it("rejects a decimal sortOrder", () => {
    const result = masterSortOrderSchema.safeParse("1.5");
    expect(result.error?.issues[0]?.message).toBe(
      fieldIssue("sortOrderRange", { min: Number(INT32_MIN), max: Number(INT32_MAX) }),
    );
  });

  it("rejects a non-numeric sortOrder", () => {
    expect(masterSortOrderSchema.safeParse("abc").success).toBe(false);
  });

  it("rejects exponent, hex and signed-plus notations", () => {
    for (const s of ["1e151", "1e0151", "0x10", "+5"]) {
      expect(masterSortOrderSchema.safeParse(s).success, s).toBe(false);
    }
  });
});
