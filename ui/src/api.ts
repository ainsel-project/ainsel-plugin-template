// The plugin's own backend, reached the way the console reaches it: through
// the AInsel hub proxy, which mounts this plugin's API under
// /plugins/<plugin id>. The path is therefore absolute-from-origin and needs
// no configuration — the same code works when the plugin is run standalone
// behind that proxy.

// HelloResponse mirrors api.HelloResponse on the Go side: GET /api/hello.
export interface HelloResponse {
  message: string;
  version: string;
}

// fetchHello calls GET /plugins/hello-world/api/hello, greeting the agent
// named by `agent` when one is given. It rejects when the request fails or
// the backend answers with an error status, so callers show their own error
// state.
export async function fetchHello(agent?: string): Promise<HelloResponse> {
  const query = agent ? `?agent=${encodeURIComponent(agent)}` : "";
  const response = await fetch(`/plugins/hello-world/api/hello${query}`);
  if (!response.ok) {
    throw new Error(`hello-world API responded ${response.status}`);
  }
  return (await response.json()) as HelloResponse;
}
