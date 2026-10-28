import { useEffect, useRef, useState } from "react";
import type { HelloApi, HelloResponse } from "./api";

// The four states a fetch-then-render component has, as data rather than as
// markup: this hook owns how a state is reached, the components own how it
// renders. `unauthorized` is apart from `error` because it has its own answer —
// the caller is not signed in, so there is nothing to greet — and a component
// must not render a greeting over it.
export type HelloState =
  | { status: "loading" }
  | { status: "unauthorized" }
  | { status: "error" }
  | { status: "ok"; data: HelloResponse };

// useHello calls GET /hello on `api` — the client the console binds to this
// plugin's own mount, so the path names no prefix — greeting the agent identified
// by `agent` (the agent's id, `metadata.name`, which is what the hub filters by)
// when one is given, and reloads whenever that id changes. A request that is
// superseded by a new one (or by unmount) can no longer settle the state, so a
// slow answer for an old agent never overwrites the current one.
export function useHello(api: HelloApi, agent?: string): HelloState {
  const [state, setState] = useState<HelloState>({ status: "loading" });

  // The client comes out of the console's context, which is free to hand over a
  // new object as often as it re-renders. Only the agent id says *what* to
  // fetch, so it alone is the effect's input and the current client is read
  // through this ref — a client that merely changed identity must not refetch.
  const apiRef = useRef(api);
  apiRef.current = api;

  useEffect(() => {
    let cancelled = false;
    setState({ status: "loading" });
    apiRef.current
      .get("/hello", agent === undefined ? undefined : { query: { agent } })
      .then((data) => {
        if (!cancelled) setState({ status: "ok", data });
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        // The console's client carries the status it got on the error it
        // throws. A 401 is the backend refusing to guess at a caller it was
        // never given — not a backend that cannot be reached.
        const status = (err as { status?: number }).status;
        setState({ status: status === 401 ? "unauthorized" : "error" });
      });
    return () => {
      cancelled = true;
    };
  }, [agent]);

  return state;
}
