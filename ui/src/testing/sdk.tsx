// Stand-in for the console's copy of `@ainsel/plugin-sdk`, installed from npm
// for the types but never run here. What it stands in for, and how far, is
// worth naming:
//
// The real `usePluginContext` reads the context the console puts around a
// plugin page or slot, and the real primitives render the components the console
// registers with `registerHost` at startup. A component test has neither, so
// this module answers for both: it hands back a context whose `api` is a mock
// the test decides the answers of, and it renders the primitives as plain
// markup. Each mock takes exactly the props its console counterpart takes — a
// component passing a prop the console ignores (a `className` on `Notice`,
// say) fails here rather than in production — and reproduces the `role` the
// real `Notice` sets, because that one is observable to tests and screen
// readers alike. The mocks carry no classes of their own even where the real
// primitives do (`panel`, `notice-err`): those classes are the console's to
// name, and leaving them out keeps an assertion about the classes a component
// emits testing that component and nothing else.
//
// The `data-testid` and `data-variant` attributes below are the mock's own
// hooks for finding a rendered primitive and reading its variant; the real
// primitives carry neither.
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

// The one place the mock is stricter than the console: the real primitives
// forward their props to the registered host component, which drops the ones it
// does not name — silently, in production. Here an unnamed prop throws, so a
// component passing one (a `className` on `Notice`, say) fails its test instead
// of quietly rendering nothing with it.
function checkProps(
  name: string,
  props: object,
  taken: readonly string[],
): void {
  const extra = Object.keys(props).filter((prop) => !taken.includes(prop));
  if (extra.length > 0) {
    throw new Error(`${name} takes no ${extra.join(", ")} — the console drops it`);
  }
}

type PanelProps = {
  title?: string;
  right?: ReactNode;
  children: ReactNode;
  className?: string;
};

export function Panel(props: PanelProps) {
  checkProps("Panel", props, ["title", "right", "children", "className"]);
  const { title, right, children, className } = props;
  return (
    <section data-testid="panel" className={className}>
      {title ? <h3>{title}</h3> : null}
      {right ? <div>{right}</div> : null}
      {children}
    </section>
  );
}

// The props the real Notice takes — variant and children, nothing else — and
// the role it derives from the variant: a calm info is a status, a warn or an
// err announces itself as an alert.
const NOTICE_ROLE: Record<"info" | "warn" | "err", "status" | "alert"> = {
  info: "status",
  warn: "alert",
  err: "alert",
};

type NoticeProps = {
  variant?: "info" | "warn" | "err";
  children: ReactNode;
};

export function Notice(props: NoticeProps) {
  checkProps("Notice", props, ["variant", "children"]);
  const { variant = "info", children } = props;
  return (
    <div data-testid="notice" data-variant={variant} role={NOTICE_ROLE[variant]}>
      {children}
    </div>
  );
}

type TagProps = {
  children: ReactNode;
  variant?: "default" | "ok" | "warn" | "err" | "stale";
  solid?: boolean;
  className?: string;
};

export function Tag(props: TagProps) {
  checkProps("Tag", props, ["children", "variant", "solid", "className"]);
  const { children, variant = "default", className } = props;
  return (
    <span data-testid="tag" data-variant={variant} className={className}>
      {children}
    </span>
  );
}

// The layout classes the console publishes for plugin pages (docs/writing-a-plugin.md,
// "CSS"). They are the one set of unprefixed classes a page may emit. This is a
// hand-copied mirror of `frontend/src/design/primitives.css` in the ainsel repo,
// as of the console layout-class work (ainsel-project/ainsel#398, gap scale in
// #399) — not of the `cc0738c` this repo's README pins, which predates them.
// Re-check against that file when the console's list changes: a class renamed
// upstream stays allowed here until someone does.
export const CONSOLE_LAYOUT = new Set([
  "stack",
  "cluster",
  "card-grid",
  "gap-xs",
  "gap-sm",
  "gap-lg",
  "between",
  "end",
  "top",
  "stretch",
  "measure",
  "self-start",
  "flush",
  "grow",
  "wide",
  "text-link",
  "text-muted",
  "text-sm",
  "text-mono",
  "text-strong",
  "text-break",
]);
