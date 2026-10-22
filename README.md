# AInsel Plugin Template

The starting point for AInsel plugins: a repo you copy to get a working
plugin that integrates with AInsel the same way every other plugin does.

> **Status: planned.** This repo holds the design and the implementation
> plan. The code follows once AInsel's plugin system (phases 1–7) is
> built. See [`docs/plans/2026-10-22-plugin-template.md`](docs/plans/2026-10-22-plugin-template.md).

## What a plugin is

A container in the AInsel namespace that serves a manifest
(`GET /ainsel-plugin.json`), a UI bundle the AInsel console loads at
runtime, an optional backend API and an optional MCP endpoint. AInsel's
hub is the front door for all of it: the browser and agents only ever
talk to AInsel. An admin registers the plugin with a `Plugin` resource
(`ainsel.dev/v1alpha1`) that pins the image by digest.

## The standard shape

One container image, one Go binary:

```
ainsel-plugin-<name>/
├── README.md
├── ainsel-plugin.json        manifest (source of truth; embedded in the binary)
├── cmd/plugin/main.go        HTTP server: manifest, UI assets, API, MCP, health
├── internal/
│   ├── api/                  backend API (manifest api.basePath)
│   ├── mcp/                  MCP tools (streamable HTTP, manifest mcp.path)
│   ├── hub/                  AInsel hub client (scoped credential per request)
│   └── <domain>/             plugin-specific logic
├── ui/                       Vite library build → ES module; React + SDK external
├── chart/                    Helm: Deployment, Service, NetworkPolicy, Plugin CR
├── Dockerfile                ui build → go build (UI embedded) → distroless
├── Makefile
├── .github/workflows/        ci.yml, release.yml (image by digest, cosign keyless)
└── docs/
```

## Hello world

The template ships a `hello-world` plugin that touches every integration
point once: one page, one `agent.panel` slot, one backend route, one MCP
tool (`hello-world_hello` in AInsel), the chart and a signed release.
Integration points whose AInsel contract isn't defined yet are left out
on purpose and tracked as issues labelled `blocked-on-ainsel`.

## Docs

- Design: [`docs/design/2026-10-22-first-plugins-design.md`](docs/design/2026-10-22-first-plugins-design.md)
  (template, Forgejo, GitHub and memory plugins), built on
  [`docs/design/2026-10-22-plugin-system-design.md`](docs/design/2026-10-22-plugin-system-design.md)
  (AInsel's plugin system).
- Plan: [`docs/plans/2026-10-22-plugin-template.md`](docs/plans/2026-10-22-plugin-template.md)

## Plugins built from this template

- [ainsel-plugin-forgejo](https://github.com/ainsel-project/ainsel-plugin-forgejo)
- [ainsel-plugin-github](https://github.com/ainsel-project/ainsel-plugin-github)
- [ainsel-plugin-memory](https://github.com/ainsel-project/ainsel-plugin-memory)
