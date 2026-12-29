// What the plugin's own backend answers, and the one client call it needs. The
// path is never written out with a prefix here: the console's api client is
// already bound to /api/v1/plugins/<plugin id>/api, so a path in this template is
// always relative to that mount, and the same code works standalone behind the
// hub proxy.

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
// it went. `agentName` is the agent's id (`metadata.name`) — the hub names agents
// by id here, as the `agent.panel` slot does. The status is the hub's own word for
// it, not a set this template defines.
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

// HelloApi is the slice of the SDK's client this template uses: a GET on the
// plugin's own API, answered with the hello reply. The console builds the real
// one (a PluginApiClient: HttpClient plus the optional openWebSocket, see
// docs/ui.md "Server push"); naming the slice here is what lets the hook be
// handed a fake.
export interface HelloApi {
  get(path: string, init?: { query?: Record<string, string> }): Promise<HelloResponse>;
}
