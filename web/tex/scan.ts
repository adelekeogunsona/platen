/** Text of a command argument and the index after it. */
export type Arg = { text: string; end: number };

/** A slice of a body and its offset in that body. */
export type Part = { text: string; offset: number };

const letter = /[A-Za-z@]/;

export function skipSpace(s: string, i: number): number {
  while (i < s.length && /\s/.test(s[i]!)) i++;
  return i;
}

/** Name of the command at s[i] === "\\": a run of letters, or one other character. */
export function commandAt(s: string, i: number): { name: string; end: number } {
  let j = i + 1;
  if (j >= s.length) return { name: "", end: j };
  if (!letter.test(s[j]!)) return { name: s[j]!, end: j + 1 };
  while (j < s.length && letter.test(s[j]!)) j++;
  return { name: s.slice(i + 1, j), end: j };
}

/** Index of the brace that closes the group opened at i, or the end of s. */
export function matchBrace(s: string, i: number): number {
  let depth = 0;
  for (let j = i; j < s.length; j++) {
    const c = s[j];
    if (c === "\\") j++;
    else if (c === "{") depth++;
    else if (c === "}" && --depth === 0) return j;
  }
  return s.length;
}

/** A braced group, or one token, read as a command argument. */
export function readArg(s: string, i: number): Arg {
  i = skipSpace(s, i);
  if (s[i] === "{") {
    const close = matchBrace(s, i);
    return { text: s.slice(i + 1, close), end: Math.min(s.length, close + 1) };
  }
  if (s[i] === "\\") {
    const { end } = commandAt(s, i);
    return { text: s.slice(i, end), end };
  }
  return { text: s[i] ?? "", end: Math.min(s.length, i + 1) };
}

/** An optional [argument], or null when the next token is not a bracket. */
export function readOptional(s: string, i: number): Arg | null {
  const j = skipSpace(s, i);
  if (s[j] !== "[") return null;
  let depth = 0;
  for (let k = j + 1; k < s.length; k++) {
    const c = s[k];
    if (c === "\\") k++;
    else if (c === "{") depth++;
    else if (c === "}") depth--;
    else if (c === "]" && depth === 0) return { text: s.slice(j + 1, k), end: k + 1 };
  }
  return null;
}

/** Where the body of an environment that starts at from ends, with nested environments of the same name skipped. */
export function findEnd(s: string, from: number, env: string): { bodyEnd: number; end: number } {
  const open = `\\begin{${env}}`;
  const close = `\\end{${env}}`;
  let depth = 1;
  let i = from;
  for (;;) {
    const c = s.indexOf(close, i);
    if (c < 0) return { bodyEnd: s.length, end: s.length };
    const o = s.indexOf(open, i);
    if (o >= 0 && o < c) {
      depth++;
      i = o + open.length;
      continue;
    }
    if (--depth === 0) return { bodyEnd: c, end: c + close.length };
    i = c + close.length;
  }
}

/** Index after the math that starts at s[i]: $...$, $$...$$, \(...\) or \[...\]. */
export function skipMath(s: string, i: number): number {
  const close = s.startsWith("$$", i) ? "$$" : s[i] === "$" ? "$" : s.startsWith("\\(", i) ? "\\)" : "\\]";
  for (let j = i + (close === "$" ? 1 : 2); j < s.length; j++) {
    if (s.startsWith(close, j)) return j + close.length;
    if (s[j] === "\\") j++;
  }
  return s.length;
}

/**
 * Splits s where at(s, i) finds a separator outside braces and nested
 * environments: \item in a list, \\ between table rows, & between cells.
 */
export function splitTop(s: string, at: (s: string, i: number) => number): Part[] {
  const parts: Part[] = [];
  let depth = 0;
  let envs = 0;
  let start = 0;
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c === "{") depth++;
    else if (c === "}") depth--;
    else if (s.startsWith("\\begin{", i)) envs++;
    else if (s.startsWith("\\end{", i)) envs--;
    if (depth === 0 && envs === 0) {
      const length = at(s, i);
      if (length > 0) {
        parts.push({ text: s.slice(start, i), offset: start });
        start = i + length;
        i = start - 1;
        continue;
      }
    }
    if (c === "\\") i++;
  }
  parts.push({ text: s.slice(start), offset: start });
  return parts;
}

/** Environments whose body is raw text: % and backslashes in them are content. */
export const rawEnvironments = new Set(["verbatim", "verbatim*", "Verbatim", "lstlisting", "minted", "comment"]);

/**
 * Blanks comments with spaces, so offsets and line numbers stay the same as
 * in the source. Raw environments and \verb keep their % characters.
 */
export function blankComments(src: string): string {
  const out: string[] = [];
  let copied = 0;
  for (let i = 0; i < src.length; i++) {
    const c = src[i];
    if (c === "\\") {
      if (src.startsWith("\\begin{", i)) {
        const close = src.indexOf("}", i);
        const env = src.slice(i + 7, close);
        if (close > 0 && rawEnvironments.has(env)) {
          i = findEnd(src, close + 1, env).end - 1;
          continue;
        }
      }
      if (src.startsWith("\\verb", i) && !letter.test(src[i + 5] ?? "")) {
        const at = src[i + 5] === "*" ? i + 6 : i + 5;
        const close = src.indexOf(src[at] ?? "", at + 1);
        i = close < 0 ? src.length : close;
        continue;
      }
      i++;
      continue;
    }
    if (c !== "%") continue;
    const eol = src.indexOf("\n", i);
    const end = eol < 0 ? src.length : eol;
    out.push(src.slice(copied, i), " ".repeat(end - i));
    copied = end;
    i = end - 1;
  }
  out.push(src.slice(copied));
  return out.join("");
}
