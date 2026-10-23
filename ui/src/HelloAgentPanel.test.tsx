/** @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { HelloAgentPanel } from "./HelloAgentPanel";

// The panel fetches through the hub proxy path, so no request ever leaves the
// test; each test decides whether that request answers or fails.
function mockFetch(body: { message: string; version: string }) {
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
      "/plugins/hello-world/api/hello?agent=builder",
    );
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
