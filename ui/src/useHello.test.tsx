/** @vitest-environment jsdom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { useHello } from "./useHello";
import type { HelloResponse } from "./api";

// The hook fetches through the hub proxy path, so no request ever leaves the
// test; each test decides whether that request answers, fails, or arrives late.
function ok(body: HelloResponse) {
  return { ok: true, json: async () => body };
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("useHello", () => {
  it("loads the greeting and reports it as ok", async () => {
    const fetchMock = vi.fn(async () => ok({ message: "Hello, world!", version: "0.1.0" }));
    vi.stubGlobal("fetch", fetchMock);

    const { result } = renderHook(() => useHello());

    expect(result.current).toEqual({ status: "loading" });
    await waitFor(() => {
      expect(result.current).toEqual({
        status: "ok",
        data: { message: "Hello, world!", version: "0.1.0" },
      });
    });
    // Without an agent the request carries no query string.
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/plugins/hello-world/api/hello");
  });

  it("passes the agent as the `agent` query parameter", async () => {
    const fetchMock = vi.fn(async () => ok({ message: "Hello, builder!", version: "0.1.0" }));
    vi.stubGlobal("fetch", fetchMock);

    const { result } = renderHook(() => useHello("builder"));

    await waitFor(() => {
      expect(result.current.status).toBe("ok");
    });
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/plugins/hello-world/api/hello?agent=builder");
  });

  it("reports a failed request as the error state", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new Error("network down");
      }),
    );

    const { result } = renderHook(() => useHello("builder"));

    await waitFor(() => {
      expect(result.current).toEqual({ status: "error" });
    });
  });

  it("refetches when the agent changes and ignores the stale answer", async () => {
    const pending: Array<{ url: string; resolve: (value: unknown) => void }> = [];
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string) => {
        let resolve: (value: unknown) => void = () => {};
        pending.push({
          url,
          resolve: (value: unknown) => {
            resolve(value);
          },
        });
        return new Promise((res) => {
          resolve = res;
        });
      }),
    );

    const { result, rerender } = renderHook(
      ({ agent }: { agent?: string }) => useHello(agent),
      { initialProps: { agent: "builder" } },
    );

    rerender({ agent: "ops" });
    expect(result.current).toEqual({ status: "loading" });
    expect(pending.map((call) => call.url)).toEqual([
      "/api/v1/plugins/hello-world/api/hello?agent=builder",
      "/api/v1/plugins/hello-world/api/hello?agent=ops",
    ]);

    // The newest request answers first, then the superseded one arrives late.
    await act(async () => {
      pending[1].resolve(ok({ message: "Hello, ops!", version: "0.1.0" }));
    });
    expect(result.current).toEqual({
      status: "ok",
      data: { message: "Hello, ops!", version: "0.1.0" },
    });

    await act(async () => {
      pending[0].resolve(ok({ message: "Hello, builder!", version: "0.1.0" }));
    });
    // The cancelled request must not overwrite the current one.
    expect(result.current).toEqual({
      status: "ok",
      data: { message: "Hello, ops!", version: "0.1.0" },
    });
  });
});
