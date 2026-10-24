/** @vitest-environment jsdom */
import { describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { useHello } from "./useHello";
import type { HelloApi, HelloResponse } from "./api";

// The hook is given the api client the console builds — the one bound to this
// plugin's own mount — so no request leaves the test. Each test decides whether
// that call answers, is refused, fails, or arrives late.
function apiReturning(body: HelloResponse): HelloApi {
  return { get: vi.fn(async () => body) };
}

// What the console's client throws when the hub forwarded no credential: an
// error carrying the status, not a message to read.
function apiRefused(): HelloApi {
  return {
    get: vi.fn(async () => {
      throw Object.assign(new Error("missing credential"), { status: 401 });
    }),
  };
}

describe("useHello", () => {
  it("loads the greeting and reports it as ok", async () => {
    const api = apiReturning({ message: "Hello, world!", version: "0.1.0" });

    const { result } = renderHook(() => useHello(api));

    expect(result.current).toEqual({ status: "loading" });
    await waitFor(() => {
      expect(result.current).toEqual({
        status: "ok",
        data: { message: "Hello, world!", version: "0.1.0" },
      });
    });
    // Without an agent the request carries no query at all.
    expect(api.get).toHaveBeenCalledWith("/hello", undefined);
  });

  it("passes the agent as the `agent` query parameter", async () => {
    const api = apiReturning({ message: "Hello, builder!", version: "0.1.0" });

    const { result } = renderHook(() => useHello(api, "builder"));

    await waitFor(() => {
      expect(result.current.status).toBe("ok");
    });
    expect(api.get).toHaveBeenCalledWith("/hello", { query: { agent: "builder" } });
  });

  it("reports a refusal as the not-signed-in state", async () => {
    const { result } = renderHook(() => useHello(apiRefused()));

    await waitFor(() => {
      expect(result.current).toEqual({ status: "unauthorized" });
    });
  });

  it("reports a failed request as the error state", async () => {
    const api: HelloApi = {
      get: vi.fn(async () => {
        throw new Error("network down");
      }),
    };

    const { result } = renderHook(() => useHello(api));

    await waitFor(() => {
      expect(result.current).toEqual({ status: "error" });
    });
  });

  it("refetches when the agent changes and ignores the stale answer", async () => {
    const pending: Array<{
      query?: Record<string, string>;
      resolve: (value: HelloResponse) => void;
    }> = [];
    const api: HelloApi = {
      get: vi.fn((_path: string, init?: { query?: Record<string, string> }) => {
        let resolve: (value: HelloResponse) => void = () => {};
        pending.push({
          query: init?.query,
          resolve: (value: HelloResponse) => {
            resolve(value);
          },
        });
        return new Promise<HelloResponse>((res) => {
          resolve = res;
        });
      }),
    };

    const { result, rerender } = renderHook(
      ({ agent }: { agent?: string }) => useHello(api, agent),
      { initialProps: { agent: "builder" } },
    );

    rerender({ agent: "ops" });
    expect(result.current).toEqual({ status: "loading" });
    // One request per agent name, each greeting the agent it is asking about.
    expect(pending.map((call) => call.query)).toEqual([
      { agent: "builder" },
      { agent: "ops" },
    ]);

    // The newest request answers first, then the superseded one arrives late.
    await act(async () => {
      pending[1].resolve({ message: "Hello, ops!", version: "0.1.0" });
    });
    expect(result.current).toEqual({
      status: "ok",
      data: { message: "Hello, ops!", version: "0.1.0" },
    });

    await act(async () => {
      pending[0].resolve({ message: "Hello, builder!", version: "0.1.0" });
    });
    // The cancelled request must not overwrite the current one.
    expect(result.current).toEqual({
      status: "ok",
      data: { message: "Hello, ops!", version: "0.1.0" },
    });
  });
});
