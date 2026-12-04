/** Resolves a relative reference, such as a link or an image, against a folder. */
export function resolvePath(dir: string, ref: string): string {
  const parts = (ref.startsWith("/") ? ref : `${dir}/${ref}`).split("/");
  const out: string[] = [];
  for (const part of parts) {
    if (part === "" || part === ".") continue;
    if (part === "..") out.pop();
    else out.push(part);
  }
  return `/${out.join("/")}`;
}

/**
 * Folder of a rendered document, which relative links resolve against, and
 * the URL that Go serves each image at, by the reference as written.
 */
export type RenderContext = { dir: string; images?: Record<string, string> };

/** The URL of an image that the document names, or "" when Go serves none. */
export function imageSource(src: string, ctx: RenderContext): string {
  return ctx.images?.[src] ?? "";
}

/** Where a link in a rendered document goes: a web URL, a #heading, a local file path, or nowhere. */
export function linkTarget(href: string, ctx: RenderContext): string {
  if (/^https?:\/\//i.test(href) || href.startsWith("#")) return href;
  if (/^[a-z][a-z0-9+.-]*:/i.test(href)) return "";
  const [path, hash] = href.split("#", 2);
  return path ? resolvePath(ctx.dir, decodePath(path)) + (hash ? `#${hash}` : "") : `#${hash ?? ""}`;
}

/** Decodes the percent escapes of a path or fragment, and keeps text with a stray "%" as written. */
export function decodePath(path: string): string {
  try {
    return decodeURIComponent(path);
  } catch {
    return path;
  }
}
