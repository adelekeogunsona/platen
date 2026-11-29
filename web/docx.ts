import { renderAsync } from "docx-preview";
import { anchorScroll, endPrint, expose, fetchBytes, guard, preparePrint, send, wheelZoom } from "./lib/bridge";
import { sanitizeTree } from "./lib/sanitize";
import { style } from "./lib/page";

style();

document.body.innerHTML = `<div class="scroller"><div class="docx-host"></div></div>`;
const scroller = document.querySelector<HTMLElement>(".scroller")!;
const host = document.querySelector<HTMLElement>(".docx-host")!;
let sheets: HTMLElement[] = [];
let scale = 1;
let page = 0;

guard();

function report(): void {
  send({ kind: "state", page, pages: sheets.length, scale });
}

function zoomTo(next: number, x = scroller.clientWidth / 2, y = scroller.clientHeight / 2): void {
  const restore = anchorScroll(scroller, next / scale, x, y);
  scale = next;
  host.style.zoom = String(scale);
  restore();
  report();
}

/** The page under the top third of the window. */
function track(): void {
  const marker = scroller.getBoundingClientRect().top + scroller.clientHeight / 3;
  let first = 0;
  let last = sheets.length - 1;
  while (first < last) {
    const middle = (first + last) >> 1;
    if (sheets[middle]!.getBoundingClientRect().bottom > marker) last = middle;
    else first = middle + 1;
  }
  if (first !== page) {
    page = first;
    report();
  }
}

let frame = 0;
scroller.addEventListener("scroll", () => {
  if (!frame) frame = requestAnimationFrame(() => ((frame = 0), track()));
}, { passive: true });
wheelZoom(scroller, () => scale, (next, x, y) => zoomTo(next, x, y), 0.25, 4);

expose({
  async open(url: string) {
    try {
      host.replaceChildren();
      await renderAsync(await fetchBytes(url), host, undefined, {
        className: "docx",
        inWrapper: true,
        breakPages: true,
        ignoreLastRenderedPageBreak: true,
        renderHeaders: true,
        renderFooters: true,
        renderFootnotes: true,
        renderEndnotes: true,
        useBase64URL: false,
        experimental: true,
      });
      sanitizeTree(host);
      sheets = Array.from(host.querySelectorAll<HTMLElement>(".docx-wrapper > section.docx"));
      send({ kind: "ready" });
      report();
    } catch {
      send({ kind: "failed", message: "Platen could not read this document." });
    }
  },
  zoom(next: number) {
    zoomTo(Math.min(4, Math.max(0.25, next)));
  },
  /** Fits the first page to the window's width. */
  fit() {
    const sheet = sheets[0];
    const room = scroller.clientWidth - 48;
    zoomTo(sheet && room > 0 ? Math.min(2, room / sheet.offsetWidth) : 1);
  },
  print(scale: number) {
    return preparePrint(scale, (root) => {
      const copy = document.createElement("div");
      copy.className = "docx-host";
      for (const node of host.childNodes) copy.append(node.cloneNode(true));
      root.append(copy);
    });
  },
  endPrint,
});
