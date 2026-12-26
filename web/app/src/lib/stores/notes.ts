import { get, writable } from "svelte/store";
import { notify } from "./dialogs";
import { apiFetch } from "../api/client";
import type { Note, ProtectionMode } from "../api/types";
import type { CalendarTimeBasis } from "../calendar/noteCalendar";
import { preferencesStore, t } from "./preferences";

export type NoteFilter = "all" | "starred" | "trash";
export type WorkspaceView = "notes" | "index";

export interface NewNoteContext {
  requestFolderID: string | null;
  viewFolderID: string | null;
}

export function resolveNewNoteContext(
  filter: NoteFilter,
  folderID: string | null,
  requestedFolderID?: string | null,
): NewNoteContext {
  const viewFolderID =
    requestedFolderID !== undefined
      ? requestedFolderID
      : filter === "all"
        ? folderID
        : null;
  return {
    requestFolderID: viewFolderID === "unfiled" ? null : viewFolderID,
    viewFolderID,
  };
}

export function resolveNewNoteFolderID(
  filter: NoteFilter,
  folderID: string | null,
  requestedFolderID?: string | null,
): string | null {
  return resolveNewNoteContext(filter, folderID, requestedFolderID)
    .requestFolderID;
}

export interface NoteSearchFilters {
  title: string;
  tags: string[];
  createdFrom: string;
  createdTo: string;
  updatedFrom: string;
  updatedTo: string;
}

interface NotesState {
  notes: Note[];
  calendarNotes: Note[];
  selected: Note | null;
  newNoteID: string | null;
  workspaceView: WorkspaceView;
  filter: NoteFilter;
  folderID: string | null;
  folderBrowserOpen: boolean;
  tagBrowserOpen: boolean;
  search: string;
  searchFilters: NoteSearchFilters;
  opening: boolean;
  loading: boolean;
  calendarLoading: boolean;
  error: string;
  calendarError: string;
}

type NoteUpdateFields = Partial<
  Pick<
    Note,
    "title" | "content" | "color" | "is_starred" | "is_deleted" | "folder_id"
  >
>;

export type NoteProtectionUpdateFields = NoteUpdateFields &
  Partial<
    Pick<
      Note,
      | "encrypted_content"
      | "encryption_alg"
      | "encryption_kdf"
      | "encryption_salt"
      | "encryption_nonce"
    >
  > & {
    protection_mode?: ProtectionMode;
    protection_password?: string;
  };

const emptySearchFilters: NoteSearchFilters = {
  title: "",
  tags: [],
  createdFrom: "",
  createdTo: "",
  updatedFrom: "",
  updatedTo: "",
};

function queryFor(
  state: NotesState,
  options: { includeDateFilters?: boolean } = {},
): string {
  const includeDateFilters = options.includeDateFilters ?? true;
  const params = new URLSearchParams({ view: "summary" });
  if (state.filter === "starred") params.set("starred", "true");
  if (state.filter === "trash") params.set("trash", "true");
  if (state.filter === "all" && state.folderID) {
    params.set("folder_id", state.folderID);
  }
  if (state.search.trim()) params.set("q", state.search.trim());
  if (state.searchFilters.title.trim()) {
    params.set("title", state.searchFilters.title.trim());
  }
  if (state.searchFilters.tags.length) {
    params.set("tags", state.searchFilters.tags.join(","));
  }
  if (includeDateFilters) {
    if (state.searchFilters.createdFrom) {
      params.set("created_from", state.searchFilters.createdFrom);
    }
    if (state.searchFilters.createdTo) {
      params.set("created_to", state.searchFilters.createdTo);
    }
    if (state.searchFilters.updatedFrom) {
      params.set("updated_from", state.searchFilters.updatedFrom);
    }
    if (state.searchFilters.updatedTo) {
      params.set("updated_to", state.searchFilters.updatedTo);
    }
  }
  const timeZone = get(preferencesStore).timeZone;
  if (timeZone) params.set("timezone", timeZone);
  return params.toString();
}

export function createNotesStore() {
  let pending: AbortController | undefined;
  let loadSequence = 0;
  let calendarLoadSequence = 0;
  const { subscribe, update } = writable<NotesState>({
    notes: [],
    calendarNotes: [],
    selected: null,
    newNoteID: null,
    workspaceView: "notes",
    filter: "all",
    folderID: null,
    folderBrowserOpen: false,
    tagBrowserOpen: false,
    search: "",
    searchFilters: { ...emptySearchFilters },
    opening: false,
    loading: false,
    calendarLoading: false,
    error: "",
    calendarError: "",
  });

  function cancelOpen() {
    if (!pending) return;
    pending.abort();
    pending = undefined;
    update((state) => ({ ...state, opening: false }));
  }

  function updateList(notes: Note[], updated: Note) {
    return notes.map((note) => {
      if (note.id !== updated.id) return note;
      const preview = updated.protection_mode === "none" ? updated.content.slice(0, 384) : "";
      return { ...note, ...updated, tags: updated.tags ?? note.tags, preview, content: "",
        content_redacted: updated.protection_mode !== "none", encrypted_content: undefined };
    });
  }

  function applyUpdatedNote(updated: Note): void {
    update((current) => ({
      ...current,
      selected:
        current.selected?.id === updated.id
          ? {
              ...current.selected,
              ...updated,
              tags: updated.tags ?? current.selected.tags,
            }
          : current.selected,
      notes: updateList(current.notes, updated),
      calendarNotes: updateList(current.calendarNotes, updated),
    }));
  }

  async function updateNote(
    noteId: string,
    fields: NoteProtectionUpdateFields,
    revision?: string,
  ): Promise<Note> {
    const updated = await apiFetch<Note>(`/notes/${noteId}`, {
      method: "PUT",
      headers: revision ? { "X-Note-Revision": revision } : undefined,
      body: JSON.stringify(fields),
    });
    applyUpdatedNote(updated);
    return updated;
  }

  function fetchNotes(query: string): Promise<Note[]> {
    return apiFetch<Note[]>(`/notes${query ? `?${query}` : ""}`);
  }

  async function load(request?: Promise<Note[]>) {
    const sequence = ++loadSequence;
    update((state) => ({ ...state, loading: true, error: "" }));
    const state = get({ subscribe });
    const query = queryFor(state);

    try {
      const notes = await (request ?? fetchNotes(query));
      if (sequence !== loadSequence) return;

      update((current) => ({
        ...current,
        notes,
        loading: false,
        error: "",
      }));
    } catch (error) {
      if (sequence !== loadSequence) return;

      update((current) => ({
        ...current,
        loading: false,
        error:
          error instanceof Error ? error.message : t("loadNotesFailed"),
      }));
    }
  }

  async function loadCalendarNotes(request?: Promise<Note[]>) {
    const sequence = ++calendarLoadSequence;
    update((state) => ({ ...state, calendarLoading: true, calendarError: "" }));
    const state = get({ subscribe });
    const query = queryFor(state, { includeDateFilters: false });

    try {
      const notes = await (request ?? fetchNotes(query));
      if (sequence !== calendarLoadSequence) return;

      update((current) => ({
        ...current,
        calendarNotes: notes,
        calendarLoading: false,
        calendarError: "",
      }));
    } catch (error) {
      if (sequence !== calendarLoadSequence) return;

      update((current) => ({
        ...current,
        calendarLoading: false,
        calendarError:
          error instanceof Error ? error.message : t("loadNotesFailed"),
      }));
    }
  }

  async function loadNotesAndCalendar() {
    const state = get({ subscribe });
    const listQuery = queryFor(state);
    const calendarQuery = queryFor(state, { includeDateFilters: false });
    const list = fetchNotes(listQuery);
    const calendar = calendarQuery === listQuery ? list : fetchNotes(calendarQuery);
    await Promise.all([load(list), loadCalendarNotes(calendar)]);
  }

  function postNote(folderID: string | null, title: string, content = "", color = "") {
    return apiFetch<Note>("/notes", {
      method: "POST",
      body: JSON.stringify({ title, content, color, folder_id: folderID }),
    });
  }

  return {
    subscribe,
    load,
    loadCalendarNotes,
    loadNotesAndCalendar,
    async capture(content: string, color: string) {
      const state = get({ subscribe });
      const folderID = resolveNewNoteFolderID(state.filter, state.folderID);
      const firstLine = content.trim().split(/\r?\n/, 1)[0];
      if (!firstLine) return;
      await postNote(folderID, Array.from(firstLine).slice(0, 80).join(""), content, color);
      await loadNotesAndCalendar();
    },
    async create(folderID?: string | null) {
      cancelOpen();
      const state = get({ subscribe });
      const context = resolveNewNoteContext(
        state.filter,
        state.folderID,
        folderID,
      );
      const note = await postNote(context.requestFolderID, t("untitled"));
      update((state) => ({
        ...state,
        workspaceView: "notes",
        filter: "all",
        folderID: context.viewFolderID,
        folderBrowserOpen: false,
        tagBrowserOpen: false,
        search: "",
        searchFilters: { ...emptySearchFilters },
        selected: note,
        newNoteID: note.id,
      }));
      await loadNotesAndCalendar();
    },
    async select(note: Note) {
      cancelOpen();
      if (get({ subscribe }).selected?.id === note.id) return;
      if (note.preview !== undefined) {
        const controller = pending = new AbortController();
        update((state) => ({ ...state, opening: true }));
        try {
          const detail = await apiFetch<Note>(`/notes/${note.id}`, { signal: controller.signal });
          if (controller.signal.aborted) return;
          if (detail.id !== note.id || detail.preview !== undefined) throw new Error("Invalid detail");
          note = detail;
        } catch {
          if (!controller.signal.aborted) notify(t("quickOpenFailed"), "error");
          return;
        } finally {
          if (pending === controller) {
            pending = undefined;
            update((state) => ({ ...state, opening: false }));
          }
        }
      }
      update((state) => ({ ...state, selected: note, newNoteID: null }));
    },
    async openFromWorkspace(note: Note, focusBody = false) {
      cancelOpen();
      if (note.preview !== undefined) throw new Error("Expected a complete note");
      const state = get({ subscribe });
      const inCurrentList = !state.loading && !state.error && state.filter !== "trash" && state.notes.some((item) => item.id === note.id);
      update((current) => ({
        ...current,
        ...(!inCurrentList && {
          filter: "all" as const,
          folderID: note.folder_id ?? null,
          search: "",
          searchFilters: { ...emptySearchFilters },
        }),
        workspaceView: "notes",
        folderBrowserOpen: false,
        tagBrowserOpen: false,
        selected: current.selected?.id === note.id ? current.selected : note,
        newNoteID: focusBody ? note.id : null,
      }));
      if (!inCurrentList) await loadNotesAndCalendar();
    },
    clearSelection() {
      cancelOpen();
      update((state) => ({ ...state, selected: null, newNoteID: null }));
    },
    async setFilter(filter: NoteFilter) {
      cancelOpen();
      update((state) => ({
        ...state,
        workspaceView: "notes",
        filter,
        folderID: null,
        folderBrowserOpen: false,
        tagBrowserOpen: false,
        selected: null,
        newNoteID: null,
      }));
      await loadNotesAndCalendar();
    },
    async setFolder(folderID: string | null) {
      cancelOpen();
      update((state) => ({
        ...state,
        workspaceView: "notes",
        filter: "all",
        folderID,
        folderBrowserOpen: false,
        tagBrowserOpen: false,
        selected: null,
        newNoteID: null,
      }));
      await loadNotesAndCalendar();
    },
    showFolderBrowser(options: { preserveContext?: boolean } = {}) {
      cancelOpen();
      update((state) => ({
        ...state,
        workspaceView: "notes",
        filter: options.preserveContext ? state.filter : "all",
        folderBrowserOpen: true,
        tagBrowserOpen: false,
      }));
    },
    showTagBrowser() {
      cancelOpen();
      update((state) => ({
        ...state,
        workspaceView: "notes",
        folderBrowserOpen: false,
        tagBrowserOpen: true,
      }));
    },
    closeBrowsers() {
      update((state) => ({
        ...state,
        folderBrowserOpen: false,
        tagBrowserOpen: false,
      }));
    },
    async setTagFilter(tags: string[]) {
      cancelOpen();
      update((state) => ({
        ...state,
        workspaceView: "notes",
        filter: "all",
        folderID: null,
        folderBrowserOpen: false,
        tagBrowserOpen: false,
        selected: null,
        newNoteID: null,
        search: "",
        searchFilters: {
          ...emptySearchFilters,
          tags,
        },
      }));
      await loadNotesAndCalendar();
    },
    async setWorkspaceView(view: WorkspaceView) {
      cancelOpen();
      update((state) => ({
        ...state,
        workspaceView: view,
        folderBrowserOpen: false,
        tagBrowserOpen: false,
      }));
      if (view === "index") await load();
    },
    async setSearch(search: string) {
      cancelOpen();
      update((state) => ({
        ...state,
        search,
        folderBrowserOpen: false,
        tagBrowserOpen: false,
      }));
      await loadNotesAndCalendar();
    },
    async setSearchFilters(fields: Partial<NoteSearchFilters>) {
      cancelOpen();
      update((state) => ({
        ...state,
        searchFilters: {
          ...state.searchFilters,
          ...fields,
          tags: fields.tags ?? state.searchFilters.tags,
        },
      }));
      await loadNotesAndCalendar();
    },
    async setCalendarDateFilter(date: string, basis: CalendarTimeBasis) {
      cancelOpen();
      update((state) => ({
        ...state,
        folderBrowserOpen: false,
        tagBrowserOpen: false,
        selected: null,
        newNoteID: null,
        searchFilters: {
          ...state.searchFilters,
          createdFrom: basis === "created" ? date : "",
          createdTo: basis === "created" ? date : "",
          updatedFrom: basis === "updated" ? date : "",
          updatedTo: basis === "updated" ? date : "",
        },
      }));
      await loadNotesAndCalendar();
    },
    async clearCalendarDateFilter() {
      cancelOpen();
      update((state) => ({
        ...state,
        searchFilters: {
          ...state.searchFilters,
          createdFrom: "",
          createdTo: "",
          updatedFrom: "",
          updatedTo: "",
        },
      }));
      await loadNotesAndCalendar();
    },
    async clearSearchFilters() {
      cancelOpen();
      update((state) => ({
        ...state,
        search: "",
        searchFilters: { ...emptySearchFilters },
      }));
      await loadNotesAndCalendar();
    },
    async updateSelected(fields: NoteUpdateFields) {
      const state = get({ subscribe });
      if (!state.selected) return;

      const selectedID = state.selected.id;
      update((current) => ({ ...current, error: "" }));
      await updateNote(selectedID, fields);
    },
    async updateProtection(fields: NoteProtectionUpdateFields): Promise<Note | null> {
      const state = get({ subscribe });
      if (!state.selected) return null;

      update((current) => ({ ...current, error: "" }));
      return updateNote(state.selected.id, fields);
    },
    async verifyPassword(noteId: string, password: string): Promise<Note> {
      const response = await apiFetch<{ success: boolean; note: Note }>(
        `/notes/${noteId}/verify-password`,
        {
          method: "POST",
          body: JSON.stringify({ password }),
        },
      );
      applyUpdatedNote(response.note);
      return response.note;
    },
    async getByID(noteId: string): Promise<Note> {
      const state = get({ subscribe });
      if (state.selected?.id === noteId) return state.selected;
      const listed = state.notes.find((note) => note.id === noteId);
      if (listed && listed.preview === undefined) return listed;
      return apiFetch<Note>(`/notes/${noteId}`);
    },
    updateNote,
    async moveToFolder(noteIDs: string[], folderID: string | null) {
      const uniqueNoteIDs = [...new Set(noteIDs)];
      if (uniqueNoteIDs.length === 0) return;

      await apiFetch<{ updated_count: number }>("/notes/move", {
        method: "POST",
        body: JSON.stringify({
          note_ids: uniqueNoteIDs,
          folder_id: folderID,
        }),
      });

      update((state) => ({
        ...state,
        selected:
          state.selected && uniqueNoteIDs.includes(state.selected.id)
            ? { ...state.selected, folder_id: folderID }
            : state.selected,
        notes: state.notes.map((note) =>
          uniqueNoteIDs.includes(note.id)
            ? { ...note, folder_id: folderID, updated_at: new Date().toISOString() }
            : note,
        ),
        calendarNotes: state.calendarNotes.map((note) =>
          uniqueNoteIDs.includes(note.id)
            ? { ...note, folder_id: folderID, updated_at: new Date().toISOString() }
            : note,
        ),
      }));
    },
    replaceSelected(note: Note) {
      update((state) => ({
        ...state,
        selected: note,
        notes: updateList(state.notes, note),
        calendarNotes: updateList(state.calendarNotes, note),
      }));
    },
    async deletePermanent(noteId: string) {
      cancelOpen();
      await apiFetch<void>(`/notes/${noteId}`, { method: "DELETE" });
      update((state) => ({
        ...state,
        selected: state.selected?.id === noteId ? null : state.selected,
        notes: state.notes.filter((note) => note.id !== noteId),
        calendarNotes: state.calendarNotes.filter((note) => note.id !== noteId),
      }));
    },
    async emptyTrash() {
      cancelOpen();
      const state = get({ subscribe });
      const trashNoteIds = new Set(
        state.notes.filter((note) => note.is_deleted).map((note) => note.id),
      );

      await apiFetch<{ deleted_count: number }>("/notes/trash", {
        method: "DELETE",
      });

      update((current) => ({
        ...current,
        selected:
          current.selected &&
          (current.selected.is_deleted || trashNoteIds.has(current.selected.id))
            ? null
            : current.selected,
        notes:
          current.filter === "trash"
            ? []
            : current.notes.filter((note) => !note.is_deleted),
        calendarNotes:
          current.filter === "trash"
            ? []
            : current.calendarNotes.filter((note) => !note.is_deleted),
      }));
    },
  };
}

export const notesStore = createNotesStore();
