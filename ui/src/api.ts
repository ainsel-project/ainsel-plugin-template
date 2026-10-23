// The plugin's own backend, reached the way the console reaches it: through
// the AInsel hub proxy, which mounts this plugin's API under
// /api/v1/plugins/<plugin id>/api. The path is therefore absolute-from-origin
// and needs no configuration — the same code works when the plugin is run
// standalone behind that proxy.

// Group is one of the caller's groups as the hub resolved it, and mirrors
// hub.Group on the Go side. A group id the hub does not know has an empty name.
export interface HelloGroup {
  id: string;
  name: string;
  role: string;
}

// HelloCaller mirrors api.HelloCaller on the Go side: who the hub said was
// asking, as far as the reply carries it.
export interface HelloCaller {
  username: string;
  groups: HelloGroup[];
}

// Invocation mirrors hub.Invocation on the Go side: one run of an agent, and how
// it went. The status is the hub's own word for it, not a set this template
// defines.
export interface Invocation {
  id: string;
  agentName: string;
  status: string;
  startTime: string;
}

// HelloResponse mirrors api.HelloResponse on the Go side: GET /api/hello.
export interface HelloResponse {
  message: string;
  version: string;

  // Absent when the hub forwarded no caller — a plugin run on its own has no
  // caller to report.
  caller?: HelloCaller;

  // Absent when there was no agent to look up, no credential to look up as, no
  // hub to ask, or nothing the caller is allowed to see.
  lastInvocation?: Invocation;
}

// fetchHello calls GET /api/v1/plugins/hello-world/api/hello, greeting the agent
// named by `agent` when one is given. It rejects when the request fails or
// the backend answers with an error status, so callers show their own error
// state.
export async function fetchHello(agent?: string): Promise<HelloResponse> {
  const query = agent ? `?agent=${encodeURIComponent(agent)}` : "";
  const response = await fetch(`/api/v1/plugins/hello-world/api/hello${query}`);
  if (!response.ok) {
    throw new Error(`hello-world API responded ${response.status}`);
  }
  return (await response.json()) as HelloResponse;
}
