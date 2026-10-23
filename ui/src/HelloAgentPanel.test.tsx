/** @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { HelloAgentPanel } from "./HelloAgentPanel";
import type { HelloResponse } from "./api";

// The panel fetches through the hub proxy path, so no request ever leaves the
// test; each test decides whether that request answers — with or without the
// last invocation the hub was able to report — or fails at all.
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

describe("HelloAgentPanel", () => {
  it("renders the greeting the backend returns for the agent", async () => {
    const fetchMock = mockFetch({ message: "Hello, builder!", version: "0.1.0" });

    render(<HelloAgentPanel agentName="builder" />);

    expect(await screen.findByText("Hello, builder!")).toBeDefined();
    // The agent name reaches the API as the `agent` query parameter, on the
    // hub proxy path for this plugin.
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/plugins/hello-world/api/hello?agent=builder",
    );
    // Without an invocation to report, the panel says nothing about one.
    expect(screen.queryByText(/Last run/)).toBeNull();
  });

  it("shows the last invocation the backend returns", async () => {
    mockFetch({
      message: "Hello, builder!",
      version: "0.1.0",
      lastInvocation: {
        id: "inv-1",
        agentName: "builder",
        status: "succeeded",
        startTime: "2026-10-23T09:00:00Z",
      },
    });

    render(<HelloAgentPanel agentName="builder" />);

    // The hub's own words: the status and the start time are shown as they come
    // back, because what the statuses are is the hub's to define.
    expect(
      await screen.findByText("Last run: succeeded at 2026-10-23T09:00:00Z"),
    ).toBeDefined();
  });

  it("reports when the backend cannot be reached", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new Error("network down");
      }),
    );

    render(<HelloAgentPanel agentName="builder" />);

    expect(await screen.findByText("Could not reach hello-world")).toBeDefined();
  });
});
