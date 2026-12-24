// @vitest-environment happy-dom
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { renderHook } from "@testing-library/react";
import fc from "fast-check";
import { NextIntlClientProvider } from "next-intl";
import { describe, expect, it } from "vitest";
import enMessages from "../../../messages/en.json";
import jaMessages from "../../../messages/ja.json";
import { useBackendErrorText } from "./use-backend-error-text";

describe.each([
  ["en", enMessages],
  ["ja", jaMessages],
] as const)("useBackendErrorText (%s)", (locale, messages) => {
  const fallback = messages.Cards.addFailed;
  function setup() {
    return renderHook(useBackendErrorText, {
      wrapper: ({ children }) => (
        <NextIntlClientProvider locale={locale} messages={messages} timeZone="UTC">
          {children}
        </NextIntlClientProvider>
      ),
    }).result.current;
  }

  it("returns the Errors message of every kind except other in both locales", () => {
    const { textOf } = setup();
    for (const kind of [
      "network",
      "unauthenticated",
      "forbidden",
      "internal",
      "cancelled",
    ] as const) {
      expect(textOf(kind, fallback)).toBe(messages.Errors[kind]);
    }
  });

  it("returns Errors.notFound for notFound in both locales and ignores the fallback", () => {
    expect(setup().textOf("notFound", fallback)).toBe(messages.Errors.notFound);
  });

  it("returns the fallback for other", () => {
    expect(setup().textOf("other", fallback)).toBe(fallback);
  });

  it("omits banners for absent errors and known fields", () => {
    const { bannerOf } = setup();
    const err = new CombinedGraphQLErrors({
      errors: [{ message: "invalid", extensions: { code: "BAD_USER_INPUT", field: "front" } }],
    });
    expect(bannerOf(undefined, fallback)).toBeUndefined();
    expect(bannerOf(err, fallback, ["front"])).toBeUndefined();
    expect(bannerOf(err, fallback)).toBe(fallback);
  });

  it("bannerOf never returns the server message", () => {
    const { bannerOf } = setup();
    const codes = fc.constantFrom(
      "UNAUTHENTICATED",
      "FORBIDDEN",
      "INTERNAL",
      "CANCELLED",
      "BAD_USER_INPUT",
      undefined,
    );
    fc.assert(
      fc.property(fc.string(), codes, (message, code) => {
        const err = new CombinedGraphQLErrors({ errors: [{ message, extensions: { code } }] });
        expect([...Object.values(messages.Errors), fallback]).toContain(bannerOf(err, fallback));
        expect(bannerOf(new Error(message), fallback)).toBe(messages.Errors.network);
      }),
    );
  });
});
