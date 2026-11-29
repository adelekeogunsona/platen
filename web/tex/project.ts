import type { BibEntry } from "./bibtex";

/**
 * The files a LaTeX document uses besides its own text, which Platen reads
 * on disk before each render: included sources, bibliographies, listings
 * and figures.
 */
export type Project = {
  /** Text of each included file, by absolute path, with comments blanked. */
  files: Map<string, string>;
  bib: Map<string, BibEntry>;
  /** Text of each \lstinputlisting and \inputminted file, by absolute path, as written. */
  listings: Map<string, string>;
  /** Image URL of each \includegraphics path as written. */
  images: Map<string, string>;
  /** Absolute paths that the document names and that do not exist. */
  missing: Set<string>;
};

export const emptyProject = (): Project => ({ files: new Map(), listings: new Map(), bib: new Map(), images: new Map(), missing: new Set() });
