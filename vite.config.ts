import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

const entry = (name: string) => fileURLToPath(new URL(`./web/${name}.ts`, import.meta.url));

/**
 * Builds the script of each web page into internal/web/dist, which Go
 * embeds. Go serves the pages' HTML and Content Security Policy itself.
 */
export default defineConfig({
  root: "web",
  base: "/",
  publicDir: false,
  build: {
    target: "es2022",
    outDir: "../internal/web/dist",
    emptyOutDir: true,
    chunkSizeWarningLimit: 2048,
    modulePreload: false,
    rolldownOptions: {
      input: { docx: entry("docx"), pptx: entry("pptx"), tex: entry("tex"), print: entry("print") },
      output: { entryFileNames: "[name].js" },
    },
  },
});
