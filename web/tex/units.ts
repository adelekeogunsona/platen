import { escapeHTML } from "../lib/html";

/** siunitx unit macros and the symbols they print. */
const units: Record<string, string> = {
  metre: "m", meter: "m", second: "s", kilogram: "kg", gram: "g", ampere: "A", kelvin: "K", mole: "mol", candela: "cd",
  hertz: "Hz", newton: "N", pascal: "Pa", joule: "J", watt: "W", coulomb: "C", volt: "V", ohm: "Ω", siemens: "S",
  farad: "F", tesla: "T", weber: "Wb", henry: "H", lumen: "lm", lux: "lx", becquerel: "Bq", gray: "Gy", sievert: "Sv",
  katal: "kat", litre: "L", liter: "L", minute: "min", hour: "h", day: "d", degree: "°", arcminute: "′", arcsecond: "″",
  celsius: "°C", degreeCelsius: "°C", electronvolt: "eV", dalton: "Da", tonne: "t", hectare: "ha", bar: "bar", bel: "B",
  decibel: "dB", neper: "Np", bit: "bit", byte: "B", percent: "%", radian: "rad", steradian: "sr", angstrom: "Å",
  astronomicalunit: "au", atomicmassunit: "u", mmHg: "mmHg", knot: "kn", nauticalmile: "M", barn: "b",
};

const prefixes: Record<string, string> = {
  yocto: "y", zepto: "z", atto: "a", femto: "f", pico: "p", nano: "n", micro: "µ", milli: "m", centi: "c", deci: "d",
  deca: "da", deka: "da", hecto: "h", kilo: "k", mega: "M", giga: "G", tera: "T", peta: "P", exa: "E", zetta: "Z", yotta: "Y",
  kibi: "Ki", mebi: "Mi", gibi: "Gi", tebi: "Ti",
};

const powers: Record<string, string> = { square: "2", squared: "2", cubic: "3", cubed: "3" };

/** A unit such as \kilo\metre\per\second or m/s, as HTML: km/s with powers in superscript. */
export function formatUnit(text: string): string {
  if (!text.includes("\\")) {
    return escapeHTML(text.trim())
      .replace(/\^\{?(-?\d+)\}?/g, "<sup>$1</sup>")
      .replace(/~|\s*\.\s*/g, " ");
  }
  const parts: string[] = [];
  let prefix = "";
  let before = "";
  let per = false;
  for (const m of text.matchAll(/\\([A-Za-z]+)(?:\s*\{([^}]*)\})?|([^\\\s{}]+)/g)) {
    const name = m[1];
    if (!name) {
      parts.push(escapeHTML(m[3]!));
      continue;
    }
    if (name === "per") per = true;
    else if (name in prefixes) prefix += prefixes[name];
    else if (name === "square" || name === "cubic") before = powers[name]!;
    else if (name === "squared" || name === "cubed" || name === "tothe") {
      const power = name === "tothe" ? (m[2] ?? "") : powers[name]!;
      const last = parts.pop() ?? "";
      parts.push(`${last}<sup>${escapeHTML(power)}</sup>`);
    } else {
      const symbol = `${prefix}${units[name] ?? name}`;
      prefix = "";
      let unit = escapeHTML(symbol);
      if (before) unit += `<sup>${before}</sup>`;
      before = "";
      parts.push(per ? `/${unit}` : unit);
      per = false;
    }
  }
  return parts.join(" ").replace(/ \//g, "/");
}

/** A number such as 1.5e3 or 12345.678, as HTML: 1.5 × 10³ and digits in groups of three. */
export function formatNumber(text: string): string {
  const value = text.replace(/\s+/g, "");
  const m = /^([+-]?)([\d.,]*)(?:[eE]([+-]?\d+))?(\\pm|\+-)?(.*)$/.exec(value);
  if (!m) return escapeHTML(text);
  const [, sign, digits = "", exponent, pm, rest] = m;
  const [whole = "", fraction] = digits.replace(",", ".").split(".");
  const grouped = whole.length > 4 ? whole.replace(/\B(?=(\d{3})+(?!\d))/g, " ") : whole;
  let out = `${sign === "-" ? "−" : sign}${grouped}${fraction !== undefined ? `.${fraction}` : ""}`;
  if (pm) out += ` ± ${escapeHTML(rest!.replace(/[eE].*$/, ""))}`;
  if (exponent) out += `${out ? " × " : ""}10<sup>${escapeHTML(exponent.replace("-", "−"))}</sup>`;
  return out || escapeHTML(text);
}

/** A value with its unit, with a thin space between them. */
export function formatQuantity(value: string, unit: string): string {
  const u = formatUnit(unit);
  return u.startsWith("°") && !u.startsWith("°C") ? `${formatNumber(value)}${u}` : `${formatNumber(value)} ${u}`;
}
