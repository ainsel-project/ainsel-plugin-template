import { Notice, Panel, Tag, usePluginContext } from "@ainsel/plugin-sdk";
import { useHello } from "./useHello";

// HelloAgentPanel fills the manifest's `agent.panel` slot. The slot contract
// hands the panel the agent's **id** — its resource `metadata.name`, e.g.
// `a-5950e4c3` — the same value invocations report and the hub filters by, so the
// panel passes it straight to the plugin's own API as `?agent=` (the api client
// the console binds to this plugin's mount), and the backend asks the hub with
// it. An id is a key and not a label, so nothing here titles itself with one: the
// panel takes the plugin's own name, and a plugin that wants the agent's display
// name fetches the agent by id with `hub` — display names are not unique and no
// API resolves them. The agent's last invocation comes with the same reply: the
// backend asks the hub for it and leaves it out when there is nothing this caller
// may see, so the greeting stands on its own.
export interface HelloAgentPanelProps {
  // The agent's id (`metadata.name`), not its display name — see the slot table
  // in docs/ui.md.
  agentName: string;
}

export function HelloAgentPanel({ agentName }: HelloAgentPanelProps) {
  const { api } = usePluginContext();
  const state = useHello(api, agentName);

  if (state.status === "loading") return <p className="hello-world-status text-muted">Loading...</p>;
  if (state.status === "unauthorized") {
    // The class sits on a div the panel owns, not on the Notice: the real
    // primitive takes no className, so one passed to it would be dropped.
    return (
      <div className="hello-world-notice">
        <Notice variant="err">
          You are not signed in, so hello-world cannot greet this agent.
        </Notice>
      </div>
    );
  }
  if (state.status === "error") {
    return <p className="hello-world-error text-muted">Could not reach hello-world</p>;
  }

  const { message, lastInvocation } = state.data;

  // The title is the plugin's own label: `agentName` is an id, and `a-5950e4c3` as
  // a heading is the slot contract leaking into the UI.
  return (
    <Panel title="Hello" className="hello-world-agent-panel">
      <div className="stack gap-sm">
        <p className="hello-world-greeting">{message}</p>
        {lastInvocation && (
          // The hub's own words: the status is whatever the hub calls it and the
          // start time is what the hub sent, because their meaning is the hub's.
          // The status is the one thing worth reading at a glance, so it is a Tag.
          <p className="hello-world-last-run text-sm">
            Last run: <Tag>{lastInvocation.status}</Tag> at {lastInvocation.startTime}
          </p>
        )}
      </div>
    </Panel>
  );
}
