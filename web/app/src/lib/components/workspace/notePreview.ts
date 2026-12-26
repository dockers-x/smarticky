import type { Note } from "../../api/types";

type PreviewProtection = Pick<Note, "content_redacted"> & Partial<Pick<Note, "protection_mode">>;

export function previewLocked(note: PreviewProtection): boolean {
  return note.content_redacted || note.protection_mode === "password" || note.protection_mode === "encrypted";
}

export function notePreview(
  note: Pick<Note, "content" | "preview"> & PreviewProtection,
  labels: { empty: string; locked: string },
  search = "",
): string {
  if (previewLocked(note)) return labels.locked;

  const plainText = (note.preview ?? note.content ?? "")
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/`([^`]+)`/g, "$1")
    .replace(/\\([[\]])/g, "$1")
    .replace(/!\[([^\]]*)\]\([^)]+\)/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]+\)/g, "$1")
    .replace(/\[\[([^\]|]+)\|([^\]]+)\]\]/g, "$2")
    .replace(/\[\[([^\]]+)\]\]/g, "$1")
    .replace(/^\s*\|?[\s:-]+\|[\s|:-]*$/gm, " ")
    .replace(/^\s{0,3}#{1,6}\s+/gm, "")
    .replace(/^\s{0,3}>\s?/gm, "")
    .replace(/^\s*[-*+]\s+/gm, "")
    .replace(/^\s*\d+\.\s+/gm, "")
    .replace(/[*_~>#|]/g, "")
    .replace(/\s+/g, " ")
    .trim();

  const index = search ? findMatch(plainText, search)?.index ?? -1 : -1;
  const start = Math.max(0, index - 24);
  return (start ? "…" : "") + (plainText.slice(start, start + 96) || labels.empty);
}

function findMatch(text: string, search: string): RegExpExecArray | null {
  const literal = search.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  return new RegExp(literal, "iu").exec(text);
}

export function matchExcerpt(text: string, search: string) {
  const match = search && findMatch(text, search);
  if (!match) return { before: text, match: "", after: "" };
  return { before: text.slice(0, match.index), match: match[0], after: text.slice(match.index + match[0].length) };
}
