import { Notice, Panel, Tag, usePluginContext } from "@ainsel/plugin-sdk";
import { useHello } from "./useHello";

// HelloAgentPanel fills the manifest's `agent.panel` slot. The slot contract
// hands the panel the agent's name (plugin-system design, slot table), and the
// panel greets that agent through the plugin's own API — the api client the
// console binds to this plugin's mount — and renders what comes back through
// the console's primitives. The agent's last invocation comes with the same
// reply: the backend asks the hub for it and leaves it out when there is nothing
// this caller may see, so the greeting stands on its own.
export interface HelloAgentPanelProps {
  agentName: string;
}

export function HelloAgentPanel({ agentName }: HelloAgentPanelProps) {
  const { api } = usePluginContext();
  const state = useHello(api, agentName);

  if (state.status === "loading") return <p className="hello-world-status">Loading...</p>;
  if (state.status === "unauthorized") {
    // The class sits on a div the panel owns, not on the Notice: the real
    // primitive takes no className, so one passed to it would be dropped.
    return (
      <div className="hello-world-notice">
        <Notice variant="err">
          You are not signed in, so hello-world cannot greet {agentName}.
        </Notice>
      </div>
    );
  }
  if (state.status === "error") {
    return <p className="hello-world-error">Could not reach hello-world</p>;
  }

  const { message, lastInvocation } = state.data;

  return (
    <Panel title={agentName} className="hello-world-agent-panel">
      <p className="hello-world-greeting">{message}</p>
      {lastInvocation && (
        // The hub's own words: the status is whatever the hub calls it and the
        // start time is what the hub sent, because their meaning is the hub's.
        // The status is the one thing worth reading at a glance, so it is a Tag.
        <p className="hello-world-last-run">
          Last run: <Tag>{lastInvocation.status}</Tag> at {lastInvocation.startTime}
        </p>
      )}
    </Panel>
  );
}
