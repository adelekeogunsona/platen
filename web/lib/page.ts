import geist from "@fontsource-variable/geist/wght.css?inline";
import geistMono from "@fontsource-variable/geist-mono/wght.css?inline";
import serif from "@fontsource-variable/source-serif-4/wght.css?inline";
import serifItalic from "@fontsource-variable/source-serif-4/wght-italic.css?inline";
import documents from "../documents.css?inline";
import tokens from "../tokens.css?inline";

/** Puts the fonts, the design tokens, the document styles and css on the page. */
export function style(...css: string[]): void {
  const el = document.createElement("style");
  el.textContent = [geist, geistMono, serif, serifItalic, tokens, documents, ...css].join("\n");
  document.head.append(el);
}
