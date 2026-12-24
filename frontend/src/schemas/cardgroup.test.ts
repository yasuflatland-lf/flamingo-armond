import { describe, it } from "vitest";
import { assertBoundedTextLaw, assertTextRejectionLaw } from "@/test/text-arbitraries";
import { cardgroupSchema } from "./cardgroup";
import { fieldIssue } from "./field-issue";
import { CARDGROUP_NAME_MAX } from "./limits";

describe("cardgroupSchema", () => {
  it(`accepts 1..${CARDGROUP_NAME_MAX} graphemes after Go TrimSpace and outputs the trimmed name (property)`, () => {
    assertBoundedTextLaw(
      (name) => cardgroupSchema.safeParse({ name }),
      (d: { name: string }) => d.name,
      {
        max: CARDGROUP_NAME_MAX,
        required: true,
      },
    );
  });

  it("rejects an invisible-only or unstorable name (property)", () => {
    assertTextRejectionLaw((name) => cardgroupSchema.safeParse({ name }), {
      required: fieldIssue("required"),
      unstorable: fieldIssue("unsavable"),
    });
  });
});
