import { readArg, readOptional, splitTop } from "./scan";

/** How a pseudocode command prints: words around its arguments, and how it moves the indent. */
type Step = { args: number; before: string; after?: string; open?: boolean; close?: boolean; label?: boolean };

const steps: Record<string, Step> = {
  State: { args: 0, before: "" },
  Statex: { args: 0, before: "" },
  Return: { args: 0, before: "return" },
  Require: { args: 0, before: "Require:", label: true },
  Ensure: { args: 0, before: "Ensure:", label: true },
  Input: { args: 0, before: "Input:", label: true },
  Output: { args: 0, before: "Output:", label: true },
  If: { args: 1, before: "if", after: "then", open: true },
  ElsIf: { args: 1, before: "else if", after: "then", open: true, close: true },
  Else: { args: 0, before: "else", open: true, close: true },
  EndIf: { args: 0, before: "end if", close: true },
  For: { args: 1, before: "for", after: "do", open: true },
  ForAll: { args: 1, before: "for all", after: "do", open: true },
  EndFor: { args: 0, before: "end for", close: true },
  While: { args: 1, before: "while", after: "do", open: true },
  EndWhile: { args: 0, before: "end while", close: true },
  Loop: { args: 0, before: "loop", open: true },
  EndLoop: { args: 0, before: "end loop", close: true },
  Repeat: { args: 0, before: "repeat", open: true },
  Until: { args: 1, before: "until", close: true },
  Function: { args: 2, before: "function", open: true },
  EndFunction: { args: 0, before: "end function", close: true },
  Procedure: { args: 2, before: "procedure", open: true },
  EndProcedure: { args: 0, before: "end procedure", close: true },
};

/** The uppercase commands of the algorithmic package. */
const upper: Record<string, string> = {
  STATE: "State", STATEX: "Statex", RETURN: "Return", REQUIRE: "Require", ENSURE: "Ensure", IF: "If", ELSIF: "ElsIf",
  ELSE: "Else", ENDIF: "EndIf", FOR: "For", FORALL: "ForAll", ENDFOR: "EndFor", WHILE: "While", ENDWHILE: "EndWhile",
  LOOP: "Loop", ENDLOOP: "EndLoop", REPEAT: "Repeat", UNTIL: "Until",
};

const stepName = (name: string) => (name in steps ? name : upper[name]);

/**
 * Pseudocode of the algorithmic and algpseudocode environments as numbered
 * lines, with keywords in bold and blocks indented. inline renders text and
 * math of the lines.
 */
export function renderAlgorithmic(body: string, inline: (text: string) => string): string {
  const option = readOptional(body, 0);
  const numbered = option ? Number(option.text) > 0 : false;
  const names: string[] = [];
  const parts = splitTop(body.slice(option?.end ?? 0), (s, i) => {
    if (s[i] !== "\\") return 0;
    const m = /^\\([A-Za-z]+)/.exec(s.slice(i, i + 16));
    const name = m && stepName(m[1]!);
    if (!name || /[A-Za-z]/.test(s[i + m[0].length] ?? "")) return 0;
    names.push(name);
    return m[0].length;
  }).slice(1);
  let depth = 0;
  const lines = parts.map((part, index) => {
    const name = names[index]!;
    // \State \Return x is one line: the State before the Return prints nothing.
    if (name === "State" && !part.text.trim() && names[index + 1] === "Return") return "";
    const step = steps[name]!;
    if (step.close) depth = Math.max(0, depth - 1);
    const indent = depth;
    if (step.open) depth++;
    let at = 0;
    const args: string[] = [];
    for (let n = 0; n < step.args; n++) {
      const arg = readArg(part.text, at);
      args.push(inline(arg.text).trim());
      at = arg.end;
    }
    const rest = inline(part.text.slice(at)).trim();
    const word = step.before ? `<strong>${step.before}</strong>` : "";
    let html: string;
    if (name === "Function" || name === "Procedure") html = `${word} <span class="tex-sc">${args[0]}</span>(${args[1]}) ${rest}`;
    else html = [word, args[0], step.after && `<strong>${step.after}</strong>`, rest].filter(Boolean).join(" ");
    const counted = numbered && name !== "Statex" && !step.label;
    return `<li class="tex-alg-line${counted ? "" : " tex-alg-plain"}" style="padding-left:${indent * 1.5}em">${html}</li>`;
  });
  return `<ol class="tex-algorithmic${numbered ? " tex-alg-numbered" : ""}">${lines.join("")}</ol>`;
}
