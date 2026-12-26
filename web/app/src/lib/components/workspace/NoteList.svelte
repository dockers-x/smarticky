<script lang="ts">
  import { onMount, tick } from "svelte";
  import {
    CalendarDays,
    CheckSquare,
    ChevronRight,
    FolderInput,
    Plus,
    Search,
    SlidersHorizontal,
    Square,
    Trash2,
    X,
  } from "@lucide/svelte";
  import type { Note } from "../../api/types";
  import { confirmDialog, notify } from "../../stores/dialogs";
  import { buildFolderPath, foldersStore } from "../../stores/folders";
  import { notesStore } from "../../stores/notes";
  import { preferencesStore, t } from "../../stores/preferences";
  import { tagsStore } from "../../stores/tags";
  import { noteDates } from "./noteDates";
  import EmptyState from "./EmptyState.svelte";
  import NoteCalendar from "./NoteCalendar.svelte";
  import NoteCard from "./NoteCard.svelte";
  import PageDirectory from "./PageDirectory.svelte";

  interface NoteGroup {
    label: string;
    notes: Note[];
  }

  let filterPanelOpen = false;
  let calendarOpen = false;
  export let creatingNote: boolean;
  export let createNote: () => Promise<void>;
  export let onOpenDailyNote: (date: string) => Promise<void>;
  export let dailyNoteBusy = false;
  let listPane: HTMLElement;
  let searchInput: HTMLInputElement;
  let loadedResultScope = "";
  export let selectedNoteIDs: string[] = [];
  export let onOpenFolderBrowser: (mode: "browse" | "move" | "create") => void =
    () => {};

  onMount(() => {
    void tagsStore.load();
  });

  $: activeFolder =
    $notesStore.folderID && $notesStore.folderID !== "unfiled"
      ? $foldersStore.folders.find((folder) => folder.id === $notesStore.folderID)
      : null;
  $: folderByID = new Map($foldersStore.folders.map((folder) => [folder.id, folder]));
  $: activeFolderPath = activeFolder
    ? buildFolderPath(activeFolder, folderByID)
    : [];
  $: activeTagLabel = $notesStore.searchFilters.tags.join(", ");
  $: viewTitle =
    activeTagLabel
      ? `${t("tags", $preferencesStore.language)}: ${activeTagLabel}`
      : $notesStore.filter === "trash"
      ? t("trash", $preferencesStore.language)
      : $notesStore.filter === "starred"
        ? t("starred", $preferencesStore.language)
        : $notesStore.folderID === "unfiled"
          ? t("unfiledNotes", $preferencesStore.language)
          : activeFolder?.name ?? t("allNotes", $preferencesStore.language);
  $: selectedCount = selectedNoteIDs.length;
  $: advancedFilterCount =
    ($notesStore.searchFilters.title.trim() ? 1 : 0) +
    $notesStore.searchFilters.tags.length +
    ($notesStore.searchFilters.createdFrom ? 1 : 0) +
    ($notesStore.searchFilters.createdTo ? 1 : 0) +
    ($notesStore.searchFilters.updatedFrom ? 1 : 0) +
    ($notesStore.searchFilters.updatedTo ? 1 : 0);
  $: filtered = Boolean($notesStore.search.trim()) || advancedFilterCount > 0;
  $: resultScope = JSON.stringify([
    $notesStore.filter, $notesStore.folderID, $notesStore.search, $notesStore.searchFilters,
  ]);
  $: if (!$notesStore.loading && !$notesStore.error) loadedResultScope = resultScope;
  $: showNotes = $notesStore.notes.length > 0 && resultScope === loadedResultScope;
  $: calendarFilterActive = Boolean(
    $notesStore.searchFilters.createdFrom ||
      $notesStore.searchFilters.createdTo ||
      $notesStore.searchFilters.updatedFrom ||
      $notesStore.searchFilters.updatedTo,
  );
  let rows: Note[] = [];
  $: if (rows !== $notesStore.notes) rows = $notesStore.notes;
  $: visibleNoteIDs = new Set(rows.map((note) => note.id));
  $: {
    const nextSelectedNoteIDs = selectedNoteIDs.filter((id) =>
      visibleNoteIDs.has(id),
    );
    if (nextSelectedNoteIDs.length !== selectedNoteIDs.length) {
      selectedNoteIDs = nextSelectedNoteIDs;
    }
  }

  function groupByDate(notes: Note[], language: "zh" | "en", timeZone: string): NoteGroup[] {
    const dates = noteDates(language, timeZone);
    const groups = new Map<string, NoteGroup>();
    for (const note of notes) {
      const date = new Date(note.updated_at);
      const day = dates.key(date);
      let group = groups.get(day);
      if (!group) {
        group = { label: dates.groupLabel(day, date), notes: [] };
        groups.set(day, group);
      }
      group.notes.push(note);
    }
    return [...groups.values()];
  }

  $: mode = $preferencesStore.workspaceMode;
  $: newLabel = t(mode === "notion" || mode === "onenote" ? "newPage" : "newNote", $preferencesStore.language);
  const batchSize = 40;
  let limit = batchSize;
  let scope = "";
  $: if (scope !== mode + resultScope) {
    scope = mode + resultScope;
    limit = batchSize;
    listPane?.querySelector(".note-list-content")?.scrollTo(0, 0);
  }
  $: byStar = mode === "keep" ? rows.filter((note) => note.is_starred).concat(rows.filter((note) => !note.is_starred)) : rows;
  $: visible = byStar.slice(0, limit);
  $: groupedNotes = mode === "keep" ? [
    { label: t("starred", $preferencesStore.language), notes: visible.filter((note) => note.is_starred) },
    { label: t("otherNotes", $preferencesStore.language), notes: visible.filter((note) => !note.is_starred) },
  ].filter((group) => group.notes.length) : mode === "classic"
    ? groupByDate(visible, $preferencesStore.language, $preferencesStore.timeZone)
    : [{ label: t("pages", $preferencesStore.language), notes: visible }];

  function observeMore(button: HTMLButtonElement) {
    if (typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting && button.isConnected) limit += batchSize;
    }, { root: button.parentElement, rootMargin: "320px" });
    observer.observe(button);
    return { destroy: () => observer.disconnect() };
  }

  function navigateResults(event: KeyboardEvent): void {
    if (event.isComposing || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
    const target = event.target;
    if (!(target instanceof HTMLElement) || !listPane?.contains(target)) return;
    const fromSearch = target === searchInput;
    if (!fromSearch && !target.matches("[data-open-note]")) return;
    if (event.key === "Escape" && fromSearch && $notesStore.search) {
      event.preventDefault();
      clearSearch();
      return;
    }
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp" && !(fromSearch && event.key === "Enter")) return;
    if (!showNotes || $notesStore.loading) return;
    const buttons = Array.from(listPane.querySelectorAll<HTMLButtonElement>("[data-open-note]"));
    if (!buttons.length) return;
    event.preventDefault();
    if (event.key === "Enter") { buttons[0].click(); return; }
    const index = fromSearch ? -1 : buttons.indexOf(target as HTMLButtonElement);
    if (event.key === "ArrowUp" && index <= 0) { searchInput.focus(); return; }
    if (event.key === "ArrowDown" && index === buttons.length - 1 && limit < rows.length) {
      limit += batchSize;
      void tick().then(() => listPane?.querySelectorAll<HTMLButtonElement>("[data-open-note]")[index + 1]?.focus());
      return;
    }
    buttons[Math.min(buttons.length - 1, index + (event.key === "ArrowDown" ? 1 : -1))].focus();
  }

  function toggleSelected(noteID: string): void {
    selectedNoteIDs = selectedNoteIDs.includes(noteID)
      ? selectedNoteIDs.filter((id) => id !== noteID)
      : [...selectedNoteIDs, noteID];
  }

  function clearSelection(): void {
    selectedNoteIDs = [];
  }

  function clearSearch(): void {
    void notesStore.setSearch("");
    searchInput?.focus();
  }

  function togglePanel(panel: "calendar" | "filters"): void {
    if (panel === "calendar") {
      calendarOpen = !calendarOpen;
      filterPanelOpen = false;
    } else {
      filterPanelOpen = !filterPanelOpen;
      calendarOpen = false;
    }
  }

  function selectAllVisible(): void {
    selectedNoteIDs = $notesStore.notes.map((note) => note.id);
  }

  async function toggleSearchTag(tagName: string): Promise<void> {
    const tags = $notesStore.searchFilters.tags.includes(tagName)
      ? $notesStore.searchFilters.tags.filter((name) => name !== tagName)
      : [...$notesStore.searchFilters.tags, tagName];
    await notesStore.setSearchFilters({ tags });
  }

  async function selectFolder(folderID: string): Promise<void> {
    foldersStore.select(folderID);
    await notesStore.setFolder(folderID);
  }

  function openMovePane(): void {
    if (selectedNoteIDs.length === 0) return;
    onOpenFolderBrowser("move");
  }

  async function deleteSelected(): Promise<void> {
    if (selectedNoteIDs.length === 0) return;

    const permanent = $notesStore.filter === "trash";
    const confirmed = await confirmDialog({
      title: permanent
        ? t("deleteSelectedNotes", $preferencesStore.language)
        : t("trashSelectedNotes", $preferencesStore.language),
      message: permanent
        ? t("deleteSelectedNotesMessage", $preferencesStore.language)
        : t("trashSelectedNotesMessage", $preferencesStore.language),
      confirmLabel: permanent
        ? t("deleteForever", $preferencesStore.language)
        : t("trashNote", $preferencesStore.language),
      cancelLabel: t("cancel", $preferencesStore.language),
    });
    if (!confirmed) return;

    const ids = [...selectedNoteIDs];
    try {
      if (permanent) {
        await Promise.all(ids.map((id) => notesStore.deletePermanent(id)));
        notify(t("deletedNotes", $preferencesStore.language), "success");
      } else {
        await Promise.all(ids.map((id) => notesStore.updateNote(id, { is_deleted: true })));
        notify(t("trashedNotes", $preferencesStore.language), "success");
      }
      clearSelection();
      await Promise.all([
        notesStore.loadNotesAndCalendar(),
        foldersStore.load(),
      ]);
    } catch {
      notify(
        permanent
          ? t("deleteForeverFailed", $preferencesStore.language)
          : t("trashFailed", $preferencesStore.language),
        "error",
      );
    }
  }

  async function toggleNoteStar(note: Note): Promise<void> {
    const trigger = document.activeElement;
    try {
      await notesStore.updateNote(note.id, { is_starred: !note.is_starred });
      await notesStore.loadNotesAndCalendar();
      if (mode === "keep" && trigger?.matches(".note-card__star") && !trigger.isConnected && document.activeElement === document.body) {
        await tick();
        listPane?.querySelector<HTMLButtonElement>(`[data-note-id="${CSS.escape(note.id)}"] .note-card__star`)?.focus({ preventScroll: true });
      }
    } catch {
      notify(t("updateStarFailed", $preferencesStore.language), "error");
    }
  }

  async function deleteNoteFromList(note: Note): Promise<void> {
    if (note.is_deleted) {
      const confirmed = await confirmDialog({
        title: t("deleteForever", $preferencesStore.language),
        message: t("deleteForeverMessage", $preferencesStore.language),
        confirmLabel: t("deleteForever", $preferencesStore.language),
        cancelLabel: t("cancel", $preferencesStore.language),
      });
      if (!confirmed) return;

      try {
        await notesStore.deletePermanent(note.id);
        selectedNoteIDs = selectedNoteIDs.filter((id) => id !== note.id);
        notify(t("deletedNote", $preferencesStore.language), "success");
      } catch {
        notify(t("deleteForeverFailed", $preferencesStore.language), "error");
      }
      return;
    }

    const confirmed = await confirmDialog({
      title: t("trashNote", $preferencesStore.language),
      message: t("trashNoteMessage", $preferencesStore.language),
      confirmLabel: t("trashNote", $preferencesStore.language),
      cancelLabel: t("cancel", $preferencesStore.language),
    });
    if (!confirmed) return;

    try {
      await notesStore.updateNote(note.id, { is_deleted: true });
      selectedNoteIDs = selectedNoteIDs.filter((id) => id !== note.id);
      await Promise.all([
        notesStore.loadNotesAndCalendar(),
        foldersStore.load(),
      ]);
      notify(t("trashedNote", $preferencesStore.language), "success");
    } catch {
      notify(t("trashFailed", $preferencesStore.language), "error");
    }
  }

  async function emptyTrash(): Promise<void> {
    const confirmed = await confirmDialog({
      title: t("emptyTrash", $preferencesStore.language),
      message: t("emptyTrashMessage", $preferencesStore.language),
      confirmLabel: t("emptyTrash", $preferencesStore.language),
      cancelLabel: t("cancel", $preferencesStore.language),
    });
    if (!confirmed) return;

    try {
      await notesStore.emptyTrash();
      clearSelection();
      await Promise.all([notesStore.loadCalendarNotes(), foldersStore.load()]);
      notify(t("emptiedTrash", $preferencesStore.language), "success");
    } catch {
      notify(t("emptyTrashFailed", $preferencesStore.language), "error");
    }
  }
</script>

<svelte:window on:keydown={navigateResults} />

<section
  bind:this={listPane}
  class:editor-open={Boolean($notesStore.selected)}
  class="note-list-pane"
  class:board={mode === "keep"}
  class:directory={mode === "notion"}
  class:section-pages={mode === "onenote"}
  aria-label={t("noteList", $preferencesStore.language)}
>
  <div class="note-list-titlebar">
    <div class="note-list-titlebar__heading">
      <div class="note-list-titlebar__copy">
        <div class="note-list-titlebar__title-line">
          <h1 title={viewTitle}>{viewTitle}</h1>
          <span role="status">{selectedCount > 0
            ? `${selectedCount} ${t("selectedNotes", $preferencesStore.language)}`
            : $notesStore.opening ? t("openingNote", $preferencesStore.language)
            : $notesStore.loading
              ? t("loadingNotes", $preferencesStore.language)
              : `${$notesStore.notes.length} ${t("notes", $preferencesStore.language)}`}</span>
        </div>
        {#if activeFolderPath.length > 0}
          <nav
            class="note-list-breadcrumb"
            aria-label={t("notebookPath", $preferencesStore.language)}
          >
            {#each activeFolderPath as folder, index (folder.id)}
              {#if index > 0}
                <ChevronRight size={13} strokeWidth={2} aria-hidden="true" />
              {/if}
              {#if index < activeFolderPath.length - 1}
                <button
                  type="button"
                  title={folder.name}
                  on:click={() => void selectFolder(folder.id)}
                >
                  {folder.name}
                </button>
              {:else}
                <span title={folder.name}>{folder.name}</span>
              {/if}
            {/each}
          </nav>
        {/if}
      </div>
    </div>
    {#if $notesStore.filter !== "trash"}
      <button
        class="note-list-titlebar__new"
        type="button"
        aria-label={newLabel}
        aria-busy={creatingNote}
        title={newLabel}
        disabled={creatingNote}
        on:click={() => void createNote()}
      >
        <Plus size={18} strokeWidth={2} aria-hidden="true" />
        <span>{newLabel}</span>
      </button>
    {/if}
  </div>

  <div class="note-list-toolbar">
    <div class="note-list-search" role="search" aria-label={t("searchNotes", $preferencesStore.language)}>
      <Search size={16} strokeWidth={1.8} aria-hidden="true" />
      <input
        type="search"
        id="note-search"
        bind:this={searchInput}
        enterkeyhint="search"
        autocomplete="off"
        aria-label={t("searchNotes", $preferencesStore.language)}
        placeholder={t("searchNotes", $preferencesStore.language)}
        value={$notesStore.search}
        on:input={(event) => notesStore.setSearch(event.currentTarget.value)}
      />
      {#if $notesStore.search}
        <button
          class="note-list-search__clear"
          type="button"
          aria-label={$preferencesStore.language === "zh" ? "清除搜索" : "Clear search"}
          on:click={clearSearch}
        >
          <X size={15} strokeWidth={1.8} aria-hidden="true" />
        </button>
      {:else}
        <kbd class="search-shortcut" aria-hidden="true">/</kbd>
      {/if}
    </div>
    <div class="note-list-toolbar__actions">
      {#if $notesStore.filter === "trash" && $notesStore.notes.length > 0}
        <button class="note-list-danger-tool" type="button" on:click={emptyTrash}>
          {t("emptyTrash", $preferencesStore.language)}
        </button>
      {/if}
      <button
        class:active={calendarOpen || calendarFilterActive}
        class="note-list-filter-tool"
        type="button"
        aria-label={t("calendarView", $preferencesStore.language)}
        title={t("calendarView", $preferencesStore.language)}
        aria-expanded={calendarOpen}
        aria-controls="note-calendar-region"
        on:click={() => togglePanel("calendar")}
      >
        <CalendarDays size={16} strokeWidth={1.8} aria-hidden="true" />
        {#if calendarFilterActive}
          <span>1</span>
        {/if}
      </button>
      <button
        class:active={filterPanelOpen || advancedFilterCount > 0}
        class="note-list-filter-tool"
        type="button"
        aria-label={t("searchFilters", $preferencesStore.language)}
        title={t("searchFilters", $preferencesStore.language)}
        aria-expanded={filterPanelOpen}
        aria-controls="note-search-filters"
        on:click={() => togglePanel("filters")}
      >
        <SlidersHorizontal size={16} strokeWidth={1.8} aria-hidden="true" />
        {#if advancedFilterCount > 0}
          <span>{advancedFilterCount}</span>
        {/if}
      </button>
    </div>
  </div>

  {#if filtered}
    <div class="note-list-filter-summary">
      <span>{$preferencesStore.language === "zh" ? "正在筛选笔记" : "Filtered notes"}</span>
      <button type="button" on:click={() => void notesStore.clearSearchFilters()}>
        {t("clearSearchFilters", $preferencesStore.language)}
        <X size={13} strokeWidth={1.8} aria-hidden="true" />
      </button>
    </div>
  {/if}

  <div class="note-list-content" aria-busy={$notesStore.loading || $notesStore.opening}>
  {#if mode === "keep" && $notesStore.filter === "all" && !filtered}
    <slot name="capture" />
  {/if}
  {#if calendarOpen}
    <section id="note-calendar-region" aria-label={t("calendarView", $preferencesStore.language)}>
      <NoteCalendar {onOpenDailyNote} {dailyNoteBusy} />
    </section>
  {/if}

  {#if filterPanelOpen}
    <div class="note-list-filter-panel" id="note-search-filters">
      <label class="note-list-filter-field">
        <span>{t("titleKeyword", $preferencesStore.language)}</span>
        <input
          type="search"
          value={$notesStore.searchFilters.title}
          on:input={(event) =>
            notesStore.setSearchFilters({ title: event.currentTarget.value })}
        />
      </label>
      <section class="note-list-filter-field">
        <span>{t("tags", $preferencesStore.language)}</span>
        {#if $tagsStore.length}
          <div class="note-list-filter-tags">
            {#each $tagsStore as tag (tag.id)}
              <button
                class:active={$notesStore.searchFilters.tags.includes(tag.name)}
                type="button"
                aria-pressed={$notesStore.searchFilters.tags.includes(tag.name)}
                on:click={() => void toggleSearchTag(tag.name)}
              >
                {tag.name}
              </button>
            {/each}
          </div>
        {:else}
          <p>{t("noTags", $preferencesStore.language)}</p>
        {/if}
      </section>
      <div class="note-list-filter-grid">
        <label class="note-list-filter-field">
          <span>{t("createdFrom", $preferencesStore.language)}</span>
          <input
            type="date"
            value={$notesStore.searchFilters.createdFrom}
            on:change={(event) =>
              notesStore.setSearchFilters({ createdFrom: event.currentTarget.value })}
          />
        </label>
        <label class="note-list-filter-field">
          <span>{t("createdTo", $preferencesStore.language)}</span>
          <input
            type="date"
            value={$notesStore.searchFilters.createdTo}
            on:change={(event) =>
              notesStore.setSearchFilters({ createdTo: event.currentTarget.value })}
          />
        </label>
        <label class="note-list-filter-field">
          <span>{t("updatedFrom", $preferencesStore.language)}</span>
          <input
            type="date"
            value={$notesStore.searchFilters.updatedFrom}
            on:change={(event) =>
              notesStore.setSearchFilters({ updatedFrom: event.currentTarget.value })}
          />
        </label>
        <label class="note-list-filter-field">
          <span>{t("updatedTo", $preferencesStore.language)}</span>
          <input
            type="date"
            value={$notesStore.searchFilters.updatedTo}
            on:change={(event) =>
              notesStore.setSearchFilters({ updatedTo: event.currentTarget.value })}
          />
        </label>
      </div>
      <button
        class="note-list-filter-clear"
        type="button"
        disabled={$notesStore.search === "" && advancedFilterCount === 0}
        on:click={() => void notesStore.clearSearchFilters()}
      >
        {t("clearSearchFilters", $preferencesStore.language)}
      </button>
    </div>
  {/if}

  {#if selectedCount > 0 && showNotes}
    <div class="note-list-selection-bar">
      <span>{selectedCount} {t("selectedNotes", $preferencesStore.language)}</span>
      <div class="note-list-selection-bar__actions">
        <button
          class="note-list-selection-tool"
          type="button"
          disabled={selectedCount === $notesStore.notes.length}
          aria-label={t("selectAll", $preferencesStore.language)}
          title={t("selectAll", $preferencesStore.language)}
          on:click={selectAllVisible}
        >
          <CheckSquare size={15} strokeWidth={2} aria-hidden="true" />
        </button>
        <button
          class="note-list-selection-tool"
          type="button"
          aria-label={t("clearAllSelection", $preferencesStore.language)}
          title={t("clearAllSelection", $preferencesStore.language)}
          on:click={clearSelection}
        >
          <Square size={15} strokeWidth={2} aria-hidden="true" />
        </button>
        <button
          class="note-list-selection-tool"
          type="button"
          aria-label={t("moveToNotebookGroup", $preferencesStore.language)}
          title={t("moveToNotebookGroup", $preferencesStore.language)}
          on:click={openMovePane}
        >
          <FolderInput size={15} strokeWidth={2} aria-hidden="true" />
        </button>
        <button
          class="danger note-list-selection-tool"
          type="button"
          aria-label={t("deleteSelectedNotes", $preferencesStore.language)}
          title={t("deleteSelectedNotes", $preferencesStore.language)}
          on:click={() => void deleteSelected()}
        >
          <Trash2 size={15} strokeWidth={2} aria-hidden="true" />
        </button>
      </div>
    </div>
  {/if}

  {#if $notesStore.error}
    <div class="note-list-message" role="alert">
      <p>{$notesStore.error}</p>
      <button type="button" on:click={() => void notesStore.load()}>
        {$preferencesStore.language === "zh" ? "重试" : "Try again"}
      </button>
    </div>
  {/if}
  {#if $notesStore.loading && !showNotes}
    <div class="note-list-message" role="status">{t("loadingNotes", $preferencesStore.language)}</div>
  {:else if $notesStore.notes.length === 0 && !$notesStore.error}
    <EmptyState
      filter={$notesStore.filter}
      folderActive={Boolean($notesStore.folderID)}
      showCreate={$notesStore.filter === "all"}
      busy={creatingNote}
      {filtered}
      onClearFilters={() => void notesStore.clearSearchFilters()}
      onCreate={() => void createNote()}
    />
  {:else if showNotes && mode === "notion"}
    <PageDirectory notes={rows} {limit} folders={folderByID} selectedIDs={selectedNoteIDs} onToggle={toggleSelected} search={$notesStore.search.trim()} />
  {:else if showNotes}
    <div class="note-card-list">
      {#each groupedNotes as group (group.label)}
        <section class="note-group" aria-label={group.label}>
          <h2>{group.label}</h2>
          {#each group.notes as note (note.id)}
            <NoteCard
              {note}
              {mode}
              search={$notesStore.search.trim()}
              active={$notesStore.selected?.id === note.id}
              selected={selectedNoteIDs.includes(note.id)}
              selectionMode={selectedCount > 0}
              dragNoteIDs={selectedNoteIDs}
              onToggleSelected={toggleSelected}
              onToggleStar={toggleNoteStar}
              onDelete={deleteNoteFromList}
            />
          {/each}
        </section>
      {/each}
    </div>
  {/if}
  {#if showNotes && limit < rows.length}
    <button class="more-notes" type="button" use:observeMore on:click={() => limit += batchSize}>
      {t("moreNotes", $preferencesStore.language)} · {limit} / {rows.length}
    </button>
  {/if}
  </div>
</section>

<style>
  .more-notes { width: 100%; min-height: 48px; color: var(--color-ink-accent); }
  .board, .directory {
    padding: clamp(16px, 3vw, 40px) clamp(14px, 3vw, 48px) 8px;
  }
  .directory { background: var(--color-card); }
  .board .note-list-titlebar h1, .directory .note-list-titlebar h1 {
    font-size: clamp(23px, 2vw, 32px);
    letter-spacing: -.035em;
  }
  .board .note-list-toolbar, .directory .note-list-toolbar { margin-block: 6px 12px; }
  .board .note-group { grid-template-columns: repeat(auto-fill, minmax(min(100%, 220px), 1fr)); gap: 12px; }
  @media (min-width: 360px) and (max-width: 600px) {
    .board .note-group { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
  }
  .board .note-group h2 {
    position: static;
    grid-column: 1 / -1;
    padding: 8px 0 0;
    margin: 0;
    background: transparent;
  }
  :is(.board, .directory) :is(#note-calendar-region, .note-list-filter-panel) { max-width: 440px; }
  .section-pages .note-group { gap: 0; }
  .section-pages .note-group h2 { background: var(--section-wash); color: var(--section-ink); border-radius: 5px; }
  @media (min-width: 961px) {
    .directory { padding-inline: max(32px, calc((100% - 1040px) / 2)); }
  }
  .note-list-titlebar,
  .note-list-toolbar,
  .note-list-filter-summary {
    flex-shrink: 0;
  }

  .note-list-titlebar__title-line {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 3px 8px;
  }

  .note-list-titlebar__title-line > span {
    font-variant-numeric: tabular-nums;
    font-size: 12px;
    color: var(--color-text-sub);
  }

  .note-list-titlebar__new {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    flex: 0 0 auto;
    width: auto;
    min-width: 40px;
    min-height: 40px;
    padding-inline: 9px;
  }

  .note-list-titlebar__new span {
    color: inherit;
    font-size: 12px;
    font-weight: 600;
    white-space: nowrap;
  }

  .note-list-search {
    height: 44px;
    grid-template-columns: 16px minmax(0, 1fr) auto;
  }

  .note-list-search input::-webkit-search-cancel-button {
    display: none;
  }

  .note-list-search__clear {
    width: 32px;
    min-height: 36px;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--radius-control);
    background: transparent;
    color: var(--color-text-sub);
    padding: 0;
  }

  .note-list-filter-summary {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 2px 8px;
    margin-top: 6px;
    color: var(--color-text-sub);
    font-size: 11px;
  }

  .note-list-filter-summary button {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    min-height: 36px;
    border: 0;
    border-radius: var(--radius-control);
    background: transparent;
    color: var(--color-ink-accent);
    padding: 0 5px;
    font-size: 11px;
  }

  .note-list-content {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    overflow-x: hidden;
    overscroll-behavior: contain;
    scrollbar-gutter: stable;
    margin: 8px -3px 0;
    padding: 0 3px max(16px, env(safe-area-inset-bottom));
  }

  .note-card-list {
    margin: 0;
    overflow: visible;
    padding: 0;
    scrollbar-gutter: auto;
  }

  .note-list-selection-bar {
    position: sticky;
    top: 0;
    z-index: 4;
    flex-wrap: wrap;
    margin-top: 0;
    background: var(--color-card);
  }

  .note-list-message {
    padding: 20px 8px;
    overflow-wrap: anywhere;
  }

  .note-list-message p {
    margin: 0 0 12px;
  }

  .note-list-message button {
    min-height: 40px;
    border: 1px solid var(--color-divider);
    border-radius: var(--radius-control);
    background: var(--color-card);
    color: var(--color-text-secondary);
    padding: 0 14px;
  }

  @media (max-width: 960px), (pointer: coarse) {
    .note-list-titlebar__new,
    .note-list-message button,
    .note-list-filter-summary button,
    .note-list-search__clear {
      min-height: 44px;
    }

    .note-list-search__clear {
      width: 44px;
    }

    .note-list-search {
      height: 48px;
      padding-inline-end: 2px;
    }

    .note-list-search input {
      font-size: 16px;
    }
  }

  @media (max-width: 960px) {
    .note-list-pane {
      padding-inline: max(12px, env(safe-area-inset-left)) max(12px, env(safe-area-inset-right));
      border-bottom: 0;
    }
  }
</style>
