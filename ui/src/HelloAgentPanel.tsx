import { useHello } from "./useHello";

// HelloAgentPanel fills the manifest's `agent.panel` slot. The slot contract
// hands the panel the agent's name (plugin-system design, slot table), and the
// panel greets that agent through the plugin's own API — in plain markup and
// plain text, like the page. What the design also promises, the agent's last
// invocation, needs the hub-side visibility lookup, which is an open contract
// (open issue, label `blocked-on-ainsel`), so this template leaves it out.
export interface HelloAgentPanelProps {
  agentName: string;
}

export function HelloAgentPanel({ agentName }: HelloAgentPanelProps) {
  const state = useHello(agentName);

  if (state.status === "loading") return <p>Loading...</p>;
  if (state.status === "error") return <p>Could not reach hello-world</p>;

  return <p>{state.data.message}</p>;
}
