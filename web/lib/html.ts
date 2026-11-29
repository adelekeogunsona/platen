import type { Tree } from "@lezer/common";
import { classHighlighter, highlightCode } from "@lezer/highlight";
import { LanguageDescription } from "@codemirror/language";
import { languages } from "@codemirror/language-data";

const escapes: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
export const escapeHTML = (s: string) => s.replace(/[&<>"']/g, (c) => escapes[c]!);

/** Escaped code with tok-* spans from its syntax tree, or plain escaped code without a tree. */
export function highlightHTML(code: string, tree: Tree | null | undefined): string {
  if (!tree) return escapeHTML(code);
  let out = "";
  highlightCode(
    code,
    tree,
    classHighlighter,
    (text, classes) => (out += classes ? `<span class="${classes}">${escapeHTML(text)}</span>` : escapeHTML(text)),
    () => (out += "\n"),
  );
  return out;
}

/** Marks the first tag of a rendered block with the source line where the block starts. */
export function withLine(html: string, line: number): string {
  return html.replace(/^<([a-z][a-z0-9]*)/, `<$1 data-line="${line}"`);
}

/** The language of a code block, from a name such as "python" or "ts". */
export function codeLanguage(name: string): LanguageDescription | null {
  const id = name.trim();
  return id ? LanguageDescription.matchLanguageName(languages, id, true) : null;
}

/** The name of the language of a file, such as "Python" for main.py, or "" when no language matches. */
export function fileLanguage(path: string): string {
  return LanguageDescription.matchFilename(languages, path)?.name ?? "";
}

/** Loads the parsers of the named languages, so highlightBlock can use them. */
export async function loadLanguages(names: Iterable<string>): Promise<void> {
  await Promise.all(Array.from(new Set(names), (name) => codeLanguage(name)?.load().catch(() => {})));
}

/** Highlighted code in the named language, once its parser is loaded; plain escaped code before. */
export function highlightBlock(code: string, name: string): string {
  return highlightHTML(code, codeLanguage(name)?.support?.language.parser.parse(code));
}
