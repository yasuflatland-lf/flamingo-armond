// @vitest-environment happy-dom
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { IntlWrapper } from "@/test/render-with-intl";
import enMessages from "../../../messages/en.json";
import type { CardMutationOutcome } from "./card-mutation-outcomes";
import { useDuplicateOverwrite } from "./use-duplicate-overwrite";

const duplicate = {
  existingCardId: "card-1",
  existingBack: "Old answer",
  attemptedFront: "Hello",
  attemptedBack: "New answer",
};

const backError = {
  message: "Back is too long",
  extensions: { code: "BAD_USER_INPUT", field: "back" },
};
const bannerError = { message: "Server error", extensions: { code: "INTERNAL" } };
const frontError = {
  message: "Front is invalid",
  extensions: { code: "BAD_USER_INPUT", field: "front" },
};
const fallback = "Could not overwrite";

function setup(outcome: CardMutationOutcome) {
  const overwriteBack = vi.fn(async () => outcome);
  const onOverwritten = vi.fn();
  const hook = renderHook(
    () => useDuplicateOverwrite({ overwriteBack, onOverwritten, overwriteFailedMessage: fallback }),
    { wrapper: IntlWrapper },
  );
  act(() => hook.result.current.offer(duplicate));
  return { ...hook, overwriteBack, onOverwritten };
}

describe("useDuplicateOverwrite", () => {
  it("overwrites the offered card's back and clears the offer on success", async () => {
    const { result, overwriteBack, onOverwritten } = setup({ status: "success" });

    await act(() => result.current.confirm());

    expect(overwriteBack).toHaveBeenCalledExactlyOnceWith("card-1", "New answer");
    expect(result.current).toMatchObject({
      duplicate: null,
      overwriting: false,
      overwriteError: null,
    });
    expect(onOverwritten).toHaveBeenCalledOnce();
  });

  it.each<{ outcome: CardMutationOutcome; message: string }>([
    {
      outcome: { status: "validation", field: "back", message: "Invalid back" },
      message: fallback,
    },
    {
      outcome: {
        status: "rejected",
        error: new CombinedGraphQLErrors({ errors: [bannerError, backError] }),
      },
      message: enMessages.Validation.rejected,
    },
    {
      outcome: { status: "rejected", error: new CombinedGraphQLErrors({ errors: [bannerError] }) },
      message: enMessages.Errors.internal,
    },
    {
      outcome: { status: "rejected", error: new CombinedGraphQLErrors({ errors: [frontError] }) },
      message: fallback,
    },
    { outcome: { status: "unexpected" }, message: fallback },
  ])(
    "preserves the offer and displays $message after $outcome.status",
    async ({ outcome, message }) => {
      const { result, onOverwritten } = setup(outcome);

      await act(() => result.current.confirm());

      expect(result.current).toMatchObject({
        duplicate,
        overwriteError: message,
        overwriting: false,
      });
      expect(result.current.overwriteError).not.toBe("Invalid back");
      expect(result.current.overwriteError).not.toBe(backError.message);
      expect(onOverwritten).not.toHaveBeenCalled();
    },
  );

  it("clears the offer and any error on cancel", async () => {
    const { result, overwriteBack, onOverwritten } = setup({ status: "unexpected" });
    await act(() => result.current.confirm());

    act(() => result.current.cancel());
    await act(() => result.current.confirm());

    expect(result.current).toMatchObject({ duplicate: null, overwriteError: null });
    expect(overwriteBack).toHaveBeenCalledOnce();
    expect(onOverwritten).not.toHaveBeenCalled();
  });

  it("keeps the offer and ignores repeated confirmation and cancellation while pending", async () => {
    let resolve!: (outcome: CardMutationOutcome) => void;
    const promise = new Promise<CardMutationOutcome>((finish) => {
      resolve = finish;
    });
    const overwriteBack = vi.fn(() => promise);
    const { result } = renderHook(
      () =>
        useDuplicateOverwrite({
          overwriteBack,
          onOverwritten: vi.fn(),
          overwriteFailedMessage: fallback,
        }),
      { wrapper: IntlWrapper },
    );
    act(() => result.current.offer(duplicate));

    act(() => {
      void result.current.confirm();
      void result.current.confirm();
    });
    act(() => result.current.cancel());

    expect(result.current).toMatchObject({ duplicate, overwriting: true });
    expect(overwriteBack).toHaveBeenCalledOnce();

    await act(() => resolve({ status: "success" }));
    expect(result.current).toMatchObject({ duplicate: null, overwriting: false });
  });
});
