const blockedTags = new Set(["script", "iframe", "frame", "object", "embed", "applet", "base", "meta", "link", "form", "portal"]);
const urlAttributes = new Set(["href", "src", "xlink:href", "action", "formaction", "poster", "background", "data", "srcset"]);
const unsafeURL = /^\s*(javascript|data|file|vbscript):/i;

/**
 * Removes active content from DOM that renderers built from untrusted documents:
 * scripts and embeds, inline event handlers, and javascript:, data:, file: and
 * vbscript: URLs.
 */
export function sanitizeTree(root: Element | DocumentFragment): void {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT);
  const doomed: Element[] = [];
  for (let node = walker.nextNode() as Element | null; node; node = walker.nextNode() as Element | null) {
    if (blockedTags.has(node.localName.toLowerCase())) {
      doomed.push(node);
      continue;
    }
    for (const attr of Array.from(node.attributes)) {
      const name = attr.name.toLowerCase();
      if (name.startsWith("on")) node.removeAttribute(attr.name);
      else if (urlAttributes.has(name) && unsafeURL.test(attr.value)) {
        node.removeAttribute(attr.name);
      }
    }
  }
  for (const node of doomed) node.remove();
}

const allowedTags = new Set([
  "a", "abbr", "article", "aside", "b", "bdi", "bdo", "blockquote", "br", "caption", "center", "cite", "code", "col",
  "colgroup", "dd", "del", "details", "dfn", "div", "dl", "dt", "em", "figcaption", "figure", "footer", "h1", "h2", "h3",
  "h4", "h5", "h6", "header", "hr", "i", "img", "ins", "kbd", "li", "main", "mark", "nav", "ol", "p", "picture", "pre",
  "q", "rp", "rt", "ruby", "s", "samp", "section", "small", "span", "strike", "strong", "sub", "summary", "sup", "table",
  "tbody", "td", "tfoot", "th", "thead", "time", "tr", "tt", "u", "ul", "var", "wbr",
]);
const droppedTags = new Set(["script", "style", "template", "noscript", "iframe", "frame", "object", "embed", "applet", "head", "title", "meta", "link", "base", "form", "input", "button", "select", "textarea", "svg", "math", "audio", "video", "canvas", "portal"]);
const allowedAttributes = new Set(["align", "valign", "alt", "title", "width", "height", "colspan", "rowspan", "start", "type", "open", "dir", "lang", "id"]);

/** Where the links and images of raw HTML go: "" drops the address. */
export type HTMLAddresses = { link(href: string): string; image(src: string): string };

/**
 * Rebuilds raw HTML from a document from the elements of layout and text
 * that GitHub keeps, with their attributes of layout, links and images through
 * addresses, and class names starting "md-". Other elements keep their content;
 * scripts, styles, forms and embeds go with theirs.
 */
export function allowedHTML(raw: string, addresses: HTMLAddresses): string {
  const source = document.createElement("template");
  source.innerHTML = raw;
  const out = document.createElement("div");
  const copy = (from: Node, to: Node) => {
    for (const node of Array.from(from.childNodes)) {
      if (node.nodeType === Node.TEXT_NODE) {
        to.appendChild(document.createTextNode(node.textContent ?? ""));
        continue;
      }
      if (!(node instanceof Element)) continue;
      const tag = node.localName.toLowerCase();
      if (droppedTags.has(tag)) continue;
      if (!allowedTags.has(tag)) {
        copy(node, to);
        continue;
      }
      if (tag === "img") {
        const src = addresses.image(node.getAttribute("src") ?? "");
        if (!src) {
          const missing = document.createElement("span");
          missing.className = "md-missing";
          missing.textContent = node.getAttribute("alt") ?? "";
          to.appendChild(missing);
          continue;
        }
      }
      const el = document.createElement(tag);
      for (const attr of Array.from(node.attributes)) {
        const name = attr.name.toLowerCase();
        if (allowedAttributes.has(name)) el.setAttribute(name, attr.value);
        else if (name === "class" && /^md-[\w-]+$/.test(attr.value)) el.setAttribute(name, attr.value);
      }
      if (tag === "a") {
        const href = addresses.link(node.getAttribute("href") ?? "");
        if (href && !unsafeURL.test(href)) el.setAttribute("href", href);
      }
      if (tag === "img") el.setAttribute("src", addresses.image(node.getAttribute("src") ?? ""));
      copy(node, el);
      to.appendChild(el);
    }
  };
  copy(source.content, out);
  return out.innerHTML;
}
