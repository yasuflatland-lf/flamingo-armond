// @vitest-environment happy-dom

import { act, renderHook } from "@testing-library/react";
import fc from "fast-check";
import { expect, it, vi } from "vitest";
import { IntlWrapper } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
import { useCreateCardgroupForm } from "./use-create-cardgroup-form";

const { create } = vi.hoisted(() => ({ create: vi.fn() }));

vi.mock("./use-create-cardgroup", () => ({
  useCreateCardgroup: () => ({ create, loading: false }),
}));

const outcome = fc.oneof(
  fc.constant({ status: "success", cardgroupId: "cg-1" } as const),
  fc.record({
    status: fc.constant("validation"),
    field: fc.constant("name"),
    message: fc.string(),
  }),
  fc.record({ status: fc.constant("auth"), kind: fc.constantFrom("unauthenticated", "forbidden") }),
  fc.record({ status: fc.constant("limit_reached"), limit: fc.nat(100), current: fc.nat(100) }),
  fc.constant({ status: "unexpected" } as const),
  fc.constant({ status: "rejected" } as const),
);
const outcomes = fc.array(outcome, { minLength: 1, maxLength: 6 });

function errorSlots(form: ReturnType<typeof useCreateCardgroupForm>) {
  const { validationError, authError, limitError, unexpectedError } = form;
  return { validationError, authError, limitError, unexpectedError };
}

it("sets exactly the error slot of the latest submit outcome, and reset clears all four (property)", async () => {
  await fc.assert(
    fc.asyncProperty(outcomes, async (sequence) => {
      create.mockReset();
      const { result, unmount } = renderHook(() => useCreateCardgroupForm(), {
        wrapper: IntlWrapper,
      });
      try {
        for (const latest of sequence) {
          create.mockResolvedValueOnce(latest);
          await act(async () => {
            expect(await result.current.submit({ name: "n" })).toBe(latest);
          });

          expect(errorSlots(result.current)).toEqual({
            validationError:
              latest.status === "validation"
                ? { field: latest.field, message: enMessages.Validation.rejected }
                : null,
            authError: latest.status === "auth" ? latest.kind : null,
            limitError:
              latest.status === "limit_reached"
                ? { limit: latest.limit, current: latest.current }
                : null,
            unexpectedError:
              latest.status === "unexpected" || latest.status === "rejected" ? latest.status : null,
          });
        }

        act(() => result.current.reset());
        expect(errorSlots(result.current)).toEqual({
          validationError: null,
          authError: null,
          limitError: null,
          unexpectedError: null,
        });
      } finally {
        unmount();
      }
    }),
  );
});
