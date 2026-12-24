// @vitest-environment happy-dom
import { MockedProvider } from "@apollo/client/testing/react";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { toast } from "sonner";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LIST_PAGE_SIZE } from "@/lib/pagination/page-size";
import { renderWithIntl } from "@/test/render-with-intl";
import {
  type ApolloMockLeakSpyResult,
  installApolloMockLeakSpy,
} from "../../../../__tests__/utils/mock-apollo-paginated";
import enMessages from "../../../../messages/en.json";
import { AdminMastersClient } from "./admin-masters-client";
import { AdminCreateMasterMutation, AdminMastersQuery } from "./queries";

const M = enMessages.AdminMasters;

vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const push = vi.fn();
vi.mock("next/navigation", async (orig) => ({
  ...(await orig<typeof import("next/navigation")>()),
  useRouter: () => ({ push, refresh: vi.fn() }),
}));

let sheetState: { mode: "closed" } | { mode: "new" } | { mode: "edit"; id: string } = {
  mode: "closed",
};
const sheetClose = vi.fn();
const sheetOpen = vi.fn();
vi.mock("@/lib/url/use-sheet-search-param", () => ({
  useSheetSearchParam: () => ({ state: sheetState, open: sheetOpen, close: sheetClose }),
}));
beforeEach(() => {
  sheetState = { mode: "closed" };
  sheetOpen.mockClear();
  sheetClose.mockClear();
  push.mockClear();
});

class FakeIO {
  root = null;
  rootMargin = "";
  thresholds = [];
  observe() {}
  disconnect() {}
  unobserve() {}
  takeRecords() {
    return [];
  }
}

beforeEach(() => {
  vi.stubGlobal("IntersectionObserver", FakeIO as unknown as typeof IntersectionObserver);
});

// Cursors must differ from node IDs to expose lookups that confuse the two.
function encodeCursor(id: string): string {
  return `v1:${btoa(id)}`;
}

function node(id: string, over: Record<string, unknown> = {}) {
  return {
    __typename: "MasterCardgroup" as const,
    id,
    name: `Deck ${id}`,
    description: null,
    version: 1,
    status: "DRAFT" as const,
    isDefaultStarter: false,
    sortOrder: 0,
    cardCount: 5,
    ...over,
  };
}

function connection(
  ids: string[],
  hasNextPage = false,
  overrides: Record<string, Record<string, unknown>> = {},
) {
  const first = ids[0];
  const last = ids[ids.length - 1];
  return {
    __typename: "MasterCatalogConnection" as const,
    edges: ids.map((id) => ({
      __typename: "MasterCatalogEdge" as const,
      cursor: encodeCursor(id),
      node: node(id, overrides[id] ?? {}),
    })),
    pageInfo: {
      __typename: "PageInfo" as const,
      hasNextPage,
      hasPreviousPage: false,
      startCursor: first ? encodeCursor(first) : null,
      endCursor: last ? encodeCursor(last) : null,
    },
    totalCount: ids.length,
  };
}

const BASE_VARS = {
  first: LIST_PAGE_SIZE,
  search: null,
};

function listMock(ids: string[], overrides: Record<string, Record<string, unknown>> = {}) {
  return {
    request: { query: AdminMastersQuery, variables: BASE_VARS },
    result: { data: { adminMasters: connection(ids, false, overrides) } },
  };
}

let leak: ApolloMockLeakSpyResult;
beforeEach(() => {
  leak = installApolloMockLeakSpy({ operationNames: ["AdminMasters"] });
});
afterEach(() => {
  leak.assertNoLeaks();
  leak.teardown();
});

describe("AdminMastersClient", () => {
  it("renders the FORBIDDEN banner without a Retry", async () => {
    const { CombinedGraphQLErrors } = await import("@apollo/client/errors");
    const forbidden = new CombinedGraphQLErrors({
      data: null,
      errors: [{ message: "forbidden", extensions: { code: "FORBIDDEN" } }],
    });
    renderWithIntl(
      <MockedProvider
        mocks={[{ request: { query: AdminMastersQuery, variables: BASE_VARS }, error: forbidden }]}
      >
        <AdminMastersClient />
      </MockedProvider>,
    );
    expect(await screen.findByTestId("admin-masters-query-error")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Retry" })).not.toBeInTheDocument();
  });

  it("shows the rejected copy for a master name rejected during creation", async () => {
    sheetState = { mode: "new" };
    const user = userEvent.setup();
    const input = { name: "Taken", description: null, isDefaultStarter: false, sortOrder: null };
    const createMock = {
      request: { query: AdminCreateMasterMutation, variables: { input } },
      result: {
        data: {
          adminCreateMasterCardgroup: {
            __typename: "InputValidationError" as const,
            field: "name",
            message: "name is taken",
          },
        },
      },
    };
    renderWithIntl(
      <MockedProvider mocks={[listMock(["m-1"]), createMock]}>
        <AdminMastersClient />
      </MockedProvider>,
    );
    await user.type(await screen.findByTestId("master-field-name"), input.name);
    await user.click(screen.getByTestId("master-form-submit"));
    expect(await screen.findByText(enMessages.Validation.rejected)).toBeInTheDocument();
    expect(screen.queryByText("name is taken")).not.toBeInTheDocument();
    expect(push).not.toHaveBeenCalled();
  });

  it("navigates to the edit route after a successful create", async () => {
    sheetState = { mode: "new" };
    const user = userEvent.setup();
    const createInput = {
      name: "Brand New",
      description: null,
      isDefaultStarter: false,
      sortOrder: null,
    };
    const createMock = {
      request: { query: AdminCreateMasterMutation, variables: { input: createInput } },
      result: {
        data: {
          adminCreateMasterCardgroup: {
            __typename: "CreateMasterCardgroupSuccess" as const,
            master: {
              __typename: "MasterCardgroup" as const,
              id: "m-created-1",
              name: "Brand New",
              description: null,
              version: 1,
              status: "DRAFT" as const,
              isDefaultStarter: false,
              sortOrder: 0,
              cardCount: 0,
            },
          },
        },
      },
    };
    renderWithIntl(
      <MockedProvider mocks={[listMock(["m-1"]), createMock]}>
        <AdminMastersClient />
      </MockedProvider>,
    );
    const nameField = await screen.findByTestId("master-field-name");
    await user.type(nameField, "Brand New");
    await user.click(screen.getByTestId("master-form-submit"));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/admin/masters/m-created-1/edit"));
    expect(toast.success).toHaveBeenCalledWith(M.createSuccess);
  });
});
