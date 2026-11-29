import { endPrint, expose, preparePrint } from "./lib/bridge";
import { escapeHTML, fileLanguage, highlightBlock, loadLanguages } from "./lib/html";
import { loadCodeLanguages, renderMarkdown } from "./markdown";
import { style } from "./lib/page";

style();

/**
 * A print layout that Go asks for: highlighted code, rendered Markdown, or
 * an image on its own page.
 */
type Layout =
  | { kind: "code"; text: string; path: string; language?: string }
  | { kind: "markdown"; text: string; dir: string; images: Record<string, string> }
  | { kind: "image"; url: string; width?: number; height?: number };

async function build(root: HTMLElement, layout: Layout): Promise<void> {
  switch (layout.kind) {
    case "code": {
      const language = layout.language || fileLanguage(layout.path);
      if (language) await loadLanguages([language]);
      const pre = document.createElement("pre");
      pre.className = "print-code";
      pre.innerHTML = language ? highlightBlock(layout.text, language) : escapeHTML(layout.text);
      root.append(pre);
      return;
    }
    case "markdown": {
      await loadCodeLanguages(layout.text);
      const article = document.createElement("article");
      article.className = "md-prose";
      article.innerHTML = renderMarkdown(layout.text, { dir: layout.dir, images: layout.images });
      root.append(article);
      return;
    }
    case "image": {
      const sheet = document.createElement("div");
      sheet.className = "print-sheet";
      const img = document.createElement("img");
      img.src = layout.url;
      img.alt = "";
      if (layout.width && layout.height) {
        img.style.width = `${layout.width}px`;
        img.style.aspectRatio = `${layout.width} / ${layout.height}`;
      }
      sheet.append(img);
      root.append(sheet);
    }
  }
}

expose({
  print(scale: number, layout: Layout) {
    return preparePrint(scale, (root) => build(root, layout));
  },
  endPrint,
});
