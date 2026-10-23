import { useHello } from "./useHello";

// HelloAgentPanel fills the manifest's `agent.panel` slot. The slot contract
// hands the panel the agent's name (plugin-system design, slot table), and the
// panel greets that agent through the plugin's own API — in plain markup and
// plain text, like the page. The agent's last invocation comes with the same
// reply: the backend asks the hub for it and leaves it out when there is nothing
// this caller may see, so the greeting stands on its own.
export interface HelloAgentPanelProps {
  agentName: string;
}

export function HelloAgentPanel({ agentName }: HelloAgentPanelProps) {
  const state = useHello(agentName);

  if (state.status === "loading") return <p>Loading...</p>;
  if (state.status === "error") return <p>Could not reach hello-world</p>;

  const { message, lastInvocation } = state.data;

  return (
    <>
      <p>{message}</p>
      {lastInvocation && (
        // The hub's own words: the status is whatever the hub calls it and the
        // start time is what the hub sent, because their meaning is the hub's.
        <p>
          Last run: {lastInvocation.status} at {lastInvocation.startTime}
        </p>
      )}
    </>
  );
}
