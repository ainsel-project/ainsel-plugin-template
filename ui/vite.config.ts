import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

// The console loads this bundle as an ES module and provides React and the
// AInsel SDK itself, so those stay external (global-constraints: the UI bundle
// must not include them). One file, one entry: dist/index.js exports the page
// and the slot components named by the manifest.
export default defineConfig({
  plugins: [react()],
  build: {
    outDir: "dist",
    emptyOutDir: true,
    // Unminified: the template bundle is meant to be read, and the bundle
    // test asserts on its text.
    minify: false,
    lib: {
      entry: "src/index.tsx",
      formats: ["es"],
      fileName: () => "index.js",
    },
    rollupOptions: {
      external: ["react", "react-dom", "react/jsx-runtime", "@ainsel/plugin-sdk"],
    },
  },
  test: {
    environment: "jsdom",
  },
});
