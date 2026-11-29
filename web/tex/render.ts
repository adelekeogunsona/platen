import temml from "temml";
import { linkTarget, resolvePath, type RenderContext } from "../lib/files";
import { escapeHTML, fileLanguage, highlightBlock, withLine } from "../lib/html";
import { renderAlgorithmic } from "./algorithm";
import { citeAuthors, formatEntry } from "./bibtex";
import { emptyProject, type Project } from "./project";
import { blankComments, commandAt, findEnd, rawEnvironments, readArg, readOptional, skipMath, skipSpace, splitTop, type Part } from "./scan";
import { accents, escapedChars, groupSwitches, silent, textStyles, textSymbols } from "./symbols";
import { formatNumber, formatQuantity, formatUnit } from "./units";

type Macro = { args: number; fallback: string | null; body: string };
/** What a \label names: its number and the kind of thing it numbers, such as Figure. */
type Label = { value: string; kind: string };
/** A theorem-like environment: its printed name, the counter it shares ("" when unnumbered), and the heading that resets it. */
type Theorem = { name: string; counter: string; within: string };
type Entry = { level: number; number: string; html: string; id: string };

const headings: Record<string, number> = { part: 1, chapter: 1, section: 2, subsection: 3, subsubsection: 4, paragraph: 5, subparagraph: 6 };
const numbered = ["chapter", "section", "subsection", "subsubsection"];
const blockCommands = new Set([
  ...Object.keys(headings), "begin", "maketitle", "titlepage", "par", "appendix", "input", "include", "subfile",
  "bibliography", "printbibliography", "tableofcontents", "listoffigures", "listoftables", "lstinputlisting", "inputminted",
  "verbatiminput",
]);
const mathEnvironments = new Set(["equation", "align", "gather", "multline", "alignat", "flalign", "eqnarray", "displaymath", "math"]);
const theoremNames: Record<string, string> = {
  theorem: "Theorem", lemma: "Lemma", corollary: "Corollary", proposition: "Proposition", definition: "Definition",
  example: "Example", remark: "Remark", note: "Note", claim: "Claim", conjecture: "Conjecture", exercise: "Exercise",
};
const rule = /\\(?:hline|toprule|midrule|bottomrule|cline\s*\{[^}]*\}|cmidrule(?:\([^)]*\))?\s*\{[^}]*\}|endhead|endfirsthead|endfoot|endlastfoot)/g;
const placeholder = /\u0001([a-zA-Z]+)\u0002([^\u0001\u0002]*)\u0002([^\u0001]*)\u0001/g;
const mark = (kind: string, key = "", note = "") => `\u0001${kind}\u0002${encodeURIComponent(key)}\u0002${encodeURIComponent(note)}\u0001`;
const drawings = new Set(["tikzpicture", "pgfpicture", "circuitikz", "tikzcd", "forest", "pspicture", "picture"]);
const plainCites = new Set(["cite", "citep", "parencite", "autocite", "footcite", "supercite", "citealp", "Cite", "Citep"]);
const textCites = new Set(["citet", "textcite", "Citet", "Textcite", "citealt"]);
const refs = new Set(["ref", "autoref", "cref", "Cref", "pageref", "eqref", "nameref", "vref"]);
/** Beamer commands whose overlay spec only picks the slides that show their argument. */
const overlays = new Set(["only", "onslide", "uncover", "visible", "invisible", "alt", "temporal", "action"]);

/** Width of a minipage or subfigure, such as 0.45\textwidth, in percent of the line. */
function widthPercent(text: string): number {
  const m = /^\s*([\d.]*)\s*\\(?:textwidth|linewidth|columnwidth|hsize)/.exec(text);
  return m ? Math.min(100, Math.round((Number(m[1]) || 1) * 100)) : 0;
}

/** A CSS color for an xcolor color: a name such as teal or red!60, or [HTML]{FF8800} and [rgb]{1,0.5,0}. */
function cssColor(model: string, value: string): string {
  const v = value.trim();
  const m = model.trim();
  if (m === "HTML" && /^[0-9A-Fa-f]{6}$/.test(v)) return `#${v}`;
  if (m === "rgb" || m === "RGB") {
    const parts = v.split(",").map((p) => Number(p.trim()));
    if (parts.length !== 3 || parts.some((p) => !Number.isFinite(p))) return "";
    const channels = m === "rgb" ? parts.map((p) => Math.round(Math.min(1, Math.max(0, p)) * 255)) : parts.map((p) => Math.min(255, Math.max(0, Math.round(p))));
    return `rgb(${channels.join(" ")})`;
  }
  if (m === "gray") {
    const g = Number(v);
    return Number.isFinite(g) ? `rgb(${Array(3).fill(Math.round(Math.min(1, Math.max(0, g)) * 255)).join(" ")})` : "";
  }
  const named = /^([A-Za-z]+)(?:!(\d{1,3}))?$/.exec(v);
  if (m || !named) return "";
  const mix = named[2] ? Math.min(100, Number(named[2])) : 100;
  return mix < 100 ? `color-mix(in srgb, ${named[1]!.toLowerCase()} ${mix}%, currentColor)` : named[1]!.toLowerCase();
}

const itemAt = (s: string, i: number) => (s.startsWith("\\item", i) && !/[A-Za-z]/.test(s[i + 5] ?? "") ? 5 : 0);
const bibitemAt = (s: string, i: number) => (s.startsWith("\\bibitem", i) && !/[A-Za-z]/.test(s[i + 8] ?? "") ? 8 : 0);
const rowAt = (s: string, i: number) => (s.startsWith("\\\\", i) ? 2 : s.startsWith("\\tabularnewline", i) ? 15 : 0);
const cellAt = (s: string, i: number) => (s[i] === "&" ? 1 : 0);

function slug(text: string): string {
  return text.toLowerCase().replace(/<[^>]*>/g, "").replace(/[^\p{L}\p{N}\s-]/gu, "").trim().replace(/\s+/g, "-");
}

/** Removes a single paragraph wrapper, so a short list item or cell reads as a line. */
function tight(html: string): string {
  const m = /^<p(?: data-line="\d+")?>([\s\S]*)<\/p>$/.exec(html);
  return m && !m[1]!.includes("</p>") ? m[1]! : html;
}

/**
 * Turns a LaTeX document into HTML: document structure, lists, tables,
 * figures, footnotes and references in HTML, and math in MathML from Temml.
 * Every piece of text is escaped; the HTML holds only tags this renderer writes.
 */
class TexRenderer {
  private readonly lineStarts: number[] = [0];
  private readonly textMacros = new Map<string, Macro>();
  private readonly mathMacros: Record<string, string> = {};
  private readonly theorems = new Map<string, Theorem>(Object.entries(theoremNames).map(([env, name]) => [env, { name, counter: env, within: "" }]));
  private readonly labels = new Map<string, Label>();
  private readonly cites = new Map<string, number>();
  private readonly footnotes: string[] = [];
  private readonly counters = new Map<string, number>();
  private readonly toc: Entry[] = [];
  private readonly floats: { kind: string; number: string; html: string; id: string }[] = [];
  private title = "";
  private authors = "";
  private institute = "";
  private date: string | null = null;
  private current = "";
  private currentKind = "";
  private appendix = false;
  private depth = 0;
  private includes = 0;
  private equationWithin = "";
  private listingLanguage = "";
  private sub: { figure: string; count: number } | null = null;
  private readonly chapters: boolean;
  private readonly beamer: boolean;
  private nociteAll = false;

  constructor(
    private readonly src: string,
    private readonly ctx: RenderContext,
    private readonly project: Project,
  ) {
    for (let i = src.indexOf("\n"); i >= 0; i = src.indexOf("\n", i + 1)) this.lineStarts.push(i + 1);
    this.chapters = /\\chapter\b/.test(src) || [...project.files.values()].some((text) => /\\chapter\b/.test(text));
    this.beamer = /\\documentclass\s*(?:\[[^\]]*\])?\s*\{beamer\}/.test(src);
  }

  render(): string {
    const begin = this.src.indexOf("\\begin{document}");
    let html: string;
    if (begin < 0) html = this.blocks(this.src, 0, true);
    else {
      this.inline(this.src.slice(0, begin));
      const from = begin + "\\begin{document}".length;
      const { bodyEnd } = findEnd(this.src, from, "document");
      html = this.blocks(this.src.slice(from, bodyEnd), from, true);
    }
    if (this.footnotes.length) {
      html += `<section class="tex-footnotes"><ol>${this.footnotes.map((note, i) => `<li id="fn-${i + 1}">${note}</li>`).join("")}</ol></section>`;
    }
    return html.replace(placeholder, (_, kind: string, key: string, note: string) => this.reference(kind, decodeURIComponent(key), decodeURIComponent(note)));
  }

  private lineAt(offset: number): number {
    let low = 0;
    let high = this.lineStarts.length - 1;
    while (low < high) {
      const mid = (low + high + 1) >> 1;
      if (this.lineStarts[mid]! <= offset) low = mid;
      else high = mid - 1;
    }
    return low + 1;
  }

  private count(name: string): number {
    const next = (this.counters.get(name) ?? 0) + 1;
    this.counters.set(name, next);
    return next;
  }

  private reference(kind: string, key: string, note: string): string {
    if (kind === "toc" || kind === "lof" || kind === "lot") return this.contents(kind);
    if (kind === "cite" || kind === "citet" || kind === "citeauthor" || kind === "citeyear") return this.citation(kind, key, note);
    if (kind === "hyperref") return `<a href="#${escapeHTML(key)}">${note}</a>`;
    if (key.includes(",")) {
      return key
        .split(",")
        .map((k) => k.trim())
        .filter(Boolean)
        .map((k, i) => this.reference(i ? (kind === "Cref" ? "cref" : kind === "autoref" ? "ref" : kind) : kind, k, note))
        .join(", ");
    }
    const label = this.labels.get(key);
    const value = escapeHTML(label?.value ?? "??");
    const number = kind === "eqref" || (label?.kind === "Equation" && kind !== "ref") ? `(${value})` : value;
    const named = (kind === "autoref" || kind === "Cref" || kind === "cref") && label?.kind;
    const text = named ? `${escapeHTML(kind === "cref" ? label.kind.toLowerCase() : label.kind)}&nbsp;${number}` : number;
    return `<a href="#${escapeHTML(key)}">${text}</a>`;
  }

  private citation(kind: string, keys: string, note: string): string {
    const list = keys.split(",").map((k) => k.trim()).filter(Boolean);
    const link = (id: string) => {
      const n = this.cites.get(id);
      return `<a href="#${escapeHTML(`cite-${id}`)}">${escapeHTML(n ? String(n) : "?")}</a>`;
    };
    const authors = (id: string) => {
      const entry = this.project.bib.get(id);
      return entry ? this.inline(citeAuthors(entry)).trim() : escapeHTML(id);
    };
    const tail = note ? `, ${this.inline(note).trim()}` : "";
    if (kind === "citeauthor") return list.map(authors).join(", ");
    if (kind === "citeyear") return list.map((id) => escapeHTML(this.project.bib.get(id)?.fields.year ?? "?")).join(", ");
    if (kind === "citet") return list.map((id) => `${authors(id)} [${link(id)}${tail}]`).join(", ");
    return `[${list.map(link).join(", ")}${tail}]`;
  }

  /** The table of contents, or the list of figures or tables, with links. */
  private contents(kind: string): string {
    if (kind === "toc") {
      const items = this.toc.map(
        (e) => `<li class="tex-toc-${Math.min(e.level, 4)}"><a href="#${escapeHTML(e.id)}">${e.number ? `<span class="tex-num">${escapeHTML(e.number)}</span>` : ""}${e.html}</a></li>`,
      );
      return `<nav class="tex-toc"><h2>Contents</h2><ol>${items.join("")}</ol></nav>`;
    }
    const want = kind === "lof" ? "Figure" : "Table";
    const items = this.floats.filter((f) => f.kind === want).map((f) => `<li><a href="#${escapeHTML(f.id)}"><span class="tex-num">${escapeHTML(f.number)}</span>${f.html}</a></li>`);
    return `<nav class="tex-toc"><h2>List of ${want === "Figure" ? "Figures" : "Tables"}</h2><ol>${items.join("")}</ol></nav>`;
  }

  /** The number of a heading level as LaTeX prints it: 2.3 for a subsection, B.1 in an appendix. */
  private sectionNumber(name: string): string {
    const index = numbered.indexOf(name);
    if (index < 0) return "";
    const first = this.chapters ? 0 : 1;
    const parts = numbered.slice(first, index + 1).map((n) => String(this.counters.get(n) ?? 0));
    if (this.appendix && parts.length) parts[0] = String.fromCharCode(64 + Number(parts[0]));
    return parts.join(".");
  }

  /** Steps a counter that a heading level resets, such as equations numbered within sections. */
  private countWithin(counter: string, within: string): string {
    if (!within) return String(this.count(counter));
    const prefix = this.sectionNumber(within);
    return `${prefix}.${this.count(`${counter}@${prefix}`)}`;
  }

  /** Numbers a .bib entry in the order the text first cites it. */
  private cited(key: string): void {
    if (key && this.project.bib.has(key) && !this.cites.has(key)) this.cites.set(key, this.cites.size + 1);
  }

  /** The index after a Beamer overlay spec such as <2->, or i when none follows. */
  private overlayEnd(s: string, i: number): number {
    const at = skipSpace(s, i);
    if (s[at] !== "<") return i;
    const close = s.indexOf(">", at);
    return close < 0 ? i : close + 1;
  }

  private setCurrent(value: string, kind: string): void {
    this.current = value;
    this.currentKind = kind;
  }

  // ---- Blocks ----

  /** Renders paragraphs and block commands; top-level blocks carry their source line. */
  private blocks(s: string, base: number, top: boolean): string {
    let out = "";
    let start = 0;
    const emit = (html: string, at: number) => {
      if (html) out += top ? withLine(html, this.lineAt(base + at)) : html;
    };
    const flush = (end: number) => {
      const text = s.slice(start, end);
      const lead = text.length - text.trimStart().length;
      const html = text.trim() ? this.inline(text).trim() : "";
      if (html) emit(`<p>${html}</p>`, start + lead);
    };
    let i = 0;
    while (i < s.length) {
      const c = s[i];
      if (c === "\n") {
        const blank = /\n[ \t]*\n\s*/y;
        blank.lastIndex = i;
        if (blank.test(s)) {
          flush(i);
          i = start = blank.lastIndex;
        } else i++;
      } else if (c === "{") {
        i = readArg(s, i).end;
      } else if (c === "$") {
        i = skipMath(s, i);
      } else if (c === "\\") {
        const { name, end } = commandAt(s, i);
        if (name === "[" || name === "(") i = skipMath(s, i);
        else if (name === "verb") i = this.verbEnd(s, end);
        else if (blockCommands.has(name)) {
          flush(i);
          const block = this.block(name, s, end, base);
          emit(block.html, i);
          i = start = block.end;
        } else i = end;
      } else i++;
    }
    flush(s.length);
    return out;
  }

  private block(name: string, s: string, end: number, base: number): { html: string; end: number } {
    if (name in headings) return this.heading(name, s, end);
    if (name === "maketitle" || name === "titlepage") return { html: this.titleBlock(), end };
    if (name === "input" || name === "include" || name === "subfile") return this.include(s, end, true);
    if (name === "bibliography" || name === "printbibliography") {
      const at = readOptional(s, end)?.end ?? end;
      return { html: this.references(), end: name === "bibliography" ? readArg(s, at).end : at };
    }
    if (name === "lstinputlisting" || name === "inputminted" || name === "verbatiminput") return this.listingFile(name, s, end);
    if (name === "tableofcontents") return { html: mark("toc"), end };
    if (name === "listoffigures") return { html: mark("lof"), end };
    if (name === "listoftables") return { html: mark("lot"), end };
    if (name === "appendix") {
      this.appendix = true;
      this.counters.set(this.chapters ? "chapter" : "section", 0);
      return { html: "", end };
    }
    if (name !== "begin") return { html: "", end };
    const env = readArg(s, end);
    const { bodyEnd, end: after } = findEnd(s, env.end, env.text);
    return { html: this.environment(env.text, s.slice(env.end, bodyEnd), base + env.end), end: after };
  }

  private heading(name: string, s: string, end: number): { html: string; end: number } {
    let i = end;
    const star = s[i] === "*";
    if (star) i++;
    const short = readOptional(s, i);
    const title = readArg(s, short ? short.end : i);
    const level = headings[name]!;
    let number = "";
    if (!star && numbered.includes(name)) {
      const index = numbered.indexOf(name);
      this.count(name);
      for (const deeper of numbered.slice(index + 1)) this.counters.set(deeper, 0);
      number = this.sectionNumber(name);
      const kind = name === "chapter" ? "Chapter" : this.appendix && index <= (this.chapters ? 0 : 1) ? "Appendix" : "Section";
      this.setCurrent(number, kind);
    }
    const html = this.inline(title.text).trim();
    const id = `${slug(html) || "section"}-${this.toc.length + 1}`;
    if (name !== "paragraph" && name !== "subparagraph") {
      this.toc.push({ level: this.chapters ? level : level - 1, number, html: short ? this.inline(short.text).trim() : html, id });
    }
    const prefix = number ? `<span class="tex-num">${escapeHTML(number)}</span> ` : "";
    return { html: `<h${level} id="${escapeHTML(id)}">${prefix}${html}</h${level}>`, end: title.end };
  }

  /** The blocks of an \input or \include file, or its definitions in the preamble. */
  private include(s: string, end: number, block: boolean): { html: string; end: number } {
    const arg = readArg(s, end);
    const name = arg.text.trim();
    const text = this.project.files.get(resolvePath(this.ctx.dir, /\.\w+$/.test(name) ? name : `${name}.tex`));
    if (text === undefined || this.includes >= 9) return { html: "", end: arg.end };
    this.includes++;
    const html = block ? `<div class="tex-include">${this.blocks(text, 0, false)}</div>` : this.inline(text);
    this.includes--;
    return { html, end: arg.end };
  }

  /** The code of an \lstinputlisting or \inputminted file, highlighted in its language. */
  private listingFile(name: string, s: string, end: number): { html: string; end: number } {
    const options = readOptional(s, end);
    let at = options?.end ?? end;
    let language = /\blanguage\s*=\s*\{?([\w+#-]+)/.exec(options?.text ?? "")?.[1] ?? "";
    if (name === "inputminted") {
      const lang = readArg(s, at);
      language = lang.text.trim();
      at = lang.end;
    }
    const file = readArg(s, at);
    const path = resolvePath(this.ctx.dir, file.text.trim());
    const code = this.project.listings.get(path);
    if (code === undefined) return { html: `<p><span class="md-missing">${escapeHTML(file.text.trim())}</span></p>`, end: file.end };
    const lang = name === "verbatiminput" ? "" : language || fileLanguage(path);
    return { html: this.codeBlock(code.replace(/\s+$/, ""), lang), end: file.end };
  }

  /** The bibliography of the .bib files: the cited entries in citation order, or every entry after \nocite{*}. */
  private references(): string {
    const keys = [...this.cites.keys()].filter((key) => this.project.bib.has(key));
    if (this.nociteAll) for (const key of this.project.bib.keys()) if (!keys.includes(key)) keys.push(key);
    keys.forEach((key, i) => this.cites.set(key, i + 1));
    if (!keys.length) return "";
    const entries = keys.map((key) => `<li id="${escapeHTML(`cite-${key}`)}">${this.inline(formatEntry(this.project.bib.get(key)!)).trim()}</li>`);
    return `<section class="tex-bibliography"><h2>${this.chapters ? "Bibliography" : "References"}</h2><ol>${entries.join("")}</ol></section>`;
  }

  private titleBlock(): string {
    if (!this.title && !this.authors) return "";
    const date = this.date ?? new Date().toLocaleDateString(undefined, { year: "numeric", month: "long", day: "numeric" });
    const authors = this.authors
      .split(/\\and\b/)
      .map((a) => this.inline(a).trim())
      .filter(Boolean);
    return `<header class="tex-title">${this.title ? `<h1>${this.inline(this.title).trim()}</h1>` : ""}${
      authors.length ? `<p class="tex-author">${authors.join('<span class="tex-and"></span>')}</p>` : ""
    }${this.institute ? `<p class="tex-date">${this.inline(this.institute).trim()}</p>` : ""}${date ? `<p class="tex-date">${this.inline(date).trim()}</p>` : ""}</header>`;
  }

  // ---- Environments ----

  private environment(env: string, body: string, base: number): string {
    const name = env.replace(/\*$/, "");
    if (rawEnvironments.has(env)) return env === "comment" ? "" : this.verbatim(env, body);
    if (mathEnvironments.has(name)) return this.displayMath(env, body);
    if (drawings.has(name)) return `<div class="tex-drawing">${name === "tikzcd" ? "Commutative diagram" : "TikZ drawing"}</div>`;
    if (this.beamer) {
      const overlay = /^\s*<[^>]*>/.exec(body);
      if (overlay) {
        body = body.slice(overlay[0].length);
        base += overlay[0].length;
      }
    }
    switch (name) {
      case "itemize":
      case "enumerate":
      case "description":
      case "inparaenum":
      case "compactitem":
      case "compactenum":
        return this.list(name === "compactitem" ? "itemize" : name === "itemize" || name === "description" ? name : "enumerate", body, base);
      case "quote":
      case "quotation":
      case "verse":
        return `<blockquote>${this.blocks(body, base, false)}</blockquote>`;
      case "center":
      case "flushleft":
      case "flushright":
        return `<div class="tex-${name}">${this.blocks(body, base, false)}</div>`;
      case "abstract":
        return `<div class="tex-abstract"><p class="tex-abstract-title">Abstract</p>${this.blocks(body, base, false)}</div>`;
      case "figure":
      case "table":
      case "algorithm":
      case "listing":
      case "wrapfigure":
      case "wraptable":
      case "sidewaysfigure":
      case "sidewaystable": {
        const placement = readOptional(body, 0);
        const from = name.startsWith("wrap") ? this.skipArgs(body, placement?.end ?? 0, 2) : (placement?.end ?? 0);
        const kind = /table/.test(name) ? "Table" : name === "algorithm" ? "Algorithm" : name === "listing" ? "Listing" : "Figure";
        return this.figure(kind, body.slice(from), base + from);
      }
      case "subfigure":
      case "subtable": {
        const pos = readOptional(body, 0);
        const width = readArg(body, pos?.end ?? 0);
        return this.subfigure(body.slice(width.end), base + width.end, widthPercent(width.text));
      }
      case "algorithmic":
        return renderAlgorithmic(body, (text) => this.inline(text));
      case "frame":
        return this.frame(body, base);
      case "block":
      case "alertblock":
      case "exampleblock": {
        const title = readArg(body, 0);
        return `<div class="tex-block tex-${name}"><p class="tex-block-title">${this.inline(title.text).trim()}</p>${this.blocks(body.slice(title.end), base + title.end, false)}</div>`;
      }
      case "columns":
        return `<div class="tex-columns">${this.blocks(body.replace(/^\s*\[[^\]]*\]/, ""), base, false)}</div>`;
      case "column": {
        const pos = readOptional(body, 0);
        const width = readArg(body, pos?.end ?? 0);
        const percent = widthPercent(width.text);
        return `<div class="tex-column"${percent ? ` style="flex-basis:${percent}%"` : ""}>${this.blocks(body.slice(width.end), base + width.end, false)}</div>`;
      }
      case "tabular":
      case "tabularx":
      case "tabulary":
      case "longtable":
      case "array":
        return this.table(env, body);
      case "thebibliography":
        return this.bibliography(body);
      case "proof": {
        const title = readOptional(body, 0);
        const head = title ? this.inline(title.text).trim() : "Proof";
        return `<div class="tex-proof"><p class="tex-theorem-head"><em>${head}.</em></p>${this.blocks(body.slice(title?.end ?? 0), base + (title?.end ?? 0), false)}<p class="tex-qed">∎</p></div>`;
      }
      case "minipage": {
        let at = 0;
        for (let opt = readOptional(body, at); opt; opt = readOptional(body, at)) at = opt.end;
        const width = readArg(body, at);
        const percent = widthPercent(width.text);
        return `<div class="tex-minipage"${percent ? ` style="width:${percent}%"` : ""}>${this.blocks(body.slice(width.end), base + width.end, false)}</div>`;
      }
      default: {
        const theorem = this.theorems.get(name);
        const title = readOptional(body, 0);
        const from = title?.end ?? 0;
        let head = theorem?.name ?? "";
        if (theorem?.counter && !env.endsWith("*")) {
          this.setCurrent(this.countWithin(`theorem:${theorem.counter}`, theorem.within), theorem.name);
          head += ` ${this.current}`;
        }
        const inner = this.blocks(body.slice(from), base + from, false);
        if (!theorem) return `<div>${inner}</div>`;
        const named = title ? ` (${this.inline(title.text).trim()})` : "";
        return `<div class="tex-theorem"><p class="tex-theorem-head"><strong>${escapeHTML(head)}</strong>${named}.</p>${inner}</div>`;
      }
    }
  }

  private verbatim(env: string, body: string): string {
    let code = body;
    let language = "";
    if (env === "lstlisting" || env === "minted") {
      const options = readOptional(code, 0);
      code = code.slice(options?.end ?? 0);
      language = /\blanguage\s*=\s*\{?([\w+#-]+)/.exec(options?.text ?? "")?.[1] ?? (env === "lstlisting" ? this.listingLanguage : "");
      if (env === "minted") {
        const lang = readArg(code, 0);
        language = lang.text.trim();
        code = code.slice(lang.end);
      }
    }
    return this.codeBlock(code.replace(/^[ \t]*\n/, "").replace(/\s+$/, ""), language);
  }

  private codeBlock(code: string, language: string): string {
    return `<pre><code>${language ? highlightBlock(code, language) : escapeHTML(code)}</code></pre>`;
  }

  private list(kind: string, body: string, base: number): string {
    const options = readOptional(body, 0);
    const style = /\\(alph|Alph|roman|Roman|arabic)\*/.exec(options?.text ?? "")?.[1];
    const listStyle = style ? ({ alph: "lower-alpha", Alph: "upper-alpha", roman: "lower-roman", Roman: "upper-roman", arabic: "decimal" } as Record<string, string>)[style] : "";
    const items = splitTop(body, itemAt).slice(1);
    const html = items.map((item: Part) => {
      if (this.beamer) item = { text: item.text.replace(/^\s*<[^>]*>/, (m) => " ".repeat(m.length)), offset: item.offset };
      const label = readOptional(item.text, 0);
      const from = label?.end ?? 0;
      const inner = tight(this.blocks(item.text.slice(from), base + item.offset + from, false).trim());
      const term = label ? this.inline(label.text).trim() : "";
      if (kind === "description") return `<dt>${term}</dt><dd>${inner}</dd>`;
      return term ? `<li class="tex-item"><span class="tex-item-label">${term}</span> ${inner}</li>` : `<li>${inner}</li>`;
    });
    const tag = kind === "description" ? "dl" : kind === "enumerate" ? "ol" : "ul";
    return `<${tag}${listStyle && tag === "ol" ? ` style="list-style-type:${listStyle}"` : ""}>${html.join("")}</${tag}>`;
  }

  private figure(kind: string, body: string, base: number): string {
    this.setCurrent(this.countWithin(kind, this.chapters ? "chapter" : ""), kind);
    const number = this.current;
    const id = `${kind.toLowerCase()}-${number}`;
    const outer = this.sub;
    this.sub = { figure: number, count: 0 };
    let caption = "";
    let captionFirst = false;
    let rest = body;
    const at = splitTop(body, (s, i) => (s.startsWith("\\caption", i) && !/[A-Za-z]/.test(s[i + 8] ?? "") ? 8 : 0));
    if (at.length > 1) {
      const from = at[1]!.offset;
      const short = readOptional(body, from);
      const text = readArg(body, short?.end ?? from);
      caption = this.inline(text.text).trim();
      captionFirst = !at[0]!.text.replace(/\\(?:centering|small|footnotesize)\b/g, "").trim();
      rest = body.slice(0, from - 8) + body.slice(text.end);
    }
    const figcaption = caption ? `<figcaption><span class="tex-num">${kind} ${number}.</span> ${caption}</figcaption>` : "";
    if (caption) this.floats.push({ kind, number, html: caption, id });
    const inner = `<div class="tex-figure-body">${this.blocks(rest, base, false)}</div>`;
    this.sub = outer;
    return `<figure id="${escapeHTML(id)}" class="tex-figure">${captionFirst || kind === "Table" || kind === "Algorithm" ? figcaption + inner : inner + figcaption}</figure>`;
  }

  /** A subfigure or subtable: its own caption, lettered (a), (b) within its figure. */
  private subfigure(body: string, base: number, percent: number): string {
    const outer = { value: this.current, kind: this.currentKind };
    const letter = this.subLetter();
    let caption = "";
    let rest = body;
    const at = splitTop(body, (s, i) => (s.startsWith("\\caption", i) && !/[A-Za-z]/.test(s[i + 8] ?? "") ? 8 : 0));
    if (at.length > 1) {
      const from = at[1]!.offset;
      const text = readArg(body, readOptional(body, from)?.end ?? from);
      caption = this.inline(text.text).trim();
      rest = body.slice(0, from - 8) + body.slice(text.end);
    }
    const inner = this.blocks(rest, base, false);
    this.setCurrent(outer.value, outer.kind);
    return `<figure class="tex-subfigure"${percent ? ` style="width:${percent}%"` : ""}>${inner}<figcaption>(${letter}) ${caption}</figcaption></figure>`;
  }

  private subLetter(): string {
    if (!this.sub) return "a";
    const letter = String.fromCharCode(97 + (this.sub.count++ % 26));
    this.setCurrent(`${this.sub.figure}${letter}`, this.currentKind);
    return letter;
  }

  /** A Beamer frame as a slide card, with its title. */
  private frame(body: string, base: number): string {
    let at = 0;
    for (let opt = readOptional(body, at); opt; opt = readOptional(body, at)) at = opt.end;
    let title = "";
    let subtitle = "";
    if (body[skipSpace(body, at)] === "{") {
      const t = readArg(body, at);
      title = t.text;
      at = t.end;
      if (body[skipSpace(body, at)] === "{") {
        const st = readArg(body, at);
        subtitle = st.text;
        at = st.end;
      }
    }
    let rest = body.slice(at);
    const offset = base + at;
    rest = rest.replace(/\\frametitle\s*(?:<[^>]*>)?\s*\{((?:[^{}]|\{[^{}]*\})*)\}/, (m, text: string) => {
      title = text;
      return " ".repeat(m.length);
    });
    rest = rest.replace(/\\framesubtitle\s*\{((?:[^{}]|\{[^{}]*\})*)\}/, (m, text: string) => {
      subtitle = text;
      return " ".repeat(m.length);
    });
    const head = title ? `<h2 class="tex-frame-title">${this.inline(title).trim()}</h2>` : "";
    const sub = subtitle ? `<p class="tex-frame-subtitle">${this.inline(subtitle).trim()}</p>` : "";
    return `<section class="tex-frame">${head}${sub}${this.blocks(rest, offset, false)}</section>`;
  }

  private table(env: string, body: string): string {
    let i = 0;
    const pos = readOptional(body, i);
    i = pos?.end ?? 0;
    if (env === "tabular*" || env === "tabularx" || env === "tabulary") i = readArg(body, i).end;
    const spec = readArg(body, i);
    const aligns = Array.from(spec.text.replace(/[@><!]\s*\{[^}]*\}|\{[^}]*\}|\|/g, "").matchAll(/[lcrpmbXLCRJ]/g), (m) =>
      ({ l: "left", c: "center", r: "right" })[m[0]] ?? "left",
    );
    const source = splitTop(body.slice(spec.end), rowAt).map((row) => row.text.replace(/^\s*\[[^\]]*\]/, ""));
    // A rule right after the first row marks that row as the header.
    const header = source.length > 2 && /^\s*\\(?:hline|midrule)\b/.test(source[1]!);
    const rows = source.map((text) => ({ text: text.replace(rule, "") })).filter((row) => row.text.trim());
    const cellsOf = (text: string, tag: "th" | "td") => {
      let column = 0;
      return splitTop(text, cellAt)
        .map((cell) => {
          const multi = /^\s*\\multicolumn\s*\{(\d+)\}/.exec(cell.text);
          let span = 1;
          let content = cell.text;
          let align = aligns[column] ?? "left";
          if (multi) {
            span = Number(multi[1]);
            const columnSpec = readArg(cell.text, multi[0].length);
            const inner = readArg(cell.text, columnSpec.end);
            align = /c/.test(columnSpec.text) ? "center" : /r/.test(columnSpec.text) ? "right" : "left";
            content = inner.text;
          }
          column += span;
          const attrs = `${span > 1 ? ` colspan="${span}"` : ""}${align !== "left" ? ` style="text-align:${align}"` : ""}`;
          return `<${tag}${attrs}>${tight(this.blocks(content, 0, false).trim())}</${tag}>`;
        })
        .join("");
    };
    const head = header && rows.length > 1 ? `<thead><tr>${cellsOf(rows[0]!.text, "th")}</tr></thead>` : "";
    const bodyRows = (header && rows.length > 1 ? rows.slice(1) : rows).map((row) => `<tr>${cellsOf(row.text, "td")}</tr>`).join("");
    return `<table>${head}<tbody>${bodyRows}</tbody></table>`;
  }

  private bibliography(body: string): string {
    const items = splitTop(body.slice(readArg(body, 0).end), bibitemAt).slice(1);
    const entries = items.map((item, index) => {
      const label = readOptional(item.text, 0);
      const key = readArg(item.text, label?.end ?? 0);
      this.cites.set(key.text.trim(), index + 1);
      return `<li id="${escapeHTML(`cite-${key.text.trim()}`)}">${this.inline(item.text.slice(key.end)).trim()}</li>`;
    });
    return `<section class="tex-bibliography"><h2>References</h2><ol>${entries.join("")}</ol></section>`;
  }

  // ---- Math ----

  private math(tex: string, display: boolean): string {
    try {
      return temml.renderToString(tex, { displayMode: display, throwOnError: false, trust: false, macros: this.mathMacros });
    } catch {
      return `<code class="tex-error">${escapeHTML(tex)}</code>`;
    }
  }

  /** Numbers the rows of an equation environment the way LaTeX does, so \ref and \eqref show the same numbers. */
  private displayMath(env: string, body: string): string {
    const name = env.replace(/\*$/, "");
    if (name === "math") return this.math(body, false);
    if (name === "displaymath") return `<div class="tex-math-block">${this.math(body, true)}</div>`;
    const counted = !env.endsWith("*");
    const single = name === "equation" || name === "multline";
    const rows = single ? [body] : splitTop(body, rowAt).map((r) => r.text);
    // Each numbered row gets an explicit \tag, so the numbers in the
    // preview are the ones \ref prints.
    if (rows.length > 1 && !rows[rows.length - 1]!.trim()) rows.pop();
    const tagged = rows.map((row) => {
      const tag = /\\tag\*?\s*\{([^}]*)\}/.exec(row);
      const skip = /\\(?:nonumber|notag)\b/.test(row) || !row.trim();
      const number = tag ? tag[1]! : counted && !skip ? this.countWithin("equation", this.equationWithin) : "";
      if (number) for (const m of row.matchAll(/\\label\s*\{([^}]*)\}/g)) this.labels.set(m[1]!.trim(), { value: number, kind: "Equation" });
      const clean = row.replace(/\\label\s*\{[^}]*\}/g, "").replace(/\\(?:nonumber|notag)\b/g, "");
      return number && !tag ? `${clean}\\tag{${number}}` : clean;
    });
    const base = name === "eqnarray" || name === "flalign" ? "align" : name;
    const known = `${base}*`;
    return `<div class="tex-math-block">${this.math(`\\begin{${known}}${tagged.join("\\\\")}\\end{${known}}`, true)}</div>`;
  }

  // ---- Inline text ----

  private verbEnd(s: string, end: number): number {
    const at = s[end] === "*" ? end + 1 : end;
    const close = s.indexOf(s[at] ?? "", at + 1);
    return close < 0 ? s.length : close + 1;
  }

  /** Renders running text: styles, symbols, math, links, footnotes and macros. */
  inline(s: string): string {
    let out = "";
    let i = 0;
    const plain = /[^\\${}~\-`'&\n]+/y;
    while (i < s.length) {
      plain.lastIndex = i;
      if (plain.test(s)) {
        out += escapeHTML(s.slice(i, plain.lastIndex));
        i = plain.lastIndex;
        continue;
      }
      const c = s[i]!;
      if (c === "\\") {
        const result = this.command(s, i);
        out += result.html;
        i = result.end;
      } else if (c === "$") {
        const end = skipMath(s, i);
        const display = s.startsWith("$$", i);
        const tex = s.slice(i + (display ? 2 : 1), end - (display ? 2 : 1));
        out += display ? `<span class="tex-math-block">${this.math(tex, true)}</span>` : this.math(tex, false);
        i = end;
      } else if (c === "{") {
        const group = readArg(s, i);
        out += this.group(group.text);
        i = group.end;
      } else if (c === "}") {
        i++;
      } else if (c === "~") {
        out += "&nbsp;";
        i++;
      } else if (c === "-") {
        const run = s.startsWith("---", i) ? 3 : s.startsWith("--", i) ? 2 : 1;
        out += run === 3 ? "—" : run === 2 ? "–" : "-";
        i += run;
      } else if (c === "`") {
        const double = s[i + 1] === "`";
        out += double ? "“" : "‘";
        i += double ? 2 : 1;
      } else if (c === "'") {
        const double = s[i + 1] === "'";
        out += double ? "”" : "’";
        i += double ? 2 : 1;
      } else {
        out += " ";
        i++;
      }
    }
    return out;
  }

  private group(text: string): string {
    const m = /^\s*\\([A-Za-z]+)/.exec(text);
    const wrap = m && groupSwitches[m[1]!];
    if (!wrap) return this.inline(text);
    return `${wrap[0]}${this.inline(text.slice(m[0].length))}${wrap[1]}`;
  }

  private skipArgs(s: string, i: number, count: number): number {
    let end = i;
    for (let n = 0; n < count; n++) {
      end = readOptional(s, end)?.end ?? end;
      end = readArg(s, end).end;
    }
    return end;
  }

  private command(s: string, i: number): { html: string; end: number } {
    const { name, end } = commandAt(s, i);
    if (!name) return { html: "", end };
    if (name === "\\") {
      let next = s[end] === "*" ? end + 1 : end;
      next = readOptional(s, next)?.end ?? next;
      return { html: "<br>", end: next };
    }
    if (escapedChars.has(name)) return { html: escapeHTML(name), end };
    if (name === " " || name === "\n") return { html: " ", end };
    if (name === "," || name === ";" || name === ":" || name === ">") return { html: " ", end };
    if (name === "-" || name === "@" || name === "/" || name === "!") return { html: "", end };
    if (name === "(" || name === "[") {
      const close = skipMath(s, i);
      const tex = s.slice(end, close - 2);
      return { html: name === "(" ? this.math(tex, false) : `<span class="tex-math-block">${this.math(tex, true)}</span>`, end: close };
    }
    if (name in accents) {
      const arg = readArg(s, end);
      const base = arg.text.startsWith("\\") ? (textSymbols[arg.text.slice(1)] ?? "") : arg.text;
      return { html: escapeHTML((base + accents[name]).normalize("NFC")), end: arg.end };
    }
    const macro = this.textMacros.get(name);
    if (macro && this.depth < 32) return this.expand(macro, s, end);
    const style = textStyles[name];
    if (style) {
      const arg = readArg(s, end);
      return { html: `${style[0]}${this.inline(arg.text)}${style[1]}`, end: arg.end };
    }
    const symbol = textSymbols[name];
    if (symbol !== undefined) {
      const after = s[end] === "{" && s[end + 1] === "}" ? end + 2 : /^[ \t]/.test(s[end] ?? "") ? skipSpace(s, end) : end;
      return { html: symbol, end: /^[A-Za-z]/.test(name) ? after : end };
    }
    return this.special(name, s, end);
  }

  private expand(macro: Macro, s: string, end: number): { html: string; end: number } {
    let body = macro.body;
    let at = end;
    for (let n = 1; n <= macro.args; n++) {
      let value: string;
      const optional = n === 1 && macro.fallback !== null ? readOptional(s, at) : null;
      if (n === 1 && macro.fallback !== null) {
        value = optional?.text ?? macro.fallback;
        at = optional?.end ?? at;
      } else {
        const arg = readArg(s, at);
        value = arg.text;
        at = arg.end;
      }
      body = body.split(`#${n}`).join(value);
    }
    this.depth++;
    const html = this.inline(body);
    this.depth--;
    return { html, end: at };
  }

  /** Commands with arguments of their own: links, references, definitions and images. */
  private special(name: string, s: string, end: number): { html: string; end: number } {
    const arg = () => readArg(s, end);
    if (refs.has(name)) {
      const key = readArg(s, s[end] === "*" ? end + 1 : end);
      const kind = name === "eqref" || name === "autoref" || name === "cref" || name === "Cref" ? name : "ref";
      return { html: mark(kind, key.text.trim()), end: key.end };
    }
    if (plainCites.has(name) || textCites.has(name)) {
      let at = s[end] === "*" ? end + 1 : end;
      let note = "";
      for (let opt = readOptional(s, at); opt; opt = readOptional(s, at)) {
        note = opt.text;
        at = opt.end;
      }
      const keys = readArg(s, at);
      for (const key of keys.text.split(",")) this.cited(key.trim());
      return { html: mark(textCites.has(name) ? "citet" : "cite", keys.text, note), end: keys.end };
    }
    if (this.beamer && overlays.has(name)) {
      const at = this.overlayEnd(s, end);
      if (s[skipSpace(s, at)] !== "{") return { html: "", end: at };
      const text = readArg(s, at);
      if (name === "alt") return { html: this.inline(text.text), end: readArg(s, text.end).end };
      return { html: name === "invisible" ? "" : this.inline(text.text), end: text.end };
    }
    switch (name) {
      case "href": {
        const url = readArg(s, end);
        const text = readArg(s, url.end);
        const href = linkTarget(url.text.replace(/\\([%#_&~])/g, "$1").trim(), this.ctx);
        return { html: `<a href="${escapeHTML(href)}">${this.inline(text.text)}</a>`, end: text.end };
      }
      case "url":
      case "nolinkurl": {
        const url = arg();
        const raw = url.text.replace(/\\([%#_&~])/g, "$1").trim();
        return { html: `<a href="${escapeHTML(linkTarget(raw, this.ctx))}">${escapeHTML(raw)}</a>`, end: url.end };
      }
      case "footnote":
      case "thanks": {
        const at = readOptional(s, end)?.end ?? end;
        const note = readArg(s, at);
        const n = this.footnotes.push(this.inline(note.text).trim());
        return { html: `<sup class="tex-fnref"><a href="#fn-${n}">${n}</a></sup>`, end: note.end };
      }
      case "label": {
        const key = arg();
        this.labels.set(key.text.trim(), { value: this.current, kind: this.currentKind });
        return { html: `<span id="${escapeHTML(key.text.trim())}"></span>`, end: key.end };
      }
      case "hyperref": {
        const target = readOptional(s, end);
        const text = readArg(s, target?.end ?? end);
        if (!target) return { html: this.inline(text.text), end: text.end };
        return { html: mark("hyperref", target.text.trim(), this.inline(text.text)), end: text.end };
      }
      case "texorpdfstring": {
        const tex = arg();
        return { html: this.inline(tex.text), end: readArg(s, tex.end).end };
      }
      case "nocite": {
        const keys = arg();
        for (const key of keys.text.split(",").map((k) => k.trim())) {
          if (key === "*") this.nociteAll = true;
          else this.cited(key);
        }
        return { html: "", end: keys.end };
      }
      case "citeauthor":
      case "citeyear": {
        const keys = readArg(s, s[end] === "*" ? end + 1 : end);
        for (const key of keys.text.split(",")) this.cited(key.trim());
        return { html: mark(name, keys.text), end: keys.end };
      }
      case "input":
      case "include":
      case "subfile":
        return this.include(s, end, false);
      case "institute": {
        const value = readArg(s, readOptional(s, end)?.end ?? end);
        this.institute = value.text;
        return { html: "", end: value.end };
      }
      case "numberwithin": {
        const counter = arg();
        const within = readArg(s, counter.end);
        if (counter.text.trim() === "equation") this.equationWithin = within.text.trim();
        return { html: "", end: within.end };
      }
      case "lstset": {
        const options = arg();
        this.listingLanguage = /\blanguage\s*=\s*\{?([\w+#-]+)/.exec(options.text)?.[1] ?? this.listingLanguage;
        return { html: "", end: options.end };
      }
      case "lstinline":
      case "mintinline": {
        let at = readOptional(s, end)?.end ?? end;
        let language = this.listingLanguage;
        if (name === "mintinline") {
          const lang = readArg(s, at);
          language = lang.text.trim();
          at = lang.end;
        }
        let code: string;
        let close: number;
        if (s[at] === "{") {
          const group = readArg(s, at);
          code = group.text;
          close = group.end;
        } else {
          close = this.verbEnd(s, at);
          code = s.slice(at + 1, close - 1);
        }
        return { html: `<code>${language ? highlightBlock(code, language) : escapeHTML(code)}</code>`, end: close };
      }
      case "Comment": {
        const text = arg();
        return { html: `<span class="tex-alg-comment">▷ ${this.inline(text.text).trim()}</span>`, end: text.end };
      }
      case "Call": {
        const fn = arg();
        const args = readArg(s, fn.end);
        return { html: `<span class="tex-sc">${this.inline(fn.text).trim()}</span>(${this.inline(args.text).trim()})`, end: args.end };
      }
      case "SI":
      case "qty": {
        const at = readOptional(s, end)?.end ?? end;
        const value = readArg(s, at);
        const unit = readArg(s, readOptional(s, value.end)?.end ?? value.end);
        return { html: formatQuantity(value.text, unit.text), end: unit.end };
      }
      case "si":
      case "unit": {
        const unit = readArg(s, readOptional(s, end)?.end ?? end);
        return { html: formatUnit(unit.text), end: unit.end };
      }
      case "num": {
        const value = readArg(s, readOptional(s, end)?.end ?? end);
        return { html: formatNumber(value.text), end: value.end };
      }
      case "ang": {
        const value = readArg(s, readOptional(s, end)?.end ?? end);
        const marks = ["°", "′", "″"];
        const parts = value.text.split(";").map((p, n) => (p.trim() ? `${formatNumber(p)}${marks[n] ?? ""}` : ""));
        return { html: parts.join(""), end: value.end };
      }
      case "SIrange":
      case "qtyrange":
      case "numrange": {
        const at = readOptional(s, end)?.end ?? end;
        const from = readArg(s, at);
        const to = readArg(s, from.end);
        if (name === "numrange") return { html: `${formatNumber(from.text)} to ${formatNumber(to.text)}`, end: to.end };
        const unit = readArg(s, to.end);
        return { html: `${formatQuantity(from.text, unit.text)} to ${formatQuantity(to.text, unit.text)}`, end: unit.end };
      }
      case "subfloat": {
        const outer = { value: this.current, kind: this.currentKind };
        const letter = this.subLetter();
        const caption = readOptional(s, end);
        const body = readArg(s, caption?.end ?? end);
        const html = `<figure class="tex-subfigure">${this.inline(body.text).trim()}<figcaption>(${letter}) ${caption ? this.inline(caption.text).trim() : ""}</figcaption></figure>`;
        this.setCurrent(outer.value, outer.kind);
        return { html, end: body.end };
      }
      case "alert":
      case "structure": {
        const text = readArg(s, this.overlayEnd(s, end));
        return { html: `<span class="tex-alert">${this.inline(text.text)}</span>`, end: text.end };
      }
      case "frametitle":
      case "framesubtitle": {
        const text = readArg(s, this.overlayEnd(s, end));
        return { html: `<strong>${this.inline(text.text).trim()}</strong>`, end: text.end };
      }
      case "textcolor":
      case "colorbox": {
        const model = readOptional(s, end);
        const color = readArg(s, model?.end ?? end);
        const text = readArg(s, color.end);
        const css = cssColor(model?.text ?? "", color.text);
        const html = this.inline(text.text);
        if (!css) return { html, end: text.end };
        const style = name === "colorbox" ? `background-color:${css}` : `color:${css}`;
        return { html: `<span style="${style}">${html}</span>`, end: text.end };
      }
      case "includegraphics": {
        const options = readOptional(s, s[end] === "*" ? end + 1 : end);
        const path = readArg(s, options?.end ?? end);
        return { html: this.image(path.text.trim(), options?.text ?? ""), end: path.end };
      }
      case "verb": {
        const close = this.verbEnd(s, end);
        const at = s[end] === "*" ? end + 1 : end;
        return { html: `<code>${escapeHTML(s.slice(at + 1, close - 1))}</code>`, end: close };
      }
      case "ensuremath": {
        const tex = arg();
        return { html: this.math(tex.text, false), end: tex.end };
      }
      case "today":
        return { html: escapeHTML(new Date().toLocaleDateString(undefined, { year: "numeric", month: "long", day: "numeric" })), end };
      case "title":
      case "author":
      case "date": {
        const at = readOptional(s, end)?.end ?? end;
        const value = readArg(s, at);
        if (name === "title") this.title = value.text;
        else if (name === "author") this.authors = value.text;
        else this.date = value.text;
        return { html: "", end: value.end };
      }
      case "newcommand":
      case "renewcommand":
      case "providecommand":
        return this.defineCommand(s, s[end] === "*" ? end + 1 : end);
      case "def":
        return this.defineDef(s, end);
      case "DeclareMathOperator": {
        const star = s[end] === "*";
        const macro = readArg(s, star ? end + 1 : end);
        const text = readArg(s, macro.end);
        this.mathMacros[macro.text.trim()] = `\\operatorname${star ? "*" : ""}{${text.text}}`;
        return { html: "", end: text.end };
      }
      case "newtheorem": {
        // \newtheorem{env}[shared]{Name}[within], or \newtheorem*{env}{Name} for an unnumbered one.
        const star = s[end] === "*";
        const env = readArg(s, star ? end + 1 : end);
        const shared = readOptional(s, env.end);
        const label = readArg(s, shared?.end ?? env.end);
        const within = shared ? null : readOptional(s, label.end);
        const key = env.text.trim();
        const parent = shared ? this.theorems.get(shared.text.trim()) : undefined;
        this.theorems.set(key, {
          name: label.text.trim(),
          counter: star ? "" : (parent?.counter ?? (shared?.text.trim() || key)),
          within: parent?.within ?? within?.text.trim() ?? "",
        });
        return { html: "", end: within?.end ?? label.end };
      }
      case "caption": {
        const text = readArg(s, readOptional(s, end)?.end ?? end);
        return { html: `<span class="tex-caption">${this.inline(text.text)}</span>`, end: text.end };
      }
      case "maketitle":
        return { html: this.titleBlock(), end };
    }
    if (name in silent) return { html: "", end: this.skipArgs(s, s[end] === "*" ? end + 1 : end, silent[name]!) };
    // An unknown command prints nothing; its braced arguments print as text.
    const star = s[end] === "*" ? end + 1 : end;
    return { html: "", end: readOptional(s, star)?.end ?? star };
  }

  private defineCommand(s: string, end: number): { html: string; end: number } {
    const nameArg = readArg(s, end);
    const count = readOptional(s, nameArg.end);
    const fallback = count ? readOptional(s, count.end) : null;
    const body = readArg(s, (fallback ?? count)?.end ?? nameArg.end);
    const key = nameArg.text.trim();
    const args = Number(count?.text ?? 0) || 0;
    this.textMacros.set(key.replace(/^\\/, ""), { args, fallback: fallback?.text ?? null, body: body.text });
    if (fallback === null) this.mathMacros[key] = body.text;
    return { html: "", end: body.end };
  }

  private defineDef(s: string, end: number): { html: string; end: number } {
    const nameArg = readArg(s, end);
    const brace = s.indexOf("{", nameArg.end);
    if (brace < 0) return { html: "", end: nameArg.end };
    const params = s.slice(nameArg.end, brace);
    const body = readArg(s, brace);
    const key = nameArg.text.trim();
    this.textMacros.set(key.replace(/^\\/, ""), { args: (params.match(/#\d/g) ?? []).length, fallback: null, body: body.text });
    this.mathMacros[key] = body.text;
    return { html: "", end: body.end };
  }

  private image(path: string, options: string): string {
    const src = this.project.images.get(path);
    if (!src) return `<span class="md-missing">${escapeHTML(path)}</span>`;
    const width = /(?:^|,)\s*width\s*=\s*([\d.]+)\s*\\(?:textwidth|linewidth|columnwidth)/.exec(options);
    const scale = /(?:^|,)\s*scale\s*=\s*([\d.]+)/.exec(options);
    const percent = width ? Number(width[1]) * 100 : scale ? Number(scale[1]) * 100 : 0;
    const style = percent > 0 ? ` style="width:${Math.min(100, Math.round(percent))}%"` : "";
    return `<img src="${escapeHTML(src)}" alt="${escapeHTML(path)}" loading="lazy"${style}>`;
  }
}

/** Renders a LaTeX source to HTML; top-level blocks carry data-line for scroll sync. */
export function renderTeX(src: string, ctx: RenderContext, project: Project = emptyProject()): string {
  return new TexRenderer(blankComments(src), ctx, project).render();
}
