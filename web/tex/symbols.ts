/** Text-mode commands that stand for one character or a fixed piece of HTML. */
export const textSymbols: Record<string, string> = {
  ldots: "…", dots: "…", textellipsis: "…",
  textendash: "–", textemdash: "—", textbackslash: "\\", textasciitilde: "~", textasciicircum: "^",
  textbar: "|", textless: "&lt;", textgreater: "&gt;", textbullet: "•", textperiodcentered: "·",
  copyright: "©", textcopyright: "©", textregistered: "®", texttrademark: "™",
  S: "§", P: "¶", dag: "†", ddag: "‡", pounds: "£", euro: "€", textdegree: "°", checkmark: "✓",
  textquotedblleft: "“", textquotedblright: "”", textquoteleft: "‘", textquoteright: "’",
  guillemotleft: "«", guillemotright: "»", guillemetleft: "«", guillemetright: "»",
  ss: "ß", ae: "æ", AE: "Æ", oe: "œ", OE: "Œ", o: "ø", O: "Ø", aa: "å", AA: "Å", l: "ł", L: "Ł", i: "ı", j: "ȷ",
  quad: " ", qquad: "  ", enspace: " ", thinspace: " ", hfill: " ", hfil: " ",
  newline: "<br>", linebreak: "<br>",
  TeX: '<span class="tex-logo">T<sub>e</sub>X</span>',
  LaTeX: '<span class="tex-logo">L<sup>a</sup>T<sub>e</sub>X</span>',
  LaTeXe: '<span class="tex-logo">L<sup>a</sup>T<sub>e</sub>X 2<sub>ε</sub></span>',
  XeTeX: '<span class="tex-logo">X<sub>&#398;</sub>T<sub>e</sub>X</span>',
};

/** Control symbols that print the character after the backslash. */
export const escapedChars = new Set(["%", "&", "$", "#", "_", "{", "}"]);

/** Combining marks of the accent commands: \'e is é. */
export const accents: Record<string, string> = {
  "'": "́", "`": "̀", "^": "̂", '"': "̈", "~": "̃", "=": "̄", ".": "̇",
  c: "̧", v: "̌", u: "̆", H: "̋", r: "̊", d: "̣", b: "̱", k: "̨",
};

/** Commands that wrap their one argument in an element. */
export const textStyles: Record<string, [string, string]> = {
  textbf: ["<strong>", "</strong>"],
  textit: ["<em>", "</em>"],
  emph: ["<em>", "</em>"],
  textsl: ["<em>", "</em>"],
  texttt: ["<code>", "</code>"],
  underline: ["<u>", "</u>"],
  uline: ["<u>", "</u>"],
  textsc: ['<span class="tex-sc">', "</span>"],
  textsuperscript: ["<sup>", "</sup>"],
  textsubscript: ["<sub>", "</sub>"],
  sout: ["<del>", "</del>"],
  fbox: ['<span class="tex-box">', "</span>"],
  framebox: ['<span class="tex-box">', "</span>"],
  textup: ["", ""], textmd: ["", ""], textrm: ["", ""], textsf: ["", ""], textnormal: ["", ""],
  mbox: ["", ""], hbox: ["", ""], text: ["", ""], makebox: ["", ""], textlf: ["", ""], intertext: ["", ""],
};

/** Font switches that act on the rest of their group: {\bf bold} and {\em text}. */
export const groupSwitches: Record<string, [string, string]> = {
  bf: ["<strong>", "</strong>"], bfseries: ["<strong>", "</strong>"],
  it: ["<em>", "</em>"], itshape: ["<em>", "</em>"], em: ["<em>", "</em>"], sl: ["<em>", "</em>"], slshape: ["<em>", "</em>"],
  tt: ["<code>", "</code>"], ttfamily: ["<code>", "</code>"],
  sc: ['<span class="tex-sc">', "</span>"], scshape: ['<span class="tex-sc">', "</span>"],
};

/** Commands that print nothing, with how many braced arguments they take. */
export const silent: Record<string, number> = {
  noindent: 0, indent: 0, centering: 0, raggedright: 0, raggedleft: 0, par: 0, relax: 0, protect: 0, nobreak: 0,
  smallskip: 0, medskip: 0, bigskip: 0, vfill: 0, null: 0, clearpage: 0, newpage: 0, cleardoublepage: 0, pagebreak: 0,
  break: 0, maketitle: 0, tableofcontents: 0, listoffigures: 0, listoftables: 0, appendix: 0, frontmatter: 0,
  mainmatter: 0, backmatter: 0, bfseries: 0, itshape: 0, ttfamily: 0, scshape: 0, rmfamily: 0, sffamily: 0, normalfont: 0,
  bf: 0, it: 0, em: 0, tt: 0, sc: 0, rm: 0, sf: 0, sl: 0, upshape: 0, mdseries: 0,
  tiny: 0, scriptsize: 0, footnotesize: 0, small: 0, normalsize: 0, large: 0, Large: 0, LARGE: 0, huge: 0, Huge: 0,
  footnotemark: 0, hline: 0, toprule: 0, midrule: 0, bottomrule: 0, item: 0,
  vspace: 1, hspace: 1, color: 1, pagestyle: 1, thispagestyle: 1, pagenumbering: 1, usepackage: 1, RequirePackage: 1,
  documentclass: 1, bibliographystyle: 1, bibliography: 1, addbibresource: 1, input: 1, include: 1, includeonly: 1,
  graphicspath: 1, hypersetup: 1, geometry: 1, cline: 1, footnotetext: 1, printbibliography: 0, addtolength: 2,
  setlength: 2, setcounter: 2, addtocounter: 2, newcounter: 1, renewenvironment: 3, newenvironment: 3, let: 2,
  addcontentsline: 3, linespread: 1, titleformat: 5, captionsetup: 1, lstset: 1, definecolor: 3, newlength: 1,
  phantomsection: 0, selectlanguage: 1, theoremstyle: 1, pause: 0, usetheme: 1, usecolortheme: 1, usefonttheme: 1,
  useinnertheme: 1, useoutertheme: 1, setbeamertemplate: 2, setbeamercolor: 2, setbeamerfont: 2, logo: 1, titlegraphic: 1,
  sisetup: 1, newlist: 3, setlist: 1, tikzset: 1, usetikzlibrary: 1, pgfplotsset: 1, crefname: 3, Crefname: 3,
  newfloat: 3, floatname: 2, allowdisplaybreaks: 0, nocite: 1,
};
