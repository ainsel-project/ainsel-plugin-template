import { useEffect, useState } from "react";
import { fetchHello, type HelloResponse } from "./api";

// The three states a fetch-then-render component has, as data rather than as
// markup: this hook owns how a state is reached, the components own how it
// renders.
export type HelloState =
  | { status: "loading" }
  | { status: "error" }
  | { status: "ok"; data: HelloResponse };

// useHello fetches GET /api/v1/plugins/hello-world/api/hello — greeting the
// agent named by `agent` when one is given — and reloads whenever that name
// changes.
// A request that is superseded by a new one (or by unmount) can no longer
// settle the state, so a slow answer for an old agent never overwrites the
// current one.
export function useHello(agent?: string): HelloState {
  const [state, setState] = useState<HelloState>({ status: "loading" });

  useEffect(() => {
    let cancelled = false;
    setState({ status: "loading" });
    fetchHello(agent)
      .then((data) => {
        if (!cancelled) setState({ status: "ok", data });
      })
      .catch(() => {
        if (!cancelled) setState({ status: "error" });
      });
    return () => {
      cancelled = true;
    };
  }, [agent]);

  return state;
}
