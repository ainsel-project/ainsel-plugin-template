/** @vitest-environment jsdom */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { HelloAgentPanel } from "./HelloAgentPanel";
import { CONSOLE_LAYOUT, get } from "./testing/sdk";
import type { HelloResponse } from "./api";

// The panel reaches the backend through the SDK context's api client, like the
// page does; each test decides whether that call answers — with or without the
// last invocation the hub was able to report — is refused, or fails at all.
//
// The slot hands the panel the agent's id (`metadata.name`), not its display name
// (docs/ui.md §Slot props), so every fixture here is shaped like one: the value is
// a key the backend replays to the hub, and a panel must not render it as a label.
function answers(body: HelloResponse) {
  get.mockResolvedValue(body);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

beforeEach(() => {
  get.mockReset();
  // Same rule as the page: the panel goes through the console's client, never a
  // fetch of its own.
  vi.stubGlobal(
    "fetch",
    vi.fn(() => {
      throw new Error("the panel must call the SDK api client, not fetch");
    }),
  );
});

describe("HelloAgentPanel", () => {
  it("greets the agent the slot names by id, through the api client", async () => {
    answers({ message: "Hello, a-5950e4c3!", version: "0.1.0" });

    render(<HelloAgentPanel agentName="a-5950e4c3" />);

    expect(await screen.findByText("Hello, a-5950e4c3!")).toBeDefined();
    // The agent id reaches the API as the `agent` query parameter — the value the
    // hub filters invocations by — on the path the console's client already mounts
    // at this plugin's api.
    expect(get).toHaveBeenCalledWith("/hello", { query: { agent: "a-5950e4c3" } });
    // Without an invocation to report, the panel says nothing about one.
    expect(screen.queryByText(/Last run/)).toBeNull();
  });

  it("titles the panel with the plugin's own label, not the agent id", async () => {
    // An id is what you look an agent up with, not what you call it: a heading of
    // `a-5950e4c3` is the slot contract leaking into the UI. A plugin that wants
    // the display name fetches the agent by id with `hub`.
    answers({ message: "Hello, a-5950e4c3!", version: "0.1.0" });

    render(<HelloAgentPanel agentName="a-5950e4c3" />);
    await screen.findByText("Hello, a-5950e4c3!");

    expect(screen.getByRole("heading").textContent).toBe("Hello");
  });

  it("shows the last run through the primitives", async () => {
    answers({
      message: "Hello, a-5950e4c3!",
      version: "0.1.0",
      lastInvocation: {
        id: "inv-1",
        agentName: "a-5950e4c3",
        status: "succeeded",
        startTime: "2026-10-23T09:00:00Z",
      },
    });

    render(<HelloAgentPanel agentName="a-5950e4c3" />);

    // The hub's own words: the status and the start time are shown as they come
    // back, because what the statuses are is the hub's to define. The sentence
    // is broken up by the Tag element, so no single element's own text nodes
    // spell it out — the matcher reads the element's whole textContent instead.
    const lastRun = await screen.findByText(
      (_content, element) =>
        element?.textContent === "Last run: succeeded at 2026-10-23T09:00:00Z",
    );
    expect(screen.getByTestId("panel")).toBeDefined();
    expect(lastRun.closest('[data-testid="panel"]')).not.toBeNull();
    // The status is the one thing worth reading at a glance, so it is a Tag.
    const status = screen.getByTestId("tag");
    expect(status.textContent).toBe("succeeded");
    expect(lastRun.contains(status)).toBe(true);
  });

  it("says the caller is not signed in when the api answers 401", async () => {
    // Same answer as the page: the hub forwarded no credential, so there is no
    // caller here to greet and no invocation to name.
    get.mockRejectedValue(Object.assign(new Error("missing credential"), { status: 401 }));

    render(<HelloAgentPanel agentName="a-5950e4c3" />);

    // `role="alert"` is what the real Notice sets for the err variant, so this
    // asserts the attribute the console's primitive actually carries.
    const notice = await screen.findByTestId("notice");
    expect(notice.textContent).toMatch(/not signed in/i);
    expect(notice.getAttribute("role")).toBe("alert");
  });

  it("reports when the backend cannot be reached", async () => {
    get.mockRejectedValue(new Error("network down"));

    render(<HelloAgentPanel agentName="a-5950e4c3" />);

    expect(await screen.findByText("Could not reach hello-world")).toBeDefined();
  });

  it("lays its content out with the console's layout classes", async () => {
    // Same reason as the page: with no plugin stylesheet the layout classes are
    // the layout, and losing them is invisible to every other assertion here.
    answers({
      message: "Hello, a-5950e4c3!",
      version: "0.1.0",
      lastInvocation: {
        id: "inv-1",
        agentName: "a-5950e4c3",
        status: "succeeded",
        startTime: "2026-10-23T09:00:00Z",
      },
    });

    const { container } = render(<HelloAgentPanel agentName="a-5950e4c3" />);
    await screen.findByText("Hello, a-5950e4c3!");

    const content = container.querySelector('[data-testid="panel"] > .stack');
    expect(content).not.toBeNull();
    expect(content!.classList.contains("gap-sm")).toBe(true);
  });

  it("emits only prefixed classes or console layout classes", async () => {
    // The panel is mounted inside the console's agent page, among the console's
    // own classes: an unprefixed one would collide with them. The console's own
    // layout classes are the sanctioned exception, documented in docs/ui.md
    // §CSS and mirrored in CONSOLE_LAYOUT in ui/src/testing/sdk.tsx.
    answers({
      message: "Hello, a-5950e4c3!",
      version: "0.1.0",
      lastInvocation: {
        id: "inv-1",
        agentName: "a-5950e4c3",
        status: "succeeded",
        startTime: "2026-10-23T09:00:00Z",
      },
    });

    const { container } = render(<HelloAgentPanel agentName="a-5950e4c3" />);
    await screen.findByText("Hello, a-5950e4c3!");

    const emitted = emittedClasses(container);
    expect(emitted.length).toBeGreaterThan(0);
    for (const cls of emitted) {
      expect(cls.startsWith("hello-world-") || CONSOLE_LAYOUT.has(cls)).toBe(true);
    }
  });

  it("emits only prefixed or console layout classes on the 401 notice too", async () => {
    // The 401 branch is where the panel's notice class lives: on a wrapper the
    // panel owns, because the real Notice takes no className of its own.
    get.mockRejectedValue(Object.assign(new Error("missing credential"), { status: 401 }));

    const { container } = render(<HelloAgentPanel agentName="a-5950e4c3" />);
    await screen.findByTestId("notice");

    const emitted = emittedClasses(container);
    expect(emitted.length).toBeGreaterThan(0);
    for (const cls of emitted) {
      expect(cls.startsWith("hello-world-") || CONSOLE_LAYOUT.has(cls)).toBe(true);
    }
  });
});

// emittedClasses are the class tokens on the elements the panel rendered. The
// mock primitives add none of their own, so these are exactly the panel's.
function emittedClasses(container: HTMLElement): string[] {
  return [...container.querySelectorAll("[class]")].flatMap((element) =>
    [...element.classList],
  );
}
