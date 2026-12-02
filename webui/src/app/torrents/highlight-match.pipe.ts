import { Pipe, PipeTransform } from "@angular/core";

export type HighlightSegment = {
  text: string;
  matched: boolean;
};

const nonFileFieldPrefixes = new Set(["name", "title", "meta", "group"]);
const fileFieldPrefixes = new Set(["file", "files"]);

export const extractHighlightTerms = (query?: string | null): string[] => {
  if (!query) {
    return [];
  }
  const terms: string[] = [];
  const seen = new Set<string>();
  const tokenRegex =
    /(!)?(?:([a-zA-Z]+):)?(?:"([^"]*)"|([a-zA-Z0-9\u00C0-\uFFFF]+)\*?)/g;
  let match: RegExpExecArray | null;
  while ((match = tokenRegex.exec(query)) !== null) {
    const negated = !!match[1];
    const field = match[2]?.toLowerCase();
    const raw = (match[3] ?? match[4] ?? "").trim();
    if (negated || !raw) {
      continue;
    }
    if (field && nonFileFieldPrefixes.has(field)) {
      continue;
    }
    if (field && !fileFieldPrefixes.has(field)) {
      // Unrecognized colon prefix (e.g. "Re:Zero"): highlight both sides.
      for (const piece of [field, raw]) {
        const lower = piece.toLowerCase();
        if (!seen.has(lower)) {
          seen.add(lower);
          terms.push(piece);
        }
      }
      continue;
    }
    const words = match[3] ? raw.split(/[^a-zA-Z0-9\u00C0-\uFFFF]+/) : [raw];
    for (const word of words) {
      const cleaned = word.trim();
      const lower = cleaned.toLowerCase();
      if (cleaned && !seen.has(lower)) {
        seen.add(lower);
        terms.push(cleaned);
      }
    }
  }
  return terms.sort((a, b) => b.length - a.length);
};

const escapeRegex = (str: string): string =>
  str.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

@Pipe({
  name: "highlightMatch",
  standalone: true,
})
export class HighlightMatchPipe implements PipeTransform {
  transform(text: string, query?: string | null): HighlightSegment[] {
    if (!text) {
      return [];
    }
    const terms = extractHighlightTerms(query);
    if (!terms.length) {
      return [{ text, matched: false }];
    }
    const pattern = new RegExp(`(${terms.map(escapeRegex).join("|")})`, "gi");
    const segments: HighlightSegment[] = [];
    let lastIndex = 0;
    let match: RegExpExecArray | null;
    while ((match = pattern.exec(text)) !== null) {
      if (match.index > lastIndex) {
        segments.push({
          text: text.slice(lastIndex, match.index),
          matched: false,
        });
      }
      segments.push({ text: match[0], matched: true });
      lastIndex = match.index + match[0].length;
    }
    if (lastIndex < text.length) {
      segments.push({ text: text.slice(lastIndex), matched: false });
    }
    return segments;
  }
}
