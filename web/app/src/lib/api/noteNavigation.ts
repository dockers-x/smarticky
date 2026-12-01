import { apiFetch } from "./client";
import type { Note, NoteMetadata } from "./types";

export function findNotesQuickly(query: string, recentIDs: string[], signal: AbortSignal): Promise<NoteMetadata[]> {
  const params = new URLSearchParams(query ? { q: query } : { ids: recentIDs.join(",") });
  return apiFetch(`/notes/quick?${params}`, { signal });
}

export async function openDailyNote(date: string): Promise<{ note: Note; focusBody: boolean }> {
  const note = await apiFetch<Note>(`/notes/daily/${encodeURIComponent(date)}`, { method: "POST" });
  return { note, focusBody: !note.content_redacted && !note.content };
}
