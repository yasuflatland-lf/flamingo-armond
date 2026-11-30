// @vitest-environment happy-dom
import type { MockedResponse } from "@apollo/client/testing";
import { MockedProvider } from "@apollo/client/testing/react";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DeleteCardgroupDocument, UpdateCardgroupDocument } from "@/generated/graphql";
import { UndoDeleteProvider } from "@/lib/undo-delete";
import { renderWithIntl } from "@/test/render-with-intl";
import { CardgroupHeader } from "./cardgroup-header";

const mockPush = vi.fn();
const mockRefresh = vi.fn();

vi.mock("next/navigation", () => ({
  usePathname: () => "/cardgroups/cg-1/edit",
  useRouter: () => ({ push: mockPush, refresh: mockRefresh }),
}));

const CARDGROUP = { id: "cg-1", name: "Spanish Vocab" };

function makeUpdateMock(
  variables: { id: string; input: { name: string } },
  result: MockedResponse["result"],
  delay?: MockedResponse["delay"],
): MockedResponse {
  return { request: { query: UpdateCardgroupDocument, variables }, result, delay };
}

function renderHeader(mocks: MockedResponse[] = [], totalCount = 5) {
  renderWithIntl(
    <MockedProvider mocks={mocks}>
      <UndoDeleteProvider>
        <CardgroupHeader cardgroup={CARDGROUP} totalCount={totalCount} />
      </UndoDeleteProvider>
    </MockedProvider>,
  );
}

async function openDeleteDialog(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: /cardgroup options/i }));
  await waitFor(() =>
    expect(screen.getByRole("menuitem", { name: /delete cardgroup/i })).toBeInTheDocument(),
  );
  await user.click(screen.getByRole("menuitem", { name: /delete cardgroup/i }));
  await waitFor(() => expect(screen.getByRole("alertdialog")).toBeInTheDocument());
}

describe("<CardgroupHeader>", () => {
  beforeEach(() => {
    mockPush.mockClear();
    mockRefresh.mockClear();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("renders the cardgroup name as h1", () => {
    renderHeader();
    expect(screen.getByRole("heading", { level: 1, name: /spanish vocab/i })).toBeInTheDocument();
  });

  it("renders the totalCount as muted metadata text in the app-bar row", () => {
    renderHeader([], 42);
    expect(screen.getByText("42 cards")).toBeInTheDocument();
  });

  it("renders the kebab trigger button", () => {
    renderHeader();
    expect(screen.getByRole("button", { name: /cardgroup options/i })).toBeInTheDocument();
  });

  it("does not render an inline title-row rename button (rename moved into the overflow menu)", () => {
    renderHeader();
    expect(screen.queryByRole("button", { name: /^rename$/i })).toBeNull();
  });

  it("kebab menu hosts Rename as the first item, plus Delete", async () => {
    const user = userEvent.setup();
    renderHeader();

    await user.click(screen.getByRole("button", { name: /cardgroup options/i }));

    await waitFor(() => {
      expect(screen.getByRole("menuitem", { name: /^rename$/i })).toBeInTheDocument();
    });
    expect(screen.getAllByRole("menuitem")[0]).toHaveTextContent(/rename/i);
    expect(screen.getByRole("menuitem", { name: /delete cardgroup/i })).toBeInTheDocument();
  });

  it("selecting Rename from the overflow menu opens the Rename cardgroup FormSheet", async () => {
    const user = userEvent.setup();
    renderHeader();

    await user.click(screen.getByRole("button", { name: /cardgroup options/i }));
    await user.click(await screen.findByRole("menuitem", { name: /^rename$/i }));

    await waitFor(() => {
      expect(screen.getByRole("heading", { name: /rename cardgroup/i })).toBeInTheDocument();
    });
  });

  it("does not dismiss the rename FormSheet while save is submitting", async () => {
    const user = userEvent.setup();
    renderHeader([
      makeUpdateMock(
        { id: "cg-1", input: { name: "Spanish Vocab" } },
        {
          data: {
            updateCardgroup: {
              __typename: "UpdateCardgroupSuccess" as const,
              cardgroup: {
                __typename: "Cardgroup" as const,
                id: "cg-1",
                name: "Spanish Vocab",
                updatedAt: "2024-06-15T10:00:00.000Z",
              },
            },
          },
        },
        Infinity,
      ),
    ]);

    await user.click(screen.getByRole("button", { name: /cardgroup options/i }));
    await user.click(await screen.findByRole("menuitem", { name: /^rename$/i }));
    await user.click(await screen.findByRole("button", { name: /^save$/i }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: /saving/i })).toBeInTheDocument();
    });
    await user.keyboard("{Escape}");

    expect(screen.getByRole("heading", { name: /rename cardgroup/i })).toBeInTheDocument();
  });

  it("clicking Delete cardgroup opens the AlertDialog", async () => {
    const user = userEvent.setup();
    renderHeader();

    await openDeleteDialog(user);

    expect(
      screen.getByRole("heading", { level: 2, name: /^delete cardgroup$/i }),
    ).toBeInTheDocument();
  });

  it("cancel closes the delete dialog without firing mutation", async () => {
    const user = userEvent.setup();
    const deleteCalled = vi.fn();
    const mocks: MockedResponse[] = [
      {
        request: { query: DeleteCardgroupDocument, variables: { id: "cg-1" } },
        result: () => {
          deleteCalled();
          return { data: { deleteCardgroup: true } };
        },
      },
    ];
    renderHeader(mocks);

    await openDeleteDialog(user);

    await user.click(screen.getByRole("button", { name: /^cancel$/i }));

    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    });
    expect(deleteCalled).not.toHaveBeenCalled();
  });

  it("confirm navigates immediately and sends the delete after five seconds", async () => {
    const user = userEvent.setup();
    const deleteRequested = vi.fn((variables: { id: string }) => variables.id === CARDGROUP.id);
    renderHeader([
      {
        request: { query: DeleteCardgroupDocument, variables: deleteRequested },
        delay: 0,
        result: { data: { deleteCardgroup: true } },
      },
    ]);
    await openDeleteDialog(user);

    vi.useFakeTimers();
    fireEvent.click(
      within(screen.getByRole("alertdialog")).getByRole("button", { name: /^delete$/i }),
    );

    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(mockPush).toHaveBeenCalledWith("/cardgroups");
    expect(mockRefresh).not.toHaveBeenCalled();
    expect(deleteRequested).not.toHaveBeenCalled();

    await act(() => vi.advanceTimersByTimeAsync(4999));
    expect(deleteRequested).not.toHaveBeenCalled();
    await act(() => vi.advanceTimersByTimeAsync(1));
    expect(deleteRequested).toHaveBeenCalledOnce();
  });

  it("renders an inline back link to /cardgroups and count meta, no status", () => {
    renderHeader([], 12);
    expect(screen.getByRole("link", { name: /back to cardgroups/i })).toHaveAttribute(
      "href",
      "/cardgroups",
    );
    expect(screen.getByText("12 cards")).toBeInTheDocument();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("overflow contains only Rename and Delete (no import/merge)", async () => {
    const user = userEvent.setup();
    renderHeader();
    await user.click(screen.getByRole("button", { name: /cardgroup options/i }));
    expect(screen.getByTestId("cardgroup-rename-menuitem")).toBeInTheDocument();
    expect(screen.queryByTestId("cardgroup-import-menuitem")).not.toBeInTheDocument();
    expect(screen.queryByTestId("cardgroup-merge-menuitem-mobile")).not.toBeInTheDocument();
  });
});
