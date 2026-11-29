import { Notice, Panel, usePluginContext } from "@ainsel/plugin-sdk";
import { useHello } from "./useHello";
import type { HelloCaller, HelloGroup } from "./api";

// HelloPage is the manifest's page "/" ("Hello"), named there by
// `ui.pages[0].component`. It asks the console's api client — bound to this
// plugin's own mount — for GET /hello, and renders what comes back through the
// console's primitives, so the page matches the console and follows its theme
// with no stylesheet of its own. The caller and their groups come from the
// reply rather than from the context's user: the backend answers who *it* was
// shown by the hub, which is the caller worth reporting.
export function HelloPage() {
  const { api } = usePluginContext();
  const state = useHello(api);

  if (state.status === "loading") return <p className="hello-world-status text-muted">Loading...</p>;
  if (state.status === "unauthorized") {
    // The class sits on a div the page owns, not on the Notice: the real
    // primitive takes no className, so one passed to it would be dropped.
    return (
      <div className="hello-world-notice">
        <Notice variant="err">
          You are not signed in, so hello-world cannot say who you are.
        </Notice>
      </div>
    );
  }
  if (state.status === "error") {
    return <p className="hello-world-error text-muted">Could not reach hello-world</p>;
  }

  const { message, version, caller } = state.data;

  return (
    <Panel title="Hello" className="hello-world-page">
      <div className="stack gap-sm">
        <h1 className="hello-world-heading">Hello World</h1>
        <p className="hello-world-greeting">{message}</p>
        <p className="hello-world-version text-muted text-mono text-sm">hello-world {version}</p>
        {caller && <p className="hello-world-caller text-sm">{callerSummary(caller)}</p>}
      </div>
    </Panel>
  );
}

// callerSummary is the whole caller in one line: who they are and the groups they
// hold where. A caller with no groups is a caller with less to say, not a
// rendering problem, so the groups are left out rather than announced as empty.
function callerSummary(caller: HelloCaller): string {
  if (caller.groups.length === 0) return `Signed in as ${caller.username}`;
  const groups = caller.groups.map(groupLabel).join(", ");
  return `Signed in as ${caller.username} — ${groups}`;
}

// groupLabel names one group the way the caller knows it: the hub's name for it,
// or the id when the hub had no name, and the role the caller holds in it.
function groupLabel(group: HelloGroup): string {
  const name = group.name === "" ? group.id : group.name;
  return group.role === "" ? name : `${name} (${group.role})`;
}
