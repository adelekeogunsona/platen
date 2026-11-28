import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "Platen",
  identifier: "dev.platen.app",
  version: "0.1.0",
  copyright: "© 2026 Adeleke",
  license: "MIT",
  buildCommand: "bun run build:web",
  out: "build",
  linux: {
    maintainer: "Adeleke",
    comment: "Fast, local-only file viewer and text editor",
    categories: ["Utility", "TextEditor", "Viewer"],
  },
  fileAssociations: [
    { ext: ["md", "markdown", "mdown", "mkd"], name: "Markdown Document", mimeType: "text/markdown" },
    { ext: ["tex", "ltx", "latex"], name: "TeX Document", mimeType: "text/x-tex" },
    { ext: ["txt", "text", "log"], name: "Plain Text", mimeType: "text/plain" },
    { ext: ["svg"], name: "SVG Image", mimeType: "image/svg+xml" },
    { ext: ["pdf"], name: "PDF Document", mimeType: "application/pdf" },
    { ext: ["docx"], name: "Word Document", mimeType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document" },
    { ext: ["pptx"], name: "PowerPoint Presentation", mimeType: "application/vnd.openxmlformats-officedocument.presentationml.presentation" },
    { ext: ["png"], name: "PNG Image", mimeType: "image/png" },
    { ext: ["jpg", "jpeg"], name: "JPEG Image", mimeType: "image/jpeg" },
    { ext: ["webp"], name: "WebP Image", mimeType: "image/webp" },
    { ext: ["gif"], name: "GIF Image", mimeType: "image/gif" },
    { ext: ["avif"], name: "AVIF Image", mimeType: "image/avif" },
    { ext: ["bmp"], name: "BMP Image", mimeType: "image/bmp" },
    { ext: ["ico"], name: "ICO Image", mimeType: "image/x-icon" },
  ],
});
