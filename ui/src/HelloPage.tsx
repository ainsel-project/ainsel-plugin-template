import { useHello } from "./useHello";
import type { HelloCaller, HelloGroup } from "./api";

// HelloPage is the manifest's page "/" ("Hello"), named there by
// `ui.pages[0].component`. It shows the greeting of one backend call, in plain
// markup and plain text: no console primitives and no SDK are used, because the
// console provides `@ainsel/plugin-sdk` at runtime but the package cannot be
// installed outside the AInsel repo yet (issue #2). The caller and their groups
// come from the reply rather than from an SDK context, so they need nothing the
// console has to give.
export function HelloPage() {
  const state = useHello();

  if (state.status === "loading") return <p>Loading...</p>;
  if (state.status === "error") return <p>Could not reach hello-world</p>;

  const { message, version, caller } = state.data;

  return (
    <section>
      <h1>Hello World</h1>
      <p>{message}</p>
      <p>hello-world {version}</p>
      {caller && <p>{callerSummary(caller)}</p>}
    </section>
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
