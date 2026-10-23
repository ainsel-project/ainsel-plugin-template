/** @vitest-environment node */
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { build } from "vite";

// The bundle the console loads is ui/dist/index.js. This test builds it with
// the same config `pnpm build` uses, so the two can never drift apart.
// `emptyOutDir` clears dist, so the tracked dist/.gitkeep is restored in
// afterAll exactly as the postbuild script does for `pnpm build`.
const uiRoot = fileURLToPath(new URL("..", import.meta.url));
const distDir = join(uiRoot, "dist");
const bundlePath = join(distDir, "index.js");

beforeAll(async () => {
  // The `vite build` CLI runs with NODE_ENV=production (vite sets it when
  // unset), which is what makes the JSX transform use the production runtime
  // and keep `react/jsx-runtime` a bare external import. Vitest runs with
  // NODE_ENV=test, so set it for the duration of this build — otherwise the
  // test would build a different bundle than `pnpm build` ships.
  const prevNodeEnv = process.env.NODE_ENV;
  process.env.NODE_ENV = "production";
  try {
    await build({ root: uiRoot, logLevel: "silent" });
  } finally {
    if (prevNodeEnv === undefined) delete process.env.NODE_ENV;
    else process.env.NODE_ENV = prevNodeEnv;
  }
}, 120_000);

afterAll(() => {
  writeFileSync(join(distDir, ".gitkeep"), "");
});

function bundle(): string {
  return readFileSync(bundlePath, "utf8");
}

// The specifiers the console's import map answers (global-constraints): the
// bundle names them and never contains them. `react-dom/client` belongs with
// `react-dom` — a two-level path that is not declared external gets its own
// copy of the renderer, which is exactly the single-renderer rule breaking.
const consoleSpecifiers = [
  "react",
  "react-dom",
  "react-dom/client",
  "react/jsx-runtime",
  "@ainsel/plugin-sdk",
];

// The module specifiers of the built bundle: every `from "…"` it carries, plus
// a bare side-effect `import "…"`. What the bundle imports is the observable
// part of what it does not ship.
function importSpecifiers(source: string): string[] {
  const specifiers = [
    ...source.matchAll(/\bfrom\s*["']([^"']+)["']/g),
    ...source.matchAll(/\bimport\s*["']([^"']+)["']/g),
  ];
  return [...new Set(specifiers.map((match) => match[1]))];
}

// Whether the ES bundle exports `name`: either in a trailing
// `export { ... }` statement (honouring `local as exported` renames) or
// inline on the declaration itself.
function hasExport(source: string, name: string): boolean {
  if (
    new RegExp(`export\\s+(?:async\\s+)?(?:function|const|let|var|class)\\s+${name}\\b`).test(
      source,
    )
  ) {
    return true;
  }
  return [...source.matchAll(/export\s*\{([^}]*)\}/g)].some((statement) =>
    statement[1]
      .split(",")
      .some((specifier) => {
        const parts = specifier.trim().split(/\s+as\s+/);
        return parts[parts.length - 1] === name;
      }),
  );
}

describe("dist/index.js", () => {
  it("is built as a single ES file", () => {
    expect(existsSync(bundlePath)).toBe(true);
  });

  it("keeps react and react/jsx-runtime as bare external imports", () => {
    // The console provides React; shipping a second copy would break the
    // single-renderer rule, so the bundle must only import them, never
    // contain them.
    const source = bundle();
    expect(source).toMatch(/\bimport\b[^;]*from\s*["']react["']/);
    expect(source).toMatch(/\bimport\b[^;]*from\s*["']react\/jsx-runtime["']/);
  });

  it("exports the page and the agent panel by name", () => {
    const source = bundle();
    expect(hasExport(source, "HelloPage")).toBe(true);
    expect(hasExport(source, "HelloAgentPanel")).toBe(true);
  });

  it("names no console module beyond the five the import map answers", () => {
    // A subpath of one of them (`react-dom/server`, `@ainsel/plugin-sdk/…`) is a
    // module the console's import map has no entry for, so it would load a second
    // copy of the renderer instead of the shared one.
    for (const specifier of importSpecifiers(bundle())) {
      expect(consoleSpecifiers).toContain(specifier);
    }
  });

  it("contains no bundled copy of any of the five", () => {
    // Markers of the modules' own source: production-bundle filenames, React's
    // private internals objects, the renderer entry the console calls, and the
    // SDK hook a bundled SDK would define. None may appear while the five stay
    // external — including @ainsel/plugin-sdk, which the UI does not import yet
    // (issue #2) and so must not contain either.
    const source = bundle();
    expect(source).not.toContain("react.production");
    expect(source).not.toContain("react-dom.production");
    expect(source).not.toContain("__CLIENT_INTERNALS_DO_NOT_USE");
    expect(source).not.toContain("__SECRET_INTERNALS");
    expect(source).not.toContain("createRoot");
    expect(source).not.toContain("usePluginContext");
  });
});
