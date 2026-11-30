// @vitest-environment happy-dom

import type { TypedDocumentNode } from "@apollo/client";
import type { MockLink } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { GraphQLError, parse } from "graphql";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useSheetEditTarget } from "./use-sheet-edit-target";

type TargetData = { node: { name: string } | null };
type TargetVariables = { id: string };
type TargetMock = MockLink.MockedResponse<TargetData, TargetVariables>;

const document: TypedDocumentNode<TargetData, TargetVariables> = parse(`
  query SheetTarget($id: ID!) {
    node(id: $id) {
      name
    }
  }
`);

const logScope = "[test/edit-sheet]";

function renderTarget(editId: string | null, mocks: TargetMock[]) {
  const renders: Array<TargetData["node"]> = [];
  const hook = renderHook(
    ({ editId }: { editId: string | null }) => {
      const editTarget = useSheetEditTarget({
        editId,
        document,
        fetchPolicy: "no-cache",
        select: (data) => data.node,
        logScope,
      });
      renders.push(editTarget.target);
      return editTarget;
    },
    {
      initialProps: { editId },
      wrapper: ({ children }: { children: ReactNode }) => (
        <MockedProvider mocks={mocks}>{children}</MockedProvider>
      ),
    },
  );
  return { ...hook, renders };
}

function mockTarget() {
  const matchVariables = vi.fn((_variables: TargetVariables) => true);
  const mock: TargetMock = {
    request: { query: document, variables: matchVariables },
    maxUsageCount: Number.POSITIVE_INFINITY,
    result: ({ id }) => ({ data: { node: { name: id } } }),
  };
  return { mock, matchVariables };
}

afterEach(() => vi.restoreAllMocks());

describe("useSheetEditTarget", () => {
  it("stays idle when the sheet is closed", () => {
    const { mock, matchVariables } = mockTarget();
    const { result } = renderTarget(null, [mock]);

    expect(matchVariables).not.toHaveBeenCalled();
    expect(result.current.target).toBeNull();
    expect(result.current.loading).toBe(false);
  });

  it("loads once when the sheet opens and returns the selected target", async () => {
    const { mock, matchVariables } = mockTarget();
    const { result, rerender } = renderTarget(null, [mock]);

    rerender({ editId: "A" });

    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.target).toEqual({ name: "A" }));
    expect(result.current.loading).toBe(false);
    expect(matchVariables.mock.calls).toEqual([[{ id: "A" }]]);
  });

  it("drops the previous target as soon as the sheet id changes", async () => {
    const { mock } = mockTarget();
    const { result, rerender, renders } = renderTarget("A", [mock]);
    await waitFor(() => expect(result.current.target).toEqual({ name: "A" }));

    const firstRenderForB = renders.length;
    rerender({ editId: "B" });

    expect(renders[firstRenderForB]).toBeNull();
    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.target).toEqual({ name: "B" }));
  });

  it("logs one warning with the error name and GraphQL codes on rejection", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const { result } = renderTarget("A", [
      {
        request: { query: document, variables: { id: "A" } },
        result: {
          errors: [new GraphQLError("Private message", { extensions: { code: "FORBIDDEN" } })],
        },
      },
    ]);

    await waitFor(() => expect(warn).toHaveBeenCalledTimes(1));
    expect(warn).toHaveBeenCalledWith(`${logScope} load edit target rejected`, {
      id: "A",
      name: "CombinedGraphQLErrors",
      codes: ["FORBIDDEN"],
    });
    expect(result.current.error).toBeDefined();
    expect(result.current.target).toBeNull();
  });

  it("reloads the current id and ignores reloads after the sheet closes", async () => {
    const { mock, matchVariables } = mockTarget();
    const { result, rerender } = renderTarget("A", [mock]);
    await waitFor(() => expect(result.current.target).toEqual({ name: "A" }));

    act(() => result.current.reload());
    expect(result.current.loading).toBe(true);
    await waitFor(() => expect(result.current.loading).toBe(false));

    rerender({ editId: null });
    act(() => result.current.reload());

    expect(matchVariables.mock.calls).toEqual([[{ id: "A" }], [{ id: "A" }]]);
    expect(result.current.target).toBeNull();
    expect(result.current.loading).toBe(false);
  });
});
