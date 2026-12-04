/**
 * The page side of a Platen web view. Pages keep the messages that tell
 * Platen what happens, and change the document title when some wait. Go
 * sees WebKit's title event and takes them with platenMessages. Go calls the
 * functions pages put on window.platen.
 */

export type Message =
  | { kind: "ready" }
  | { kind: "failed"; message: string }
  | { kind: "link"; href: string }
  | { kind: "copy"; text: string }
  | { kind: "locate"; line: number }
  | { kind: "state"; [key: string]: unknown };

let sequence = 0;
let queue: Message[] = [];

/** Keeps message for Platen, and changes the title once the task ends. */
export function send(message: Message): void {
  if (!queue.length) queueMicrotask(() => (document.title = String(++sequence)));
  queue.push(message);
}

/** Gives Platen the waiting messages as a JSON list. */
(window as unknown as { platenMessages: () => string }).platenMessages = () => {
  const taken = JSON.stringify(queue);
  queue = [];
  return taken;
};

/** Puts the page's functions on window.platen for Go to call. */
export function expose(api: Record<string, (...args: never[]) => unknown>): void {
  (window as unknown as { platen: typeof api }).platen = api;
}

/**
 * Keeps the page on its document: web links go to Platen, which opens them
 * in the system browser; other navigation is blocked.
 */
export function guard(): void {
  const onClick = (event: MouseEvent) => {
    if (event.button > 1) return;
    const anchor = (event.target as Element | null)?.closest?.("a[href], a[*|href]");
    if (!anchor) return;
    const href = anchor.getAttribute("href") ?? anchor.getAttributeNS("http://www.w3.org/1999/xlink", "href") ?? "";
    if (href.startsWith("#")) return;
    event.preventDefault();
    if (/^https?:\/\//i.test(href)) send({ kind: "link", href });
  };
  document.addEventListener("click", onClick, true);
  document.addEventListener("auxclick", onClick, true);
}

/**
 * Ctrl and the wheel, or a pinch, zoom: commit gets the zoom asked for and
 * the client point to keep still, once per wheel notch.
 */
export function wheelZoom(el: HTMLElement, scale: () => number, commit: (next: number, x: number, y: number) => void, min = 0.1, max = 4): void {
  el.addEventListener(
    "wheel",
    (event) => {
      if (!event.ctrlKey && !event.metaKey) return;
      event.preventDefault();
      const next = Math.min(max, Math.max(min, scale() * Math.exp(-event.deltaY * 0.005)));
      commit(Math.round(next * 100) / 100, event.clientX, event.clientY);
    },
    { passive: false },
  );
}

/** The bytes of a document that Go serves to the page. */
export async function fetchBytes(url: string): Promise<Uint8Array> {
  const res = await fetch(url);
  if (!res.ok) throw new Error(res.statusText);
  return new Uint8Array(await res.arrayBuffer());
}

/**
 * Lays out the page's document in #print-root, which the print style sheet
 * puts alone on paper, at scale percent. Platen prints once it resolves.
 */
export async function preparePrint(scale: number, build: (root: HTMLElement) => Promise<void> | void): Promise<void> {
  let root = document.getElementById("print-root");
  if (!root) {
    root = document.createElement("div");
    root.id = "print-root";
    document.body.append(root);
  }
  root.replaceChildren();
  root.style.zoom = String(scale / 100);
  await build(root);
  // The print root stays hidden on screen, where lazy images never load.
  await Promise.all(
    Array.from(root.querySelectorAll("img"), (img) => {
      img.loading = "eager";
      return img.decode().catch(() => {});
    }),
  );
  await document.fonts.ready;
}

/** Drops the print layout. */
export function endPrint(): void {
  document.getElementById("print-root")?.replaceChildren();
}

/** Keeps the point (x, y) of the scroller still as its content scales by ratio. */
export function anchorScroll(el: HTMLElement, ratio: number, x: number, y: number, pad = 0): () => void {
  const rect = el.getBoundingClientRect();
  const px = x - rect.left;
  const py = y - rect.top;
  const left = (el.scrollLeft + px - pad) * ratio + pad - px;
  const top = (el.scrollTop + py - pad) * ratio + pad - py;
  return () => el.scrollTo(left, top);
}
