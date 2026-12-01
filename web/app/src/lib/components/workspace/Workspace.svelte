<script lang="ts">
  import { onMount, tick } from "svelte";
  import { X } from "@lucide/svelte";
  import { dialog } from "../../actions/dialog";
  import { ApiError, apiFetch } from "../../api/client";
  import { openDailyNote } from "../../api/noteNavigation";
  import type { Note } from "../../api/types";
  import { todayKey } from "../../calendar/noteCalendar";
  import EditorPane from "../editor/EditorPane.svelte";
  import ExcalidrawWhiteboardDialog from "../editor/ExcalidrawWhiteboardDialog.svelte";
  import ToolsPanel from "../settings/ToolsPanel.svelte";
  import { notify } from "../../stores/dialogs";
  import { authStore } from "../../stores/auth";
  import { foldersStore } from "../../stores/folders";
  import { notesStore } from "../../stores/notes";
  import { preferencesStore, t, type WorkspaceMode } from "../../stores/preferences";
  import { whiteboardStore } from "../../stores/whiteboard";
  import FolderBrowserPane from "./FolderBrowserPane.svelte";
  import IndexView from "./IndexView.svelte";
  import KeepCapture from "./KeepCapture.svelte";
  import ModeBar from "./ModeBar.svelte";
  import MobileNav from "./MobileNav.svelte";
  import NotebookSections from "./NotebookSections.svelte";
  import NoteList from "./NoteList.svelte";
  import QuickOpen from "./QuickOpen.svelte";
  import { readRecentNotes, recordRecentNote } from "./recentNotes";
  import Sidebar from "./Sidebar.svelte";
  import TagBrowserPane from "./TagBrowserPane.svelte";

  let creatingNote = false;
  let captureText = "";
  let captureColor = "yellow";
  let capturing = false;
  let captureError = false;
  let editor: EditorPane;
  let focusMode = false;
  let settingsOpen = false;
  let quickOpen = false;
  let recentIDs: string[] = [];
  let jumping = false;
  let folderBrowserMode: "browse" | "move" | "create" = "browse";
  let selectedNoteIDs: string[] = [];
  let viewportWidth = 1440;
  let preferredNoteListWidth = 328;
  let noteListWidth = 328;
  let maxNoteListWidth = 460;
  let resizingList = false;
  let resizeStartX = 0;
  let resizeStartWidth = 328;

  const noteListWidthStorageKey = "smarticky-note-list-width";
  const defaultNoteListWidth = 328;
  const minimumNoteListWidth = 280;
  const maximumNoteListWidth = 460;
  const minimumEditorWidth = 420;
  const resizeHandleWidth = 6;

  $: userID = $authStore.user?.id;
  $: selectedID = $notesStore.selected && !$notesStore.selected.is_deleted ? $notesStore.selected.id : null;
  $: if (userID && selectedID) recordRecentNote(userID, selectedID);
  $: language = $preferencesStore.language;
  $: workspaceCommands = [
    { id: "today", label: t("dailyNoteToday", language), keywords: "daily journal today 日记 日志 今天" },
    { id: "new", label: t("newNote", language), keywords: "create 新建 创建" },
    { id: "index", label: t("index", language), keywords: "graph relationships 关系 图谱" },
    { id: "theme", label: t("quickOpenTheme", language), keywords: "dark light 夜间 深色 浅色" },
    { id: "settings", label: t("settings", language), keywords: "preferences 设置 偏好" },
    { id: "classic", label: t("classicMode", language) },
    { id: "keep", label: t("keepMode", language) },
    { id: "notion", label: t("notionMode", language) },
    { id: "onenote", label: t("onenoteMode", language) },
  ];

  $: maxNoteListWidth = Math.max(
    minimumNoteListWidth,
    Math.min(
      maximumNoteListWidth,
      viewportWidth -
        ($preferencesStore.sidebarCompact ? 56 : 224) -
        minimumEditorWidth -
        resizeHandleWidth,
    ),
  );
  $: noteListWidth = Math.min(
    Math.max(preferredNoteListWidth, minimumNoteListWidth),
    maxNoteListWidth,
  );

  onMount(() => {
    void Promise.all([
      notesStore.loadNotesAndCalendar(),
      foldersStore.load(),
    ]);

    viewportWidth = window.innerWidth;
    const storedWidth = Number(localStorage.getItem(noteListWidthStorageKey));
    if (Number.isFinite(storedWidth) && storedWidth > 0) {
      preferredNoteListWidth = storedWidth;
    }

    const handleViewportResize = () => {
      viewportWidth = window.innerWidth;
    };
    window.addEventListener("resize", handleViewportResize);

    return () => {
      window.removeEventListener("resize", handleViewportResize);
      document.body.classList.remove("is-resizing-panels");
    };
  });

  async function createNote(): Promise<void> {
    if (creatingNote) return;
    creatingNote = true;
    try {
      await notesStore.create();
      await foldersStore.load();
    } catch {
      notify(t("noteCreateFailed", $preferencesStore.language), "error");
    } finally {
      creatingNote = false;
    }
  }

  async function captureNote(): Promise<void> {
    if (capturing || !captureText.trim()) return;
    capturing = true;
    captureError = false;
    try {
      await notesStore.capture(captureText, captureColor);
      captureText = "";
      await foldersStore.load();
    } catch {
      captureError = true;
    } finally {
      capturing = false;
    }
  }

  function selectMode(mode: WorkspaceMode) {
    if ($notesStore.workspaceView === "index") void notesStore.setWorkspaceView("notes");
    if (mode === $preferencesStore.workspaceMode) return;
    focusMode = false;
    preferencesStore.setWorkspaceMode(mode);
  }

  async function selectNotebook(id: string | null) {
    if ($notesStore.selected && !(await editor.flushDraft())) {
      notify(t("saveError", $preferencesStore.language), "error");
      return;
    }
    foldersStore.select(id);
    await notesStore.setFolder(id);
    if (viewportWidth > 960 && $preferencesStore.workspaceMode === "onenote" && $notesStore.workspaceView === "notes" &&
      $notesStore.folderID === id && !$notesStore.selected && !$notesStore.loading && !$notesStore.error && $notesStore.notes[0]) {
      notesStore.select($notesStore.notes[0]);
    }
  }

  function saveNoteListWidth(): void {
    localStorage.setItem(noteListWidthStorageKey, String(Math.round(preferredNoteListWidth)));
  }

  function setNoteListWidth(width: number, persist = false): void {
    const nextPreferredWidth = Math.min(
      Math.max(width, minimumNoteListWidth),
      maximumNoteListWidth,
    );
    const nextRenderedWidth = Math.min(nextPreferredWidth, maxNoteListWidth);
    if (
      nextRenderedWidth === noteListWidth &&
      preferredNoteListWidth !== noteListWidth
    ) {
      return;
    }
    preferredNoteListWidth = nextPreferredWidth;
    if (persist) saveNoteListWidth();
  }

  function startNoteListResize(event: PointerEvent): void {
    if (!event.isPrimary || event.button !== 0) return;
    event.preventDefault();
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
    resizingList = true;
    resizeStartX = event.clientX;
    resizeStartWidth = noteListWidth;
    document.body.classList.add("is-resizing-panels");
  }

  function updateNoteListResize(event: PointerEvent): void {
    if (!resizingList || !event.isPrimary) return;
    setNoteListWidth(resizeStartWidth + event.clientX - resizeStartX);
  }

  function finishNoteListResize(event?: PointerEvent): void {
    if (!resizingList) return;
    resizingList = false;
    document.body.classList.remove("is-resizing-panels");
    if (event) {
      const handle = event.currentTarget as HTMLElement;
      if (handle.hasPointerCapture(event.pointerId)) {
        handle.releasePointerCapture(event.pointerId);
      }
    }
    saveNoteListWidth();
  }

  function resetNoteListWidth(): void {
    preferredNoteListWidth = defaultNoteListWidth;
    saveNoteListWidth();
  }

  function handleResizeKeydown(event: KeyboardEvent): void {
    if (event.key === "ArrowLeft") {
      event.preventDefault();
      setNoteListWidth(noteListWidth - 16, true);
    } else if (event.key === "ArrowRight") {
      event.preventDefault();
      setNoteListWidth(noteListWidth + 16, true);
    } else if (event.key === "Home") {
      event.preventDefault();
      setNoteListWidth(minimumNoteListWidth, true);
    } else if (event.key === "End") {
      event.preventDefault();
      setNoteListWidth(maxNoteListWidth, true);
    }
  }

  function openFolderBrowser(mode: "browse" | "move" | "create" = "browse"): void {
    folderBrowserMode = mode;
    notesStore.showFolderBrowser({ preserveContext: mode !== "browse" });
  }

  function openTagBrowser(): void {
    folderBrowserMode = "browse";
    notesStore.showTagBrowser();
  }

  function closeBrowsers(): void {
    folderBrowserMode = "browse";
    notesStore.closeBrowsers();
  }

  async function restoreNoteFocus(noteID: string): Promise<void> {
    await tick();
    if (
      $notesStore.selected ||
      $notesStore.workspaceView !== "notes" ||
      document.querySelector('[role="dialog"][aria-modal="true"]')
    ) return;
    const card = Array.from(document.querySelectorAll<HTMLElement>("[data-note-id]"))
      .find((element) => element.dataset.noteId === noteID);
    const target = card?.querySelector<HTMLButtonElement>("[data-open-note]") ??
      document.querySelector<HTMLButtonElement>(".note-list-titlebar__new");
    target?.focus({ preventScroll: true });
  }

  async function focusSearch(): Promise<void> {
    if ($notesStore.workspaceView !== "notes") await notesStore.setWorkspaceView("notes");
    if ($notesStore.selected && (viewportWidth <= 960 || $preferencesStore.workspaceMode === "notion" || focusMode)) {
      await editor.finishEditing();
      if ($notesStore.selected) return;
    }
    await tick();
    const input = document.querySelector<HTMLInputElement>("#note-search");
    input?.focus();
    input?.select();
  }

  function openQuickOpen(): void {
    if (quickOpen || jumping || document.querySelector('dialog[open], [role="dialog"][aria-modal="true"]')) return;
    recentIDs = userID ? readRecentNotes(userID) : [];
    quickOpen = true;
  }

  async function jumpToNote(load: () => Promise<{ note: Note; focusBody?: boolean }>, daily = false): Promise<void> {
    if (jumping) return;
    jumping = true;
    try {
      const previous = $notesStore.selected?.id;
      if (!(await editor.flushDraft())) {
        notify(t("saveError", language), "error");
        return;
      }
      const { note, focusBody } = await load();
      if ($notesStore.selected?.id !== previous) return;
      if (note.is_deleted) throw new Error("Note is in trash");
      selectedNoteIDs = [];
      const refreshed = notesStore.openFromWorkspace(note, focusBody);
      foldersStore.select($notesStore.folderID);
      await tick();
      if ($notesStore.selected?.id === note.id && (!focusBody || previous === note.id)) editor.focusTitle();
      await refreshed;
    } catch (error) {
      const key = !daily ? "quickOpenFailed" : error instanceof ApiError && error.status === 409 ? "dailyNoteInTrash" : "dailyNoteFailed";
      notify(t(key, language), "error");
    } finally {
      jumping = false;
    }
  }

  function openCalendarNote(date: string): Promise<void> {
    return jumpToNote(() => openDailyNote(date), true);
  }

  async function closeQuickOpen(id?: string): Promise<void> {
    quickOpen = false;
    if (!id) return;
    await tick();
    if (id.startsWith("note:")) {
      const noteID = id.slice(5);
      await jumpToNote(async () => ({ note: await apiFetch<Note>(`/notes/${encodeURIComponent(noteID)}`) }));
    } else if (id === "today") {
      await openCalendarNote(todayKey($preferencesStore.timeZone));
    } else if (id === "new") {
      if (await editor.flushDraft()) await createNote();
      else notify(t("saveError", language), "error");
    } else if (id === "theme") {
      preferencesStore.toggleTheme();
    } else if (id === "settings") {
      settingsOpen = true;
    } else if (id === "index") {
      if (await editor.flushDraft()) {
        focusMode = false;
        await notesStore.setWorkspaceView("index");
      } else notify(t("saveError", language), "error");
    } else if (id === "classic" || id === "keep" || id === "notion" || id === "onenote") {
      selectMode(id);
    }
  }

  function handleSearchShortcut(event: KeyboardEvent): void {
    if (event.defaultPrevented || event.isComposing || event.keyCode === 229 ||
      document.querySelector('dialog[open], [role="dialog"][aria-modal="true"]')) return;
    if (event.key.toLowerCase() === "k" && (event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey) {
      event.preventDefault();
      if (!event.repeat) openQuickOpen();
      return;
    }
    if (
      event.key !== "/" || event.ctrlKey || event.metaKey || event.altKey
    ) return;
    const target = event.target;
    if (target instanceof HTMLElement && target.closest(
      'input, textarea, select, [contenteditable]:not([contenteditable="false"]), [role="textbox"]',
    )) return;
    event.preventDefault();
    void focusSearch();
  }
</script>

<svelte:window on:keydown={handleSearchShortcut} />

<div class="workspace-frame">
<ModeBar onSelect={selectMode} onQuickOpen={openQuickOpen} />
{#if $preferencesStore.workspaceMode === "onenote" && $notesStore.workspaceView === "notes" && !focusMode && (viewportWidth > 960 || !$notesStore.selected)}
  <NotebookSections onSelect={selectNotebook} />
{/if}
<main
  class:index-open={$notesStore.workspaceView === "index"}
  class:resizing-list={resizingList}
  class="workspace"
  data-mode={$preferencesStore.workspaceMode}
  aria-label="Smarticky workspace"
  style:--note-list-width={`${noteListWidth}px`}
  style:grid-template-columns={viewportWidth <= 960 ? "minmax(0, 1fr)" : undefined}
  style:grid-template-rows={viewportWidth <= 960
    ? $notesStore.selected ? "minmax(0, 1fr)" : "auto minmax(0, 1fr)"
    : undefined}
>
  <h1 class="visually-hidden">Smarticky</h1>
  <Sidebar
    {settingsOpen}
    onOpenSettings={() => (settingsOpen = true)}
    onOpenFolderBrowser={() => openFolderBrowser("browse")}
    onOpenTagBrowser={openTagBrowser}
    onSearch={() => void focusSearch()}
  />
  <MobileNav
    {settingsOpen}
    onOpenSettings={() => (settingsOpen = true)}
    onOpenFolderBrowser={() => openFolderBrowser("browse")}
    onOpenTagBrowser={openTagBrowser}
  />
  {#if $notesStore.workspaceView === "index"}
    <IndexView />
  {:else}
    <NoteList {creatingNote} {createNote} bind:selectedNoteIDs onOpenFolderBrowser={openFolderBrowser} onOpenDailyNote={openCalendarNote} dailyNoteBusy={jumping}>
      <KeepCapture slot="capture" bind:text={captureText} bind:color={captureColor} busy={capturing} error={captureError} onSave={captureNote} />
    </NoteList>
    {#if $preferencesStore.workspaceMode === "classic" || $preferencesStore.workspaceMode === "onenote"}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex a11y_no_noninteractive_element_interactions -->
    <div
      class="workspace-note-list-resizer"
      role="separator"
      aria-label={t("resizeNoteList", $preferencesStore.language)}
      aria-orientation="vertical"
      aria-valuemin={minimumNoteListWidth}
      aria-valuemax={Math.round(maxNoteListWidth)}
      aria-valuenow={Math.round(noteListWidth)}
      title={t("resizeNoteList", $preferencesStore.language)}
      tabindex="0"
      on:dblclick={resetNoteListWidth}
      on:keydown={handleResizeKeydown}
      on:pointerdown={startNoteListResize}
      on:pointermove={updateNoteListResize}
      on:pointerup={finishNoteListResize}
      on:pointercancel={finishNoteListResize}
      on:lostpointercapture={() => finishNoteListResize()}
    ></div>
    {/if}
  {/if}
  <EditorPane bind:this={editor} bind:focusMode {creatingNote} {createNote} note={$notesStore.selected} onFinish={restoreNoteFocus} />
  {#if $notesStore.folderBrowserOpen || $notesStore.tagBrowserOpen}
    <div
      class="workspace-browser-backdrop"
      role="presentation"
    >
    <div
      class="workspace-browser-overlay"
      role="dialog"
      aria-modal="true"
      tabindex="-1"
      aria-label={$notesStore.folderBrowserOpen
        ? t("notebookGroups", $preferencesStore.language)
        : t("tags", $preferencesStore.language)}
      use:dialog={{ onDismiss: closeBrowsers, initialFocus: 'input[type="search"]' }}
    >
      <div class="workspace-browser-actions">
        <button type="button" on:click={closeBrowsers}>
          <X size={17} strokeWidth={1.8} aria-hidden="true" />
          <span>{t("closeBrowserPane", $preferencesStore.language)}</span>
        </button>
      </div>
      {#if $notesStore.folderBrowserOpen}
        <FolderBrowserPane
          mode={folderBrowserMode}
          {selectedNoteIDs}
          onSelectionMoved={() => (selectedNoteIDs = [])}
        />
      {:else if $notesStore.tagBrowserOpen}
        <TagBrowserPane />
      {/if}
    </div>
    </div>
  {/if}
  {#if $whiteboardStore.openID}
    <ExcalidrawWhiteboardDialog
      whiteboardID={$whiteboardStore.openID}
      onClose={() => whiteboardStore.close()}
    />
  {/if}
  {#if settingsOpen}
    <ToolsPanel user={$authStore.user} onClose={() => (settingsOpen = false)} />
  {/if}
  {#if quickOpen}
    <QuickOpen {recentIDs} commands={workspaceCommands} onClose={(id) => void closeQuickOpen(id)} />
  {/if}
</main>
</div>

<style>
  .workspace-frame {
    position: relative;
    display: flex;
    flex-direction: column;
    height: var(--app-height);
    overflow: hidden;
  }
  .workspace-frame > .workspace {
    position: static;
    flex: 1 1 auto;
    height: auto;
  }
  @media (min-width: 961px) {
    .workspace:not(.index-open):is([data-mode="keep"], [data-mode="notion"]):not(:has(:global(.focus-mode))) {
      --nav-width: 224px;
      grid-template-columns: var(--nav-width) minmax(0, 1fr);
    }
    .workspace:not(.index-open):is([data-mode="keep"], [data-mode="notion"]):has(:global(.sidebar.compact)) {
      --nav-width: 56px;
    }
    .workspace:not(.index-open)[data-mode="keep"]:has(:global(.editor-pane.has-note)):not(:has(:global(.focus-mode))) {
      grid-template-columns: var(--nav-width) minmax(290px, .9fr) minmax(370px, 1fr);
    }
    .workspace:not(.index-open):is([data-mode="keep"], [data-mode="notion"]) :global(.editor-pane:not(.has-note)),
    .workspace:not(.index-open)[data-mode="notion"]:has(:global(.editor-pane.has-note)) :global(.note-list-pane) {
      display: none;
    }
  }
  .workspace-browser-backdrop {
    background: var(--color-backdrop);
  }

  .workspace-browser-overlay {
    display: flex;
    flex-direction: column;
    gap: 8px;
    max-height: calc(100% - 76px);
    height: min(560px, calc(var(--app-height, 100dvh) - 76px));
  }

  .workspace-browser-overlay :global(.folder-browser-pane),
  .workspace-browser-overlay :global(.tag-browser-pane) {
    flex: 1 1 auto;
    min-height: 0;
    height: auto;
  }

  .workspace-browser-actions {
    display: flex;
    flex: 0 0 auto;
    justify-content: flex-end;
  }

  .workspace-browser-actions button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 36px;
    border: 0;
    border-radius: var(--radius-control);
    background: var(--color-surface-secondary);
    padding: 0 10px;
    color: var(--color-text-secondary);
    font-size: 12px;
  }

  @media (max-width: 960px) {
    .workspace :global(.note-list-pane),
    .workspace :global(.index-view) {
      grid-column: 1;
      grid-row: 2;
    }

    .workspace :global(.editor-pane.has-note) {
      grid-column: 1;
      grid-row: 1;
      border-bottom: 0;
    }

    .workspace :global(.editor-pane:not(.has-note)) {
      display: none;
    }

    .workspace-browser-overlay,
    .workspace:has(:global(.sidebar.compact)) .workspace-browser-overlay {
      top: max(12px, env(safe-area-inset-top));
      right: max(12px, env(safe-area-inset-right));
      bottom: max(12px, env(safe-area-inset-bottom));
      left: max(12px, env(safe-area-inset-left));
      height: auto;
      max-height: calc(var(--app-height, 100dvh) - 24px);
    }

    .workspace-browser-actions button {
      min-height: 44px;
    }
  }
</style>
