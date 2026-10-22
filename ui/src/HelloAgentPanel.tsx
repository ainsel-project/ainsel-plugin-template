import { useEffect, useState } from "react";
import { fetchHello, type HelloResponse } from "./api";

// HelloAgentPanel fills the manifest's `agent.panel` slot. The slot contract
// hands the panel the agent's name (plugin-system design, slot table), and the
// panel greets that agent through the plugin's own API. What the design also
// promises — the agent's last invocation — needs the hub-side visibility
// lookup, which is an open contract (open issue, label `blocked-on-ainsel`),
// so this template leaves it out.
export interface HelloAgentPanelProps {
  agentName: string;
}

type State =
  | { kind: "loading" }
  | { kind: "error" }
  | { kind: "ready"; hello: HelloResponse };

export function HelloAgentPanel({ agentName }: HelloAgentPanelProps) {
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    let cancelled = false;
    setState({ kind: "loading" });
    fetchHello(agentName)
      .then((hello) => {
        if (!cancelled) setState({ kind: "ready", hello });
      })
      .catch(() => {
        if (!cancelled) setState({ kind: "error" });
      });
    return () => {
      cancelled = true;
    };
  }, [agentName]);

  if (state.kind === "loading") return <p>Loading...</p>;
  if (state.kind === "error") return <p>Could not reach hello-world</p>;

  return <p>{state.hello.message}</p>;
}
