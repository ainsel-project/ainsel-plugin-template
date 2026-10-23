# hello

`hello` is the one tool the hello-world plugin offers. It greets someone and
keeps no state, so the same arguments give the same greeting every time.

Call it when:

- You want a greeting for a name. Pass `name`, and the answer is
  `Hello, <name>!` and nothing else.
- You want to be greeted yourself. Leave `name` out and the answer is
  `Hello, <your username>!`, taken from the caller the hub forwarded with your
  call — which is also how you check that the credential arrived.

An answer of `Hello from hello-world!` instead means no caller reached the
plugin: nothing of yours was wrong, the request simply carried no
`X-Ainsel-Credential`, so there was nobody to greet by name. A call that comes
back as an error has the same cause — the runtime sent no credential — and it is
not something another argument can fix.

The greeting is the whole answer. The tool stores nothing, changes nothing, and
calling it twice is harmless.
