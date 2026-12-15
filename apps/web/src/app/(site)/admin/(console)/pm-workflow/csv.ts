// CSV for the PM workflow export builder (FSD FR-PMW-17).
//
// The api sends every cell already in the form the CSV export writes it,
// formula defusing included (users.pmwCell), so this file only has to
// quote. It quotes exactly as Go's encoding/csv does, which is what
// ExportPmWorkflowDataset uses: a file built here from every row and
// column is byte for byte the server's file, and a file built from a
// subset is a true projection of it. The tests hold that line.

// Same rule as encoding/csv's fieldNeedsQuotes with a comma delimiter.
// The leading-space class is Go's unicode.IsSpace, which differs from
// JavaScript's \s at U+0085 (Go's) and U+FEFF (JavaScript's).
const GO_SPACE = /^[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]/;

function needsQuotes(field: string): boolean {
  if (field === "") return false;
  if (field === "\\.") return true;
  if (/[",\r\n]/.test(field)) return true;
  return GO_SPACE.test(field);
}

function cell(field: string): string {
  return needsQuotes(field) ? `"${field.replace(/"/g, '""')}"` : field;
}

// One line per record, "\n" endings, as encoding/csv writes by default.
// bom prepends a UTF-8 byte order mark, which Excel needs to read
// anything outside ASCII correctly and most other readers do not want.
export function toCsv(columns: string[], rows: string[][], opts: { bom?: boolean } = {}): string {
  const lines = [columns, ...rows].map((r) => r.map(cell).join(","));
  return (opts.bom ? "\ufeff" : "") + lines.map((l) => `${l}\n`).join("");
}

export type DatasetTable = { columns: string[]; rows: string[][]; respondents: number };

// A row filter typed under a column heading:
//   text     the cell contains text, in any case
//   =text    the cell is exactly text; "=" alone, the cell is blank
//   !text    the cell does not contain text
//   !=text   the cell is anything but text; "!=" alone, not blank
export function matches(value: string, filter: string): boolean {
  if (filter === "") return true;
  if (filter.startsWith("!=")) return value !== filter.slice(2);
  if (filter.startsWith("=")) return value === filter.slice(1);
  if (filter.startsWith("!")) return !value.toLowerCase().includes(filter.slice(1).toLowerCase());
  return value.toLowerCase().includes(filter.toLowerCase());
}

// The positions of the rows that pass every filter, in table order. A
// filter on a column the file leaves out still applies: taking a column
// out of the file does not take its filter away.
export function filterRows(table: DatasetTable, filters: Record<string, string>): number[] {
  const active = Object.entries(filters)
    .map(([c, f]) => [table.columns.indexOf(c), f] as const)
    .filter(([i, f]) => i >= 0 && f !== "");
  const out: number[] = [];
  table.rows.forEach((r, n) => {
    if (active.every(([i, f]) => matches(r[i] ?? "", f))) out.push(n);
  });
  return out;
}

// The file: the given rows, and the kept columns in the dataset's own
// order whatever order they were ticked in.
export function project(
  table: DatasetTable,
  keep: ReadonlySet<string>,
  rows: number[],
): { columns: string[]; rows: string[][] } {
  const idx = table.columns.map((c, i) => [c, i] as const).filter(([c]) => keep.has(c));
  return { columns: idx.map(([c]) => c), rows: rows.map((n) => idx.map(([, i]) => table.rows[n]?.[i] ?? "")) };
}

// Columns with no value in any of the given rows. The answers dataset is
// sparse by design (a tool row has no pain score), so dropping these is
// the quickest way to a readable file.
export function emptyColumns(table: DatasetTable, rows: number[]): string[] {
  return table.columns.filter((_, i) => rows.every((n) => (table.rows[n]?.[i] ?? "") === ""));
}

// The values a column takes, sorted, for its filter's suggestions; null
// once there are more than cap of them, where a list stops helping.
export function distinctValues(table: DatasetTable, column: string, cap: number): string[] | null {
  const i = table.columns.indexOf(column);
  if (i < 0) return null;
  const seen = new Set<string>();
  for (const r of table.rows) {
    seen.add(r[i] ?? "");
    if (seen.size > cap) return null;
  }
  return [...seen].sort();
}

// How many respondents the given rows come from.
export function respondentCount(table: DatasetTable, rows: number[]): number {
  const i = table.columns.indexOf("user_id");
  return i < 0 ? 0 : new Set(rows.map((n) => table.rows[n]?.[i])).size;
}
