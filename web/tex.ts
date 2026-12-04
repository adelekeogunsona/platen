import { endPrint, expose, guard, preparePrint, send } from "./lib/bridge";
import { fileLanguage, loadLanguages } from "./lib/html";
import { decodePath } from "./lib/files";
import { parseBib } from "./tex/bibtex";
import { emptyProject, type Project } from "./tex/project";
import { renderTeX } from "./tex/render";
import { style } from "./lib/page";

style();

/** What Go reads on disk for a render: see Project. */
type Files = {
  dir: string;
  files: Record<string, string>;
  bibs: string[];
  listings: Record<string, string>;
  images: Record<string, string>;
  missing: string[];
};

/** Space kept above the block that lines up with the editor's top line. */
const leadPx = 24;

document.body.style.background = "var(--color-paper)";
document.body.innerHTML = `<div class="scroller"><article class="md-prose tex-prose" style="box-sizing:border-box;width:100%;max-width:calc(var(--container-prose) + 48px);margin:0 auto;padding:40px 24px 64px;user-select:text"></article></div>`;
const scroller = document.querySelector<HTMLElement>(".scroller")!;
const article = document.querySelector<HTMLElement>("article")!;
let source = "";
let dir = "";
let project: Project = emptyProject();
let lines = 1;

guard();

const listingLanguages = /(?:\blanguage\s*=\s*\{?([\w+#-]+)|\\begin\{minted\}\s*(?:\[[^\]]*\])?\s*\{([\w+#-]+)\}|\\mintinline\s*\{([\w+#-]+)\}|\\(?:inputminted)\s*(?:\[[^\]]*\])?\s*\{([\w+#-]+)\})/g;

function toProject(f: Files): Project {
  const p = emptyProject();
  for (const [path, text] of Object.entries(f.files)) p.files.set(path, text);
  for (const [path, text] of Object.entries(f.listings)) p.listings.set(path, text);
  for (const [name, url] of Object.entries(f.images)) p.images.set(name, url);
  for (const text of f.bibs) parseBib(text, p.bib);
  for (const path of f.missing) p.missing.add(path);
  return p;
}

/** Loads the parsers of the languages that the document's listings name. */
function languages(src: string, p: Project): Promise<void> {
  const all = [src, ...p.files.values()].join("\n");
  const names = Array.from(all.matchAll(listingLanguages), (m) => m[1] ?? m[2] ?? m[3] ?? m[4] ?? "");
  names.push(...Array.from(p.listings.keys(), fileLanguage));
  return loadLanguages(names.filter(Boolean));
}

function draw(): void {
  article.innerHTML = renderTeX(source, { dir }, project);
}

type Anchor = { line: number; top: number };

function anchors(): Anchor[] {
  const list: Anchor[] = [{ line: 0, top: 0 }];
  for (const block of article.querySelectorAll<HTMLElement>("[data-line]")) {
    const line = Number(block.dataset.line) - 1;
    if (line > list[list.length - 1]!.line) list.push({ line, top: Math.max(0, block.offsetTop - leadPx) });
  }
  list.push({ line: lines, top: scroller.scrollHeight - scroller.clientHeight });
  return list;
}

article.addEventListener("click", (event) => {
  const target = event.target as Element;
  const copy = target.closest("[data-copy]");
  if (copy) {
    send({ kind: "copy", text: copy.parentElement?.querySelector("code")?.textContent ?? "" });
    return;
  }
  const href = target.closest("a")?.getAttribute("href");
  if (href?.startsWith("#")) {
    event.preventDefault();
    article.querySelector(`[id="${CSS.escape(decodePath(href.slice(1)))}"]`)?.scrollIntoView({ behavior: "smooth" });
  }
});

article.addEventListener("dblclick", (event) => {
  const block = (event.target as Element).closest<HTMLElement>("[data-line]");
  if (!block) return;
  window.getSelection()?.removeAllRanges();
  send({ kind: "locate", line: Number(block.dataset.line) });
});

expose({
  /** Renders src, the text of a document in folder d, with the files it names. */
  async render(src: string, files: Files) {
    source = src;
    dir = files.dir;
    project = toProject(files);
    lines = src.split("\n").length;
    draw();
    send({ kind: "ready" });
    await languages(src, project);
    if (source === src) draw();
  },
  zoom(scale: number) {
    article.style.setProperty("--doc-zoom", String(scale));
  },
  /**
   * Scrolls with the editor: line is the editor's top line, counted from 0
   * with its fraction; end is true when the editor is at its bottom.
   */
  sync(line: number, end: boolean) {
    if (end) {
      scroller.scrollTop = scroller.scrollHeight;
      return;
    }
    const list = anchors();
    let i = 0;
    while (i < list.length - 2 && list[i + 1]!.line <= line) i++;
    const from = list[i]!;
    const to = list[i + 1]!;
    const t = to.line > from.line ? (line - from.line) / (to.line - from.line) : 0;
    scroller.scrollTop = from.top + (to.top - from.top) * Math.min(1, Math.max(0, t));
  },
  /** Scrolls the block of a source line, counted from 1, into view. */
  reveal(line: number) {
    let best: HTMLElement | null = null;
    for (const block of article.querySelectorAll<HTMLElement>("[data-line]")) {
      if (Number(block.dataset.line) > line) break;
      best = block;
    }
    best?.scrollIntoView({ block: "start", behavior: "smooth" });
  },
  print(scale: number) {
    return preparePrint(scale, (root) => {
      const copy = document.createElement("article");
      copy.className = "md-prose tex-prose";
      copy.innerHTML = article.innerHTML;
      root.append(copy);
    });
  },
  endPrint,
});
