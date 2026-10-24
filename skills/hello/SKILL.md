# hello

`hello` is the one tool the hello-world plugin offers. It greets someone and
keeps no state, so the same arguments give the same greeting every time.

Call it when:

- You want a greeting for a name. Pass `name`, and the answer is
  `Hello, <name>!` and nothing else.
- You want to check that your call reached the plugin. Leave `name` out and the
  answer is `Hello from hello-world! (invocation <id>)`, naming the invocation
  your runtime sent in `X-Ainsel-Invocation-Id` — that id coming back is what
  confirms it arrived.

With `name` left out there are two other answers, and neither one is about you:
`Hello, <username>!` goes to someone calling from the console, whose caller the
hub forwarded with a username to greet. A bare `Hello from hello-world!` means no
usable invocation id and no caller reached the plugin at all — an id your runtime
did not send, or one it wrote in a shape the plugin cannot read, is no id. Neither
answer is something another argument can change.

The hub mints the credential your call carries, so a call through it is never
turned away for lack of one. Asked of the plugin's API directly, a request with no
`X-Ainsel-Credential` gets 401 `{"error":"missing credential"}` instead of a
greeting: the plugin will not answer a question about the caller as itself.

The greeting is the whole answer. The tool stores nothing, changes nothing, and
calling it twice is harmless.
