// @vitest-environment happy-dom

import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, renderHook } from "@testing-library/react";
import { GraphQLError } from "graphql";
import { createElement } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { CreateCardgroupMutation } from "./queries";
import { useCreateCardgroup } from "./use-create-cardgroup";

const request = {
  query: CreateCardgroupMutation,
  variables: { input: { name: "My Group" } },
};

function payload(createCardgroup: unknown): MockedResponse {
  return { request, result: { data: { createCardgroup } } };
}

function authError(message: string, code: string): MockedResponse {
  return { request, result: { errors: [new GraphQLError(message, { extensions: { code } })] } };
}

afterEach(() => {
  vi.restoreAllMocks();
});

it.each([
  [
    "CreateCardgroupSuccess",
    "success",
    payload({
      __typename: "CreateCardgroupSuccess",
      cardgroup: {
        __typename: "Cardgroup",
        id: "cg-1",
        name: "My Group",
        updatedAt: "2026-04-30T00:00:00Z",
      },
    }),
    { cardgroupId: "cg-1" },
  ],
  [
    "InputValidationError",
    "validation",
    payload({ __typename: "InputValidationError", field: "name", message: "name already exists" }),
    { field: "name", message: "name already exists" },
  ],
  [
    "CardgroupLimitReachedError",
    "limit_reached",
    payload({
      __typename: "CardgroupLimitReachedError",
      message: "cardgroup limit reached",
      limit: 5,
      current: 5,
    }),
    { limit: 5, current: 5 },
  ],
  ["SomeFutureVariant", "unexpected", payload({ __typename: "SomeFutureVariant" }), {}],
  ["null payload", "unexpected", payload(null), {}],
  [
    "UNAUTHENTICATED",
    "auth",
    authError("Unauthenticated", "UNAUTHENTICATED"),
    { kind: "unauthenticated" },
  ],
  ["FORBIDDEN", "auth", authError("Forbidden", "FORBIDDEN"), { kind: "forbidden" }],
  ["network error", "rejected", { request, error: new Error("network down") }, {}],
] as const)("maps %s to the %s outcome", async (_, status, mock, fields) => {
  vi.spyOn(console, "warn").mockImplementation(() => {});
  const { result } = renderHook(() => useCreateCardgroup(), {
    wrapper: ({ children }) => createElement(MockedProvider, { mocks: [mock] }, children),
  });

  await act(async () => {
    expect(await result.current.create("My Group")).toEqual({ status, ...fields });
  });
});
