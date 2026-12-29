package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// hubTimeout is the ceiling on one hub call. A plugin's request usually comes from
// the console through the hub, so a hub that has stopped answering has to be given up
// on by the caller — nothing else is going to notice it hanging.
const hubTimeout = 10 * time.Second

// Client calls the hub on behalf of the plugin: the same API the console uses, with
// the credential the hub handed this request.
//
// A nil Client is a valid one — it means there is no hub to call, which is how a
// plugin started outside the cluster looks. Callers check for nil and skip the call;
// calling through a nil Client is a bug, not a slow path.
type Client struct {
	// BaseURL is the hub's address, from HUB_URL: http://hub:8080 inside
	// the cluster, where the plugin and the hub share a namespace.
	BaseURL string

	// HTTP is the transport. It carries a timeout, so a call cannot outlive the
	// patience of whoever is waiting on the plugin.
	HTTP *http.Client
}

// NewClient builds the client for a hub's address. An empty address means there is
// no hub — the plugin is on its own — and no client comes back, which is how every
// caller learns to skip the call instead of failing it.
func NewClient(baseURL string) *Client {
	if baseURL == "" {
		return nil
	}
	return &Client{
		BaseURL: baseURL,
		HTTP:    &http.Client{Timeout: hubTimeout},
	}
}

// StatusError is the hub answering with a status that is not a success. The code is
// the part worth having: "you may not see this" and "the hub is down" are different
// answers, and a plugin has to be able to tell them apart.
type StatusError struct {
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("hub returned %d", e.Code)
}

// GetJSON gets one path from the hub's API and decodes the JSON it answers with into
// out. The credential is the one that came with the request, sent as a bearer token,
// so the hub sees exactly what the caller behind it would have — no more. An empty
// credential sends no Authorization header, which is a call the hub will refuse.
//
// Anything the hub answers with that is not a success comes back as a *StatusError;
// a hub that cannot be reached, or that answers with something that is not the JSON it
// promised, comes back as a plain error. out may be nil to check reachability only.
func (c *Client) GetJSON(ctx context.Context, credential, path string, query url.Values, out any) error {
	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return fmt.Errorf("hub base URL %q: %w", c.BaseURL, err)
	}
	// Joining rather than concatenating keeps a base URL that carries a path
	// prefix intact, and a path or query that needs escaping arrives as asked.
	target := base.JoinPath(path)
	target.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return fmt.Errorf("hub request for %s: %w", path, err)
	}
	if credential != "" {
		req.Header.Set("Authorization", "Bearer "+credential)
	}

	res, err := c.HTTP.Do(req)
	if err != nil {
		// The text of a transport error names the URL, which is the hub's address
		// and the path — never the credential, which travels in a header.
		return fmt.Errorf("hub request for %s: %w", path, err)
	}
	defer res.Body.Close()

	// 2xx is the success band, not 200 alone: an API that answers 204 or 206 is
	// still answering.
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return &StatusError{Code: res.StatusCode}
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("hub response for %s: %w", path, err)
	}
	return nil
}

// Invocation is one row of the hub's invocation list: an agent run, and how it went.
// AgentName is the agent's id (`metadata.name`) — the hub names agents by id here, as
// every other agent-facing route does, and as the `agent.panel` slot does.
type Invocation struct {
	ID        string `json:"id"`
	AgentName string `json:"agentName"`
	Status    string `json:"status"`
	StartTime string `json:"startTime"`
}

// invocationsPath is the hub route that lists recent invocations, newest first.
const invocationsPath = "/api/v1/invocations"

// LastInvocation returns the most recent invocation of one agent, or nil when the
// agent has none. `agent` is the agent's id (`metadata.name`) — the hub's `?agent=`
// filter resolves ids, not display names. The hub answers with the list newest first,
// so the row asked for is the first one it sends and the limit says one is enough.
//
// What the credential allows is what comes back. A caller who cannot read that agent
// gets a *StatusError with Code 404, the same opaque answer as for an agent that does
// not exist: the hub does not say which of the two it was. 403 is left for gates on
// the caller rather than the agent (a plugin permission it was not approved for, an
// admin-only route). Each of these is an answer rather than a failure.
func (c *Client) LastInvocation(ctx context.Context, credential, agent string) (*Invocation, error) {
	var page struct {
		Invocations []Invocation `json:"invocations"`
	}
	query := url.Values{"agent": {agent}, "limit": {"1"}}

	if err := c.GetJSON(ctx, credential, invocationsPath, query, &page); err != nil {
		return nil, err
	}
	if len(page.Invocations) == 0 {
		return nil, nil
	}
	return &page.Invocations[0], nil
}
