// @vitest-environment happy-dom
import { act, fireEvent, render } from "@testing-library/react";
import { hydrateRoot, type Root } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { SidebarProvider, useSidebar } from "./sidebar";

type SidebarValue = ReturnType<typeof useSidebar>;

function Probe({ record }: { record: (value: SidebarValue) => void }) {
  record(useSidebar());
  return null;
}

function createSidebarProbe() {
  const recorded: SidebarValue[] = [];
  const element = (
    <SidebarProvider>
      <Probe record={(value) => recorded.push(value)} />
    </SidebarProvider>
  );
  return { element, recorded };
}

describe("<SidebarProvider>", () => {
  it("keeps the context value identical across hydration on a mobile viewport", async () => {
    const { element, recorded } = createSidebarProbe();
    const html = renderToString(element);
    const originalWidth = window.innerWidth;
    const container = document.createElement("div");
    let root: Root | undefined;

    try {
      window.innerWidth = 390;
      document.body.appendChild(container);
      container.innerHTML = html;
      recorded.length = 0;

      await act(async () => {
        root = hydrateRoot(container, element);
      });

      expect(new Set(recorded).size).toBe(1);
    } finally {
      await act(async () => {
        root?.unmount();
      });
      container.remove();
      window.innerWidth = originalWidth;
    }
  });

  it("toggles the rail state with the keyboard shortcut", () => {
    const { element, recorded } = createSidebarProbe();
    render(element);
    expect(recorded.at(-1)?.state).toBe("expanded");

    fireEvent.keyDown(window, { key: "b", metaKey: true });
    expect(recorded.at(-1)?.state).toBe("collapsed");

    fireEvent.keyDown(window, { key: "b", ctrlKey: true });
    expect(recorded.at(-1)?.state).toBe("expanded");
  });
});
