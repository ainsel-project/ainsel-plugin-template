import { useEffect, useState } from "react";
import { fetchHello, type HelloResponse } from "./api";

// The three states every fetch-then-render component here has, as plain text:
// no console primitives and no SDK are used, because how the console shares
// them with plugin bundles is not defined yet (open issue, label
// `blocked-on-ainsel`).
type State =
  | { kind: "loading" }
  | { kind: "error" }
  | { kind: "ready"; hello: HelloResponse };

// HelloPage is the manifest's page "/" ("Hello"). It shows the greeting of
// one backend call. What the design also promises — the current user and
// their groups — needs the SDK context, which is an open contract, so this
// template leaves it out.
export function HelloPage() {
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    let cancelled = false;
    setState({ kind: "loading" });
    fetchHello()
      .then((hello) => {
        if (!cancelled) setState({ kind: "ready", hello });
      })
      .catch(() => {
        if (!cancelled) setState({ kind: "error" });
      });
    return () => {
      cancelled = true;
    };
  }, []);

  if (state.kind === "loading") return <p>Loading...</p>;
  if (state.kind === "error") return <p>Could not reach hello-world</p>;

  return (
    <section>
      <h1>Hello World</h1>
      <p>{state.hello.message}</p>
      <p>hello-world {state.hello.version}</p>
    </section>
  );
}
