const maxRecentNotes = 12;

function storageKey(userID: number): string {
  return `smarticky-recent-notes:${userID}`;
}

export function readRecentNotes(userID: number): string[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(storageKey(userID)) ?? "[]");
    return Array.isArray(saved)
      ? Array.from(new Set(saved.filter((id): id is string => typeof id === "string" && id.length === 36))).slice(0, maxRecentNotes)
      : [];
  } catch {
    return [];
  }
}

export function recordRecentNote(userID: number, id: string): void {
  const recent = [id, ...readRecentNotes(userID).filter((previous) => previous !== id)].slice(0, maxRecentNotes);
  try {
    localStorage.setItem(storageKey(userID), JSON.stringify(recent));
  } catch {
    // Browsing and title search still work when storage is unavailable.
  }
}
