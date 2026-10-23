// Stand-in for the console's copy of `@ainsel/plugin-sdk`, installed from npm
// for the types but never run here. Two things about it are worth naming:
//
// The real `usePluginContext` reads the context the console puts around a
// plugin page or slot, and the real primitives render the components the console
// registers with `registerHost` at startup. A component test has neither, so
// this module answers for both: it hands back a context whose `api` is a mock
// the test decides the answers of, and it renders the primitives' props as plain
// markup — with no classes and no roles of its own, so an assertion about the
// classes a component emits tests that component and nothing else.
//
// It mirrors the prop shapes the console's primitives actually take, so a
// component passing a prop the console ignores fails here rather than in
// production.
import { vi } from "vitest";
import type { ReactNode } from "react";
import type { HttpClient, PluginContextValue } from "@ainsel/plugin-sdk";
import type { HelloResponse } from "../api";

// The one call this template makes, as a mock every test answers for itself.
export const get = vi.fn<
  (path: string, init?: { query?: Record<string, string> }) => Promise<HelloResponse>
>();

// The context `usePluginContext` returns for plugin `hello-world`. `api` is the
// client the console binds to `/api/v1/plugins/<id>/api`, so a component asking
// for `/hello` asks the same thing the console would send to
// `/api/v1/plugins/hello-world/api/hello`.
const api = { get } as unknown as HttpClient;

export function usePluginContext(): PluginContextValue {
  return {
    pluginId: "hello-world",
    user: { sub: "u-1", username: "dpinsel", isAdmin: false, groups: [] },
    hub: api,
    api,
    navigate: () => {},
    theme: "light",
  };
}

type PanelProps = {
  title?: string;
  right?: ReactNode;
  children?: ReactNode;
  className?: string;
};

export function Panel({ title, right, children, className }: PanelProps) {
  return (
    <section data-testid="panel" className={className}>
      {title ? <h3>{title}</h3> : null}
      {right ? <div>{right}</div> : null}
      {children}
    </section>
  );
}

type NoticeProps = {
  variant?: "info" | "warn" | "err";
  children?: ReactNode;
  className?: string;
};

export function Notice({ variant = "info", children, className }: NoticeProps) {
  return (
    <div data-testid="notice" data-variant={variant} className={className}>
      {children}
    </div>
  );
}

type TagProps = {
  children?: ReactNode;
  variant?: "default" | "ok" | "warn" | "err" | "stale";
  className?: string;
};

export function Tag({ children, variant = "default", className }: TagProps) {
  return (
    <span data-testid="tag" data-variant={variant} className={className}>
      {children}
    </span>
  );
}
