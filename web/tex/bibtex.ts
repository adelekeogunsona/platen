/** A BibTeX entry: its type, such as article, and its fields with lowercase names. */
export type BibEntry = { key: string; type: string; fields: Record<string, string> };

const months: Record<string, string> = {
  jan: "January", feb: "February", mar: "March", apr: "April", may: "May", jun: "June",
  jul: "July", aug: "August", sep: "September", oct: "October", nov: "November", dec: "December",
};

/** Index after the group that opens at s[i], "{" or "(". */
function closeOf(s: string, i: number): number {
  const open = s[i]!;
  const close = open === "(" ? ")" : "}";
  let depth = 0;
  for (let j = i; j < s.length; j++) {
    const c = s[j];
    if (c === "\\") j++;
    else if (c === "{" || c === open) depth++;
    else if ((c === "}" || c === close) && --depth === 0) return j + 1;
  }
  return s.length;
}

/** Reads a field value: {text}, "text", a number or a @string name, joined by #. */
function readValue(s: string, i: number, strings: Map<string, string>): { value: string; end: number } {
  let value = "";
  for (;;) {
    while (/\s/.test(s[i] ?? "")) i++;
    const c = s[i];
    if (c === "{") {
      const end = closeOf(s, i);
      value += s.slice(i + 1, end - 1);
      i = end;
    } else if (c === '"') {
      let j = i + 1;
      let depth = 0;
      for (; j < s.length; j++) {
        if (s[j] === "\\") j++;
        else if (s[j] === "{") depth++;
        else if (s[j] === "}") depth--;
        else if (s[j] === '"' && depth === 0) break;
      }
      value += s.slice(i + 1, j);
      i = j + 1;
    } else {
      const m = /^[^\s,#}")]+/.exec(s.slice(i, i + 200));
      if (!m) break;
      const word = m[0];
      value += strings.get(word.toLowerCase()) ?? months[word.toLowerCase()] ?? word;
      i += word.length;
    }
    while (/\s/.test(s[i] ?? "")) i++;
    if (s[i] !== "#") break;
    i++;
  }
  return { value: value.replace(/\s+/g, " ").trim(), end: i };
}

/** Reads the entries of a .bib file by key. @string abbreviations expand; @comment and @preamble stay out. */
export function parseBib(text: string, into = new Map<string, BibEntry>()): Map<string, BibEntry> {
  const strings = new Map<string, string>();
  const head = /@\s*([A-Za-z]+)\s*[{(]/g;
  for (let m = head.exec(text); m; m = head.exec(text)) {
    const type = m[1]!.toLowerCase();
    const open = m.index + m[0].length - 1;
    const end = closeOf(text, open);
    head.lastIndex = end;
    if (type === "comment" || type === "preamble") continue;
    const body = text.slice(open + 1, end - 1);
    if (type === "string") {
      const eq = body.indexOf("=");
      if (eq > 0) strings.set(body.slice(0, eq).trim().toLowerCase(), readValue(body, eq + 1, strings).value);
      continue;
    }
    const comma = body.indexOf(",");
    if (comma < 0) continue;
    const key = body.slice(0, comma).trim();
    const fields: Record<string, string> = {};
    let i = comma + 1;
    for (;;) {
      const name = /\s*([A-Za-z][\w:-]*)\s*=/y;
      name.lastIndex = i;
      const f = name.exec(body);
      if (!f) break;
      const { value, end: after } = readValue(body, name.lastIndex, strings);
      fields[f[1]!.toLowerCase()] = value;
      i = after;
      while (i < body.length && body[i] !== ",") i++;
      i++;
    }
    if (key) into.set(key, { key, type, fields });
  }
  return into;
}

/** "Last, First" and "First Last" names of a BibTeX author list, as given and family names. */
function names(list: string): { full: string; last: string }[] {
  return list
    .split(/(?:^|\s+)and(?:\s+|$)/)
    .map((name) => name.trim())
    .filter(Boolean)
    .map((name) => {
      if (name === "others") return { full: "others", last: "others" };
      const [last, first] = name.includes(",") ? [name.slice(0, name.indexOf(",")).trim(), name.slice(name.indexOf(",") + 1).trim()] : [name.split(/\s+/).pop()!, name.split(/\s+/).slice(0, -1).join(" ")];
      return { full: first ? `${first} ${last}` : last, last };
    });
}

function joinNames(list: string[]): string {
  if (list.length <= 1) return list[0] ?? "";
  if (list[list.length - 1] === "others") return `${list.slice(0, -1).join(", ")} et al.`;
  if (list.length === 2) return `${list[0]} and ${list[1]}`;
  return `${list.slice(0, -1).join(", ")}, and ${list[list.length - 1]}`;
}

/** Family names for \citet and \citeauthor: "Knuth", "Lamport and Knuth", "Lamport et al.". */
export function citeAuthors(entry: BibEntry): string {
  const list = names(entry.fields.author ?? entry.fields.editor ?? "");
  if (!list.length) return entry.key;
  if (list.length === 1) return list[0]!.last;
  if (list.length === 2 && list[1]!.last !== "others") return `${list[0]!.last} and ${list[1]!.last}`;
  return `${list[0]!.last} et al.`;
}

/**
 * An entry as LaTeX text in a plain bibliography style: authors, title, where
 * it appeared, year. The caller renders it, so accents and math work.
 */
export function formatEntry(entry: BibEntry): string {
  const f = entry.fields;
  const parts: string[] = [];
  const people = f.author ?? f.editor;
  if (people) {
    const list = `${joinNames(names(people).map((n) => n.full))}${f.author ? "" : ", editors"}`;
    parts.push(list.endsWith(".") ? list : `${list}.`);
  }
  const book = entry.type === "book" || entry.type === "phdthesis" || entry.type === "mastersthesis";
  if (f.title) parts.push(book ? `\\emph{${f.title}}.` : `${f.title}.`);
  const where: string[] = [];
  if (f.journal) {
    let journal = `\\emph{${f.journal}}`;
    if (f.volume) journal += `, ${f.volume}${f.number ? `(${f.number})` : ""}`;
    if (f.pages) journal += `:${f.pages}`;
    where.push(journal);
  } else if (f.booktitle) {
    where.push(`In \\emph{${f.booktitle}}${f.pages ? `, pages ${f.pages}` : ""}`);
  }
  if (entry.type === "phdthesis") where.push("PhD thesis");
  if (entry.type === "mastersthesis") where.push("Master's thesis");
  for (const name of ["school", "institution", "organization", "publisher", "address", "howpublished"]) {
    if (f[name]) where.push(f[name]!);
  }
  const date = [f.month, f.year].filter(Boolean).join(" ");
  if (date) where.push(date);
  if (where.length) parts.push(`${where.join(", ")}.`);
  if (f.doi) parts.push(`\\href{https://doi.org/${f.doi}}{doi:${f.doi}}`);
  else if (f.url) parts.push(`\\url{${f.url}}`);
  if (f.note) parts.push(`${f.note}.`);
  return parts.join(" ");
}
