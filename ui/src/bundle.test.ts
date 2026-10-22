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

  it("contains no React internals", () => {
    // Markers of bundled React source or React's private internals; none of
    // them may appear while react stays external.
    const source = bundle();
    expect(source).not.toContain("react.production");
    expect(source).not.toContain("__CLIENT_INTERNALS_DO_NOT_USE");
    expect(source).not.toContain("__SECRET_INTERNALS");
  });
});
