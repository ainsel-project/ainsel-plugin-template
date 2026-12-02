/** @vitest-environment jsdom */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { HelloPage } from "./HelloPage";
import { CONSOLE_LAYOUT, get } from "./testing/sdk";
import type { HelloResponse } from "./api";

// The page has no fetch of its own any more: it asks the SDK context for `api`,
// the client the console binds to /api/v1/plugins/<id>/api, and that call is
// mocked. Each test decides what it answers — a reply, a 401, or a failure.
function answers(body: HelloResponse) {
  get.mockResolvedValue(body);
}

// The console's client rejects with an error carrying the status it got. This is
// what a hub that forwarded no credential leaves the page with.
function rejectedWith401() {
  get.mockRejectedValue(Object.assign(new Error("missing credential"), { status: 401 }));
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

beforeEach(() => {
  get.mockReset();
  // A fetch left anywhere in the page would go past the console's api client —
  // with no credential of the caller's own — so it has to fail loudly here.
  vi.stubGlobal(
    "fetch",
    vi.fn(() => {
      throw new Error("the page must call the SDK api client, not fetch");
    }),
  );
});

describe("HelloPage", () => {
  it("asks its own api for GET /hello", async () => {
    answers({ message: "Hello from hello-world!", version: "0.1.0" });

    render(<HelloPage />);

    await screen.findByText("Hello from hello-world!");
    // The path is relative to the plugin's own mount: the console's client
    // prefixes it, so the template names no prefix of its own.
    expect(get).toHaveBeenCalledWith("/hello", undefined);
  });

  it("renders the greeting and the version inside the panel", async () => {
    answers({ message: "Hello from hello-world!", version: "0.1.0" });

    render(<HelloPage />);

    expect(await screen.findByText("Hello from hello-world!")).toBeDefined();
    expect(screen.getByText("hello-world 0.1.0")).toBeDefined();
    expect(insidePanel(screen.getByText("Hello from hello-world!"))).toBe(true);
  });

  it("shows the caller and their groups when the backend echoes them", async () => {
    answers({
      message: "Hello, dpinsel!",
      version: "0.1.0",
      caller: {
        username: "dpinsel",
        groups: [
          { id: "g-ops", name: "ops", role: "admin" },
          // A group the hub has no name for: the id is what the caller can read.
          { id: "g-unknown", name: "", role: "member" },
        ],
      },
    });

    render(<HelloPage />);

    expect(await screen.findByText(/Signed in as dpinsel/)).toBeDefined();
    expect(screen.getByText(/ops \(admin\)/)).toBeDefined();
    expect(screen.getByText(/g-unknown \(member\)/)).toBeDefined();
    expect(insidePanel(screen.getByText(/Signed in as dpinsel/))).toBe(true);
  });

  it("leaves the caller out when the backend had none", async () => {
    // Standalone, with no hub in front of the plugin there is no caller to show:
    // the greeting is the whole answer, and the page still renders it.
    answers({ message: "Hello from hello-world!", version: "0.1.0" });

    render(<HelloPage />);

    await screen.findByText("Hello from hello-world!");
    expect(screen.queryByText(/Signed in/)).toBeNull();
  });

  it("says the caller is not signed in when the api answers 401", async () => {
    // The hub forwarded no credential, so the backend answered 401 rather than
    // guess. The page must not fall back to a greeting that belongs to nobody.
    rejectedWith401();

    render(<HelloPage />);

    // `role="alert"` is what the real Notice sets for the err variant, so this
    // asserts the attribute the console's primitive actually carries.
    const notice = await screen.findByTestId("notice");
    expect(notice.textContent).toMatch(/not signed in/i);
    expect(notice.getAttribute("role")).toBe("alert");
  });

  it("reports when the backend cannot be reached", async () => {
    get.mockRejectedValue(new Error("network down"));

    render(<HelloPage />);

    expect(await screen.findByText("Could not reach hello-world")).toBeDefined();
  });

  it("lays its content out with the console's layout classes", async () => {
    // The page ships no stylesheet (plugins cannot), so the console's layout
    // classes are the layout: drop them and the content silently loses its
    // spacing on a real screen while every text assertion still passes.
    answers({ message: "Hello from hello-world!", version: "0.1.0" });

    const { container } = render(<HelloPage />);
    await screen.findByText("Hello from hello-world!");

    const content = container.querySelector('[data-testid="panel"] > .stack');
    expect(content).not.toBeNull();
    expect(content!.classList.contains("gap-sm")).toBe(true);
  });

  it("emits only prefixed classes or console layout classes", async () => {
    // The console mounts this markup inside its own DOM, where an unprefixed
    // `.card` or `.panel` belongs to somebody else. The console's own layout
    // classes are the sanctioned exception, documented in docs/ui.md §CSS and
    // mirrored in CONSOLE_LAYOUT in ui/src/testing/sdk.tsx.
    answers({ message: "Hello from hello-world!", version: "0.1.0", caller: { username: "dpinsel", groups: [] } });

    const { container } = render(<HelloPage />);
    await screen.findByText("Hello from hello-world!");

    const emitted = emittedClasses(container);
    expect(emitted.length).toBeGreaterThan(0);
    for (const cls of emitted) {
      expect(cls.startsWith("hello-world-") || CONSOLE_LAYOUT.has(cls)).toBe(true);
    }
  });

  it("emits only prefixed or console layout classes on the 401 notice too", async () => {
    // The 401 branch is where the page's notice class lives: on a wrapper the
    // page owns, because the real Notice takes no className of its own.
    rejectedWith401();

    const { container } = render(<HelloPage />);
    await screen.findByTestId("notice");

    const emitted = emittedClasses(container);
    expect(emitted.length).toBeGreaterThan(0);
    for (const cls of emitted) {
      expect(cls.startsWith("hello-world-") || CONSOLE_LAYOUT.has(cls)).toBe(true);
    }
  });
});

// insidePanel is whether the SDK's Panel wraps this element — the page renders
// its content through the console's primitive rather than in markup of its own.
function insidePanel(element: HTMLElement): boolean {
  return element.closest('[data-testid="panel"]') !== null;
}

// emittedClasses are the class tokens on the elements the page rendered. The
// mock primitives add none of their own, so these are exactly the page's.
function emittedClasses(container: HTMLElement): string[] {
  return [...container.querySelectorAll("[class]")].flatMap((element) =>
    [...element.classList],
  );
}
