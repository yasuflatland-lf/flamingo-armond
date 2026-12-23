import { ApolloClient, ApolloLink, InMemoryCache, Observable } from "@apollo/client";
import { parse } from "graphql";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeDisplayNameRequiredLink } from "./display-name-required-link";

const query = parse("query Health { health }");

function execute(code: string, pathname = "/cardgroups") {
  const navigate = vi.fn();
  const result = { errors: [{ message: "Rejected", extensions: { code } }] };
  const terminal = new ApolloLink(
    () =>
      new Observable((subscriber) => {
        subscriber.next(result);
        subscriber.complete();
      }),
  );
  const link = ApolloLink.from([makeDisplayNameRequiredLink(navigate), terminal]);
  const client = new ApolloClient({ cache: new InMemoryCache(), link });
  vi.stubGlobal("window", { location: { pathname } });
  const next = vi.fn();
  ApolloLink.execute(link, { query }, { client }).subscribe({ next });
  return { navigate, next, result };
}

describe("makeDisplayNameRequiredLink", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("navigates to /onboarding once and forwards the DISPLAY_NAME_REQUIRED result", () => {
    const { navigate, next, result } = execute("DISPLAY_NAME_REQUIRED");
    expect(navigate).toHaveBeenCalledExactlyOnceWith("/onboarding");
    expect(next).toHaveBeenCalledExactlyOnceWith(result);
  });

  it("does not navigate on FORBIDDEN", () => {
    expect(execute("FORBIDDEN").navigate).not.toHaveBeenCalled();
  });

  it("does not navigate from /onboarding/start", () => {
    expect(execute("DISPLAY_NAME_REQUIRED", "/onboarding/start").navigate).not.toHaveBeenCalled();
  });
});
