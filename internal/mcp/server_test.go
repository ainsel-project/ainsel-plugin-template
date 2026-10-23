package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// rpcError is the JSON-RPC error object, reported instead of a result when the
// server rejects a request.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// rpcMessage is one JSON-RPC 2.0 reply, of the kind both the plain-JSON and the
// SSE form of a streamable-HTTP response carry.
type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      float64         `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

// call posts one JSON-RPC request to the endpoint and returns the reply whose
// id matches. The streamable-HTTP transport answers with either a bare JSON
// body or an SSE stream whose data lines carry the messages, so both shapes are
// unwrapped here rather than assumed.
func call(t *testing.T, url string, id int, method string, params any) rpcMessage {
	t.Helper()

	payload := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		payload["params"] = params
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal %s: %v", method, err)
	}

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	// The transport negotiates on these two: it answers with JSON or with an
	// event stream, and a client that does not advertise both gets a 406.
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post %s: %v", method, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("post %s: status = %d, want 200 (body %q)", method, res.StatusCode, b)
	}

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read reply to %s: %v", method, err)
	}

	var messages []rpcMessage
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		// An event stream carries the messages one per "data:" line; event names,
		// ids, comments and blank separators carry no payload.
		scanner := bufio.NewScanner(bytes.NewReader(raw))
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			var msg rpcMessage
			if err := json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &msg); err != nil {
				t.Fatalf("decode reply line %q: %v", line, err)
			}
			messages = append(messages, msg)
		}
		if err := scanner.Err(); err != nil {
			t.Fatalf("read reply to %s: %v", method, err)
		}
	} else if trimmed := strings.TrimSpace(string(raw)); strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &messages); err != nil {
			t.Fatalf("decode reply batch %q: %v", raw, err)
		}
	} else {
		var msg rpcMessage
		if err := json.Unmarshal([]byte(trimmed), &msg); err != nil {
			t.Fatalf("decode reply %q: %v", raw, err)
		}
		messages = append(messages, msg)
	}
	if len(messages) == 0 {
		t.Fatalf("post %s: reply carried no JSON-RPC message (body %q)", method, raw)
	}

	// A stream may carry more than one message (a notification reply alongside
	// the response), so the one asked for is picked by id.
	msg := messages[0]
	for _, m := range messages {
		if int(m.ID) == id {
			msg = m
			break
		}
	}
	if msg.Error != nil {
		t.Fatalf("%s: jsonrpc error %d: %s", method, msg.Error.Code, msg.Error.Message)
	}
	return msg
}

// callResult decodes the result of a successful request into v.
func callResult(t *testing.T, url string, id int, method string, params any, v any) {
	t.Helper()

	msg := call(t, url, id, method, params)
	if len(msg.Result) == 0 {
		t.Fatalf("%s: reply has no result (id %v)", method, msg.ID)
	}
	if err := json.Unmarshal(msg.Result, v); err != nil {
		t.Fatalf("%s: decode result: %v", method, err)
	}
}

// textContent pulls the first text item out of a tools/call result, which is
// where the greeting lives.
func textContent(t *testing.T, raw json.RawMessage) string {
	t.Helper()

	var result struct {
		IsError bool `json:"isError"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("decode tool result: %v", err)
	}
	if result.IsError {
		t.Fatalf("tool reported an error: %s", raw)
	}
	if len(result.Content) != 1 || result.Content[0].Type != "text" {
		t.Fatalf("tool result content = %s, want one text item", raw)
	}
	return result.Content[0].Text
}

// TestHelloTool walks the endpoint the way a client does: it opens the
// connection, lists what the plugin offers, and calls the one tool it has. It
// runs over real HTTP rather than against the library's in-process transport,
// because what the plugin ships is the HTTP handler — mounting and all.
func TestHelloTool(t *testing.T) {
	srv := httptest.NewServer(NewHandler("0.1.0"))
	t.Cleanup(srv.Close)
	url := srv.URL

	t.Run("initialize", func(t *testing.T) {
		var init struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
		}
		callResult(t, url, 1, "initialize", map[string]any{
			"protocolVersion": "2025-11-25",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "ainsel-plugin-template-test", "version": "0.1.0"},
		}, &init)

		if init.ServerInfo.Name != "hello-world" {
			t.Errorf("serverInfo.name = %q, want %q", init.ServerInfo.Name, "hello-world")
		}
		if init.ServerInfo.Version != "0.1.0" {
			t.Errorf("serverInfo.version = %q, want %q", init.ServerInfo.Version, "0.1.0")
		}
		if init.ProtocolVersion == "" {
			t.Error("protocolVersion is empty, want a negotiated version")
		}
	})

	t.Run("tools/list advertises hello", func(t *testing.T) {
		var listed struct {
			Tools []struct {
				Name        string         `json:"name"`
				Description string         `json:"description"`
				InputSchema map[string]any `json:"inputSchema"`
				Annotations *struct {
					ReadOnlyHint    *bool `json:"readOnlyHint"`
					DestructiveHint *bool `json:"destructiveHint"`
					IdempotentHint  *bool `json:"idempotentHint"`
					OpenWorldHint   *bool `json:"openWorldHint"`
				} `json:"annotations"`
			} `json:"tools"`
		}
		callResult(t, url, 2, "tools/list", map[string]any{}, &listed)

		if len(listed.Tools) != 1 {
			t.Fatalf("tools = %d, want 1", len(listed.Tools))
		}
		tool := listed.Tools[0]
		if tool.Name != "hello" {
			t.Errorf("tool name = %q, want %q", tool.Name, "hello")
		}
		// A client has to decide whether a call needs a confirmation before it
		// makes one, and an absent annotation means "assume the worst", so the
		// hints are stated rather than left to the default. `hello` only ever
		// reads: it returns a greeting and touches nothing.
		if tool.Annotations == nil {
			t.Fatal("tool carries no annotations, so a client must treat it as destructive")
		}
		for _, want := range []struct {
			name string
			got  *bool
			want bool
		}{
			{"readOnlyHint", tool.Annotations.ReadOnlyHint, true},
			{"destructiveHint", tool.Annotations.DestructiveHint, false},
			{"idempotentHint", tool.Annotations.IdempotentHint, true},
			{"openWorldHint", tool.Annotations.OpenWorldHint, false},
		} {
			if want.got == nil {
				t.Errorf("annotations.%s is absent, want %v", want.name, want.want)
				continue
			}
			if *want.got != want.want {
				t.Errorf("annotations.%s = %v, want %v", want.name, *want.got, want.want)
			}
		}
		// AInsel prefixes tool names with the plugin id, and the console shows
		// this description, so it has to name the qualified form the caller
		// actually invokes.
		if !strings.Contains(tool.Description, "hello-world_hello") {
			t.Errorf("description %q does not mention %q", tool.Description, "hello-world_hello")
		}
		props, _ := tool.InputSchema["properties"].(map[string]any)
		if _, ok := props["name"]; !ok {
			t.Errorf("inputSchema has no %q property: %v", "name", tool.InputSchema)
		}
		if req, ok := tool.InputSchema["required"].([]any); ok && len(req) > 0 {
			t.Errorf("inputSchema marks %v as required, want the name optional", req)
		}
	})

	tests := []struct {
		name      string
		arguments map[string]any
		want      string
	}{
		{
			name:      "named agent",
			arguments: map[string]any{"name": "ops"},
			want:      "Hello, ops!",
		},
		{
			// The argument is optional: with nothing passed the tool says who
			// is talking, which is the same fallback the HTTP API uses.
			name:      "no name",
			arguments: map[string]any{},
			want:      "Hello from hello-world!",
		},
		{
			// An empty name is no name either, not "Hello, !".
			name:      "empty name",
			arguments: map[string]any{"name": ""},
			want:      "Hello from hello-world!",
		},
		{
			// A name of the wrong type is not a name either: the call succeeds
			// with the fallback rather than greeting a number.
			name:      "name is not a string",
			arguments: map[string]any{"name": 42},
			want:      "Hello from hello-world!",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := call(t, url, 3, "tools/call", map[string]any{"name": "hello", "arguments": tt.arguments})

			if got := textContent(t, msg.Result); got != tt.want {
				t.Errorf("text = %q, want %q", got, tt.want)
			}
		})
	}
}
