/** @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { HelloPage } from "./HelloPage";
import type { HelloResponse } from "./api";

// The page fetches through the hub proxy path, so no request ever leaves the
// test; each test decides what the backend answers — with or without the caller
// the hub forwarded with the request.
function mockFetch(body: HelloResponse) {
  const fetchMock = vi.fn(async () => ({
    ok: true,
    json: async () => body,
  }));
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("HelloPage", () => {
  it("renders the greeting and the version the backend returns", async () => {
    mockFetch({ message: "Hello from hello-world!", version: "0.1.0" });

    render(<HelloPage />);

    expect(await screen.findByText("Hello from hello-world!")).toBeDefined();
    expect(screen.getByText("hello-world 0.1.0")).toBeDefined();
  });

  it("shows the caller and their groups when the backend echoes them", async () => {
    mockFetch({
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
  });

  it("leaves the caller out when the backend had none", async () => {
    // Standalone, with no hub in front of the plugin there is no caller to show:
    // the greeting is the whole answer, and the page still renders it.
    mockFetch({ message: "Hello from hello-world!", version: "0.1.0" });

    render(<HelloPage />);

    await screen.findByText("Hello from hello-world!");
    expect(screen.queryByText(/Signed in/)).toBeNull();
  });

  it("reports when the backend cannot be reached", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new Error("network down");
      }),
    );

    render(<HelloPage />);

    expect(await screen.findByText("Could not reach hello-world")).toBeDefined();
  });
});
