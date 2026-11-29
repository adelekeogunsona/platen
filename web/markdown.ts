import type { SyntaxNode } from "@lezer/common";
import { markdownLanguage } from "@codemirror/lang-markdown";
import { imageSource, linkTarget, type RenderContext } from "./lib/files";
import { escapeHTML, highlightBlock, loadLanguages, withLine } from "./lib/html";
import { allowedHTML, type HTMLAddresses } from "./lib/sanitize";

/** Turns a heading's text into the id that #links jump to. */
export function slug(text: string): string {
  return text
    .toLowerCase()
    .trim()
    .replace(/[^\p{L}\p{N}\s-]/gu, "")
    .replace(/\s+/g, "-");
}

/** Lucide's copy glyph, for copy buttons drawn outside Preact. */
export const copyIconSVG =
  '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/></svg>';

const marks = new Set(["EmphasisMark", "CodeMark", "LinkMark", "StrikethroughMark", "HeaderMark", "QuoteMark", "ListMark", "TaskMarker"]);
let entityDecoder: HTMLTextAreaElement | null = null;

function decodeEntity(raw: string): string {
  entityDecoder ??= document.createElement("textarea");
  entityDecoder.innerHTML = raw;
  return entityDecoder.value;
}

function textOf(node: SyntaxNode, doc: string, base = 0): string {
  return doc.slice(node.from - base, node.to - base);
}

/** How raw HTML in a rendered document reaches its links and images: the addresses this renderer wrote stay. */
function addresses(ctx: RenderContext): HTMLAddresses {
  const served = new Set(Object.values(ctx.images ?? {}));
  return {
    link: (href) => (href ? linkTarget(href, ctx) : ""),
    image: (src) => (served.has(src) ? src : imageSource(src, ctx)),
  };
}

/** Counts the calls of renderInline running, and notes raw HTML tags within the outermost. */
let inlineDepth = 0;
let inlineTags = false;

/** Renders the inline content of node: emphasis, code, links, images, raw HTML tags and plain text. */
export function renderInline(node: SyntaxNode, doc: string, ctx: RenderContext, from = node.from, to = node.to, base = 0): string {
  if (inlineDepth === 0) inlineTags = false;
  inlineDepth++;
  try {
    const out = renderInlineRun(node, doc, ctx, from, to, base);
    return inlineDepth === 1 && inlineTags ? allowedHTML(out, addresses(ctx)) : out;
  } finally {
    inlineDepth--;
  }
}

function renderInlineRun(node: SyntaxNode, doc: string, ctx: RenderContext, from: number, to: number, base: number): string {
  let out = "";
  let pos = from;
  const plain = (end: number) => {
    if (end > pos) out += escapeHTML(doc.slice(pos - base, end - base).replace(/\n[ \t]*(?:>[ \t]?)*/g, "\n"));
    pos = Math.max(pos, end);
  };
  for (let child = node.firstChild; child; child = child.nextSibling) {
    if (child.to <= from || child.from >= to) continue;
    plain(child.from);
    out += renderInlineNode(child, doc, ctx, base);
    pos = child.to;
  }
  plain(to);
  return out;
}

function inner(node: SyntaxNode, doc: string, ctx: RenderContext, base = 0): string {
  let from = node.from;
  let to = node.to;
  const first = node.firstChild;
  const last = node.lastChild;
  if (first && marks.has(first.name) && first.from === node.from) from = first.to;
  if (last && marks.has(last.name) && last.to === node.to && last !== first) to = last.from;
  return renderInline(node, doc, ctx, from, to, base);
}

function linkParts(node: SyntaxNode, doc: string, base = 0) {
  const labelMarks = node.getChildren("LinkMark");
  const url = node.getChild("URL");
  const open = labelMarks[0];
  const close = labelMarks[1];
  return {
    from: open ? open.to : node.from,
    to: close ? close.from : node.to,
    url: url ? textOf(url, doc, base) : "",
  };
}

function renderInlineNode(node: SyntaxNode, doc: string, ctx: RenderContext, base = 0): string {
  switch (node.name) {
    case "Emphasis":
      return `<em>${inner(node, doc, ctx, base)}</em>`;
    case "StrongEmphasis":
      return `<strong>${inner(node, doc, ctx, base)}</strong>`;
    case "Strikethrough":
      return `<del>${inner(node, doc, ctx, base)}</del>`;
    case "InlineCode": {
      const text = textOf(node, doc, base).replace(/^`+\s?|\s?`+$/g, "");
      return `<code>${escapeHTML(text)}</code>`;
    }
    case "Link": {
      const { from, to, url } = linkParts(node, doc, base);
      const href = linkTarget(url, ctx);
      return `<a href="${escapeHTML(href)}" title="${escapeHTML(url)}">${renderInline(node, doc, ctx, from, to, base)}</a>`;
    }
    case "Image": {
      const { from, to, url } = linkParts(node, doc, base);
      const src = imageSource(url, ctx);
      const alt = escapeHTML(doc.slice(from - base, to - base));
      return src ? `<img src="${escapeHTML(src)}" alt="${alt}" loading="lazy">` : `<span class="md-missing">${alt}</span>`;
    }
    case "Autolink":
    case "URL": {
      const url = textOf(node, doc, base).replace(/^<|>$/g, "");
      const href = /^www\./i.test(url) ? `https://${url}` : url;
      return `<a href="${escapeHTML(linkTarget(href, ctx))}">${escapeHTML(url)}</a>`;
    }
    case "HardBreak":
      return "<br>";
    case "Escape":
      return escapeHTML(textOf(node, doc, base).slice(1));
    case "Entity":
      return escapeHTML(decodeEntity(textOf(node, doc, base)));
    case "HTMLTag":
      inlineTags = true;
      return textOf(node, doc, base);
    case "Comment":
    case "ProcessingInstruction":
      return "";
    default:
      if (marks.has(node.name)) return "";
      return renderInline(node, doc, ctx, node.from, node.to, base);
  }
}

/** Loads the parsers for every fenced code block's language, so the preview can highlight them. */
export async function loadCodeLanguages(doc: string): Promise<void> {
  await loadLanguages(Array.from(doc.matchAll(/^\s*(?:```|~~~)\s*([\w+#.-]+)/gm), (m) => m[1]!));
}

function highlightedCode(code: string, info: string): string {
  return highlightBlock(code, info.trim().split(/\s+/)[0] ?? "");
}

function codeContent(node: SyntaxNode, doc: string): string {
  const texts = node.getChildren("CodeText");
  if (node.name === "FencedCode") return texts.map((t) => textOf(t, doc)).join("");
  return textOf(node, doc)
    .split("\n")
    .map((line) => line.replace(/^ {1,4}|^\t/, ""))
    .join("\n");
}

export function renderTable(node: SyntaxNode, doc: string, ctx: RenderContext, base = 0): string {
  const delimiter = node.getChildren("TableDelimiter").find((d) => /-/.test(textOf(d, doc, base)));
  const aligns = delimiter
    ? textOf(delimiter, doc, base)
        .replace(/^\s*\|/, "")
        .replace(/\|\s*$/, "")
        .split("|")
        .map((c) => {
          const cell = c.trim();
          return cell.startsWith(":") && cell.endsWith(":") ? "center" : cell.endsWith(":") ? "right" : "";
        })
    : [];
  const row = (r: SyntaxNode, tag: "th" | "td") =>
    `<tr>${r
      .getChildren("TableCell")
      .map((cell, i) => `<${tag}${aligns[i] ? ` style="text-align:${aligns[i]}"` : ""}>${renderInline(cell, doc, ctx, cell.from, cell.to, base)}</${tag}>`)
      .join("")}</tr>`;
  const header = node.getChild("TableHeader");
  const body = node.getChildren("TableRow");
  return `<table>${header ? `<thead>${row(header, "th")}</thead>` : ""}<tbody>${body.map((r) => row(r, "td")).join("")}</tbody></table>`;
}

function renderList(node: SyntaxNode, doc: string, ctx: RenderContext): string {
  const ordered = node.name === "OrderedList";
  const firstMark = node.firstChild?.getChild("ListMark");
  const start = ordered && firstMark ? parseInt(textOf(firstMark, doc), 10) : 1;
  const items = node.getChildren("ListItem").map((item) => {
    const task = item.getChild("Task");
    if (task) {
      const checked = /\[[xX]\]/.test(textOf(task.getChild("TaskMarker")!, doc));
      const rest = renderChildren(item, doc, ctx, ["ListMark", "Task"]);
      return `<li class="md-task" data-checked="${checked}"><span class="md-task-box" aria-hidden="true"></span><span>${renderInline(task, doc, ctx)}</span>${rest}</li>`;
    }
    return `<li>${renderChildren(item, doc, ctx, ["ListMark"], true)}</li>`;
  });
  const tag = ordered ? "ol" : "ul";
  return `<${tag}${ordered && start !== 1 ? ` start="${start}"` : ""}>${items.join("")}</${tag}>`;
}

function renderChildren(node: SyntaxNode, doc: string, ctx: RenderContext, skip: string[] = [], tight = false): string {
  let out = "";
  for (let child = node.firstChild; child; child = child.nextSibling) {
    if (skip.includes(child.name)) continue;
    out += tight && child.name === "Paragraph" ? renderInline(child, doc, ctx) : renderBlock(child, doc, ctx);
  }
  return out;
}

/** Renders the top-level blocks, each marked with its source line for scroll sync. */
function renderDocument(node: SyntaxNode, doc: string, ctx: RenderContext): string {
  let out = "";
  let line = 1;
  let pos = 0;
  for (let child = node.firstChild; child; child = child.nextSibling) {
    for (; pos < child.from; pos++) if (doc.charCodeAt(pos) === 10) line++;
    out += withLine(renderBlock(child, doc, ctx), line);
  }
  return out;
}

function renderBlock(node: SyntaxNode, doc: string, ctx: RenderContext): string {
  const name = node.name;
  const heading = /^(?:ATXHeading|SetextHeading)(\d)$/.exec(name);
  if (heading) {
    const level = heading[1];
    const html = renderInline(node, doc, ctx).trim();
    const id = slug(doc.slice(node.from, node.to).replace(/^#+\s*|\s*#+\s*$|\n[=-]+\s*$/g, ""));
    return `<h${level} id="${escapeHTML(id)}">${html}</h${level}>`;
  }
  switch (name) {
    case "Document":
      return renderDocument(node, doc, ctx);
    case "Paragraph":
      return `<p>${renderInline(node, doc, ctx)}</p>`;
    case "Blockquote":
      return `<blockquote>${renderChildren(node, doc, ctx, ["QuoteMark"])}</blockquote>`;
    case "BulletList":
    case "OrderedList":
      return renderList(node, doc, ctx);
    case "FencedCode":
    case "CodeBlock": {
      const info = node.getChild("CodeInfo");
      const lang = info ? textOf(info, doc) : "";
      const code = codeContent(node, doc).replace(/\n$/, "");
      return `<div class="md-code"><button type="button" class="md-copy" data-copy aria-label="Copy code" data-tip="Copy code">${copyIconSVG}</button><pre><code>${highlightedCode(code, lang)}</code></pre></div>`;
    }
    case "HorizontalRule":
      return "<hr>";
    case "Table":
      return renderTable(node, doc, ctx);
    case "HTMLBlock":
      return allowedHTML(textOf(node, doc), addresses(ctx));
    case "CommentBlock":
    case "ProcessingInstructionBlock":
      return "";
    case "LinkReference":
      return "";
    default:
      return renderChildren(node, doc, ctx);
  }
}

/** Renders Markdown to HTML built only from escaped text and tags this renderer writes. */
export function renderMarkdown(doc: string, ctx: RenderContext): string {
  return renderBlock(markdownLanguage.parser.parse(doc).topNode, doc, ctx);
}
