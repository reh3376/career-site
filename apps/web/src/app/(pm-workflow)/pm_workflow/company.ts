// The survey's company question (FSD FR-PMW-20): the rule a company
// name is held to, in the browser, so a respondent sees a problem
// beside the field and not after pressing Submit at the bottom of a
// long form.
//
// The api is the authority (services/api/internal/pmworkflow/company.go)
// and checks every response again. This file says the same thing in the
// same words, and both run the same cases, in
// services/api/internal/pmworkflow/testdata/company_vectors.json, so the
// two cannot come to disagree unnoticed.

export type CompanyProblem = "" | "required" | "characters" | "length" | "start" | "letter" | "non_answer";

export const COMPANY_MIN_LENGTH = 2;
export const COMPANY_MAX_LENGTH = 80;

export const COMPANY_MESSAGES: Record<Exclude<CompanyProblem, "">, string> = {
  required: "Please enter the name of the company you work for.",
  characters: "The company name can use letters, numbers, spaces and & ' . , - / ( ) + only.",
  length: "The company name should be 2 to 80 characters.",
  start: "The company name should start with a letter or a number.",
  letter: "The company name should include at least one letter.",
  non_answer:
    "Please enter the company you work for. If you work for yourself, enter your business name or Self-employed.",
};

const MARKS = "&'.,-/()+";

// Typographic forms of an allowed mark, written the plain way.
const PLAIN: Record<string, string> = {
  "\u2018": "'",
  "\u2019": "'",
  "\u02bc": "'",
  "`": "'",
  "\u00b4": "'",
  "\u2010": "-",
  "\u2011": "-",
  "\u2012": "-",
  "\u2013": "-",
  "\u2014": "-",
  "\u2212": "-",
};

// Latin letters with no plain letter underneath an accent.
const FOLD: Record<string, string> = {
  "\u00df": "ss",
  "\u00e6": "ae",
  "\u0153": "oe",
  "\u00f8": "o",
  "\u0142": "l",
  "\u0111": "d",
  "\u00f0": "d",
  "\u00fe": "th",
  "\u0131": "i",
  "\u0127": "h",
  "\u0167": "t",
};

const LEGAL_FORM = new Set([
  "inc",
  "incorporated",
  "llc",
  "lc",
  "ltd",
  "limited",
  "corp",
  "corporation",
  "co",
  "company",
  "lp",
  "llp",
  "pllc",
  "plc",
  "pc",
]);

const NON_ANSWER = new Set([
  "na",
  "n-a",
  "none",
  "no",
  "nope",
  "unknown",
  "private",
  "confidential",
  "anonymous",
  "prefer-not-to-say",
  "rather-not-say",
  "not-applicable",
  "company",
  "my-company",
  "employer",
  "my-employer",
  "tbd",
  "idk",
  "asdf",
]);

// What the api's strings.Fields splits on, exactly: \s differs from it
// by two characters, and this is a rule that has to match.
const SPACE = /[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+/u;

/** A company name as it is stored: spacing and typographic marks cleaned, no letter or case changed. */
export function cleanCompany(raw: string): string {
  const plain = Array.from(raw.normalize("NFKC"), (ch) => PLAIN[ch] ?? ch).join("");
  return plain.split(SPACE).filter(Boolean).join(" ");
}

function keyStages(name: string): string[] {
  let out = "";
  for (const ch of cleanCompany(name).toLowerCase().normalize("NFD")) {
    if (/\p{Mn}/u.test(ch) || ch === "'" || ch === ".") continue;
    if (ch === "&" || ch === "+") out += " and ";
    else if (/^[a-z0-9]$/.test(ch)) out += ch;
    else out += FOLD[ch] ?? " ";
  }
  let words = out.split(" ").filter(Boolean);
  if (words.length > 1 && words[0] === "the") words = words.slice(1);
  const stages = [words.join("-")];
  while (words.length > 1 && (LEGAL_FORM.has(words[words.length - 1]) || words[words.length - 1] === "and")) {
    words = words.slice(0, -1);
    stages.push(words.join("-"));
  }
  return stages;
}

/** The key a company groups under. The api works out the one that is stored; this is for the check below. */
export function companyKey(name: string): string {
  const stages = keyStages(name);
  return stages[stages.length - 1];
}

/** Cleans a name and reports the first thing wrong with it; problem is "" when nothing is. */
export function checkCompany(raw: string): { name: string; key: string; problem: CompanyProblem } {
  const bad = (problem: CompanyProblem) => ({ name: "", key: "", problem });
  const name = cleanCompany(raw);
  if (name === "") return bad("required");
  const chars = Array.from(name);
  let letters = 0;
  for (const ch of chars) {
    if (/^\p{L}$/u.test(ch) && /^\p{Script=Latin}$/u.test(ch)) letters++;
    else if (!/^[0-9 ]$/.test(ch) && !MARKS.includes(ch)) return bad("characters");
  }
  if (chars.length < COMPANY_MIN_LENGTH || chars.length > COMPANY_MAX_LENGTH) return bad("length");
  if (!/^[\p{L}0-9]$/u.test(chars[0])) return bad("start");
  if (letters === 0) return bad("letter");
  const stages = keyStages(name);
  const key = stages[stages.length - 1];
  if (key === "") return bad("characters");
  if (stages.some((s) => NON_ANSWER.has(s))) return bad("non_answer");
  return { name, key, problem: "" };
}

/** What to tell the respondent, or "" when the name is fine. */
export function companyMessage(raw: string): string {
  const { problem } = checkCompany(raw);
  return problem === "" ? "" : COMPANY_MESSAGES[problem];
}
