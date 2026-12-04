import { PptxViewer, RECOMMENDED_ZIP_LIMITS, type SlideHandle } from "@aiden0z/pptx-renderer";
import { anchorScroll, endPrint, expose, fetchBytes, guard, preparePrint, send, wheelZoom } from "./lib/bridge";
import { sanitizeTree } from "./lib/sanitize";
import { style } from "./lib/page";
import deck from "./pptx.css?inline";

style(deck);

const stagePadding = 40;

document.body.innerHTML = `<div class="deck"><nav class="rail" aria-label="Slides"></nav><div class="stage"><div class="stage-layer"><div class="slide"></div></div></div></div>`;
const rail = document.querySelector<HTMLElement>(".rail")!;
const stage = document.querySelector<HTMLElement>(".stage")!;
const host = document.querySelector<HTMLElement>(".slide")!;
let viewer: PptxViewer | null = null;
let slide = 0;
let scale = 1;
let fitted = true;
/** Counts the calls of open, so an open that a later one overtook stops. */
let opens = 0;
/** Settles when the running open ends. */
let opening: Promise<void> = Promise.resolve();
const thumbs: HTMLButtonElement[] = [];

guard();

function report(): void {
  send({ kind: "state", slide, slides: viewer?.slideCount ?? 0, scale, fitted, width: viewer?.slideWidth ?? 0, height: viewer?.slideHeight ?? 0 });
}

function fitScale(): number | null {
  if (!viewer?.slideWidth || !stage.clientWidth || !stage.clientHeight) return null;
  return Math.max(0.1, Math.min((stage.clientWidth - stagePadding * 2) / viewer.slideWidth, (stage.clientHeight - stagePadding * 2) / viewer.slideHeight));
}

async function zoomTo(next: number, x?: number, y?: number): Promise<void> {
  if (!viewer) return;
  const rect = stage.getBoundingClientRect();
  const restore = anchorScroll(stage, next / scale, x ?? rect.left + stage.clientWidth / 2, y ?? rect.top + stage.clientHeight / 2, stagePadding);
  scale = next;
  await viewer.setZoom(Math.round(scale * 100));
  restore();
  report();
}

function refit(): void {
  const next = fitted ? fitScale() : null;
  if (next !== null && next !== scale) void zoomTo(next);
}

new ResizeObserver(refit).observe(stage);
wheelZoom(stage, () => scale, (next, x, y) => ((fitted = false), void zoomTo(next, x, y)), 0.1, 4);

function select(index: number): void {
  thumbs[slide]?.setAttribute("aria-current", "false");
  slide = index;
  const row = thumbs[slide];
  row?.setAttribute("aria-current", "true");
  row?.scrollIntoView({ block: "nearest" });
  report();
}

function go(index: number): void {
  if (viewer) void viewer.goToSlide(Math.max(0, Math.min(index, viewer.slideCount - 1)));
}

/** One button per slide; each draws its slide once it scrolls into view. */
function buildRail(shown: PptxViewer): void {
  for (let i = 0; i < shown.slideCount; i++) {
    const row = document.createElement("button");
    row.type = "button";
    row.className = "thumb";
    row.setAttribute("aria-current", String(i === slide));
    row.innerHTML = `<span class="thumb-number">${i + 1}</span><span class="thumb-card"></span>`;
    const card = row.lastElementChild as HTMLElement;
    card.style.aspectRatio = `${shown.slideWidth} / ${shown.slideHeight}`;
    row.addEventListener("click", () => go(i));
    let handle: SlideHandle | null = null;
    const observer = new IntersectionObserver(([entry]) => {
      if (!entry?.isIntersecting || handle) return;
      handle = shown.renderThumbnailToContainer(i, card, { width: card.clientWidth });
      void handle?.ready?.then(() => sanitizeTree(card));
      observer.disconnect();
    });
    observer.observe(card);
    thumbs.push(row);
    rail.append(row);
  }
}

window.addEventListener("keydown", (event) => {
  if (!viewer || event.ctrlKey || event.metaKey || event.altKey) return;
  const step = ({ ArrowDown: 1, ArrowRight: 1, PageDown: 1, " ": 1, ArrowUp: -1, ArrowLeft: -1, PageUp: -1 } as Record<string, number>)[event.key];
  if (step) go(slide + step);
  else if (event.key === "Home") go(0);
  else if (event.key === "End") go(viewer.slideCount - 1);
  else return;
  event.preventDefault();
});

expose({
  async open(url: string) {
    const run = ++opens;
    const previous = opening;
    let finish = () => {};
    opening = new Promise((resolve) => (finish = resolve));
    // One open runs at a time, as every viewer draws into the same host.
    await previous;
    try {
      if (run !== opens) return;
      await show(url, run);
    } finally {
      finish();
    }
  },
  zoom(next: number) {
    fitted = false;
    void zoomTo(Math.min(4, Math.max(0.1, next)));
  },
  fit() {
    fitted = true;
    refit();
    report();
  },
  rail(show: boolean) {
    rail.hidden = !show;
  },
  go(index: number) {
    go(index);
  },
  print(scale: number) {
    return preparePrint(scale, printSlides);
  },
  endPrint,
});

/** Shows the presentation at url, unless open run is overtaken first. */
async function show(url: string, run: number): Promise<void> {
  let created: PptxViewer | null = null;
  try {
    viewer?.destroy();
    viewer = null;
    rail.replaceChildren();
    thumbs.length = 0;
    slide = 0;
    created = new PptxViewer(host, {
      fitMode: "none",
      zipLimits: RECOMMENDED_ZIP_LIMITS,
      externalMedia: "block",
      pdfjs: false,
      lazyMedia: true,
      lazySlides: true,
      onSlideChange: (index) => select(index),
      onSlideRendered: (_, el) => sanitizeTree(el),
    });
    await created.open(await fetchBytes(url), { renderMode: "slide" });
    if (run !== opens) return created.destroy();
    viewer = created;
    buildRail(created);
    send({ kind: "ready" });
    refit();
    report();
  } catch {
    created?.destroy();
    if (run === opens) send({ kind: "failed", message: "Platen could not read this presentation." });
  }
}

/** Every slide on its own sheet. */
async function printSlides(root: HTMLElement): Promise<void> {
  if (!viewer) return;
  for (let i = 0; i < viewer.slideCount; i++) {
    const sheet = document.createElement("div");
    sheet.className = "print-sheet slide";
    // A pixel shorter than the slide. WebKit lays print pages out in whole
    // CSS pixels and rounds the page height down, so on paper of the
    // slide's size a sheet as tall as the slide spills a blank page. The
    // sheet clips the slide's last pixel row.
    sheet.style.cssText = `position:relative;width:${viewer.slideWidth}px;height:${viewer.slideHeight - 1}px`;
    root.append(sheet);
    const handle = viewer.renderSlideToContainer(i, sheet, 1);
    await handle?.ready;
    sanitizeTree(sheet);
  }
}
