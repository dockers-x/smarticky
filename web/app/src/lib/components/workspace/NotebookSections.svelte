<script lang="ts">
  import { BookOpen, BookPlus, ChevronDown, Plus } from "@lucide/svelte";
  import { inputDialog, notify } from "../../stores/dialogs";
  import { buildFolderPath, buildFolderTree, flattenFolderTree, foldersStore } from "../../stores/folders";
  import { notesStore } from "../../stores/notes";
  import { preferencesStore, t } from "../../stores/preferences";

  export let onSelect: (id: string | null) => Promise<void>;

  $: language = $preferencesStore.language;
  $: tree = buildFolderTree($foldersStore.folders);
  $: byID = new Map($foldersStore.folders.map((folder) => [folder.id, folder]));
  $: folderID = $notesStore.folderID;
  $: folder = byID.get(folderID ?? "");
  $: book = folder && buildFolderPath(folder, byID)[0];
  $: branch = tree.find((item) => item.folder.id === book?.id);
  $: sections = branch ? flattenFolderTree(branch.children) : [];
  $: scoped = $notesStore.filter !== "all" || $notesStore.searchFilters.tags.length > 0;
  $: bookValue = book?.id ?? (folderID === "unfiled" ? "unfiled" : scoped ? "scope" : "");
  let adding = false;

  async function addFolder(parentID: string | null) {
    if (adding) return;
    adding = true;
    try {
      const name = await inputDialog({
        title: t(parentID ? "newSection" : "newNotebook", language),
        label: t("folderName", language),
        confirmLabel: t("add", language),
        cancelLabel: t("cancel", language),
        requiredMessage: t("folderNameRequired", language),
      });
      if (!name) return;
      const created = await foldersStore.create({ name, parent_id: parentID });
      await onSelect(created.id);
    } catch {
      notify(t("folderCreateFailed", language), "error");
    } finally {
      adding = false;
    }
  }
</script>

<nav class="notebook-sections" aria-label={t("sections", language)}>
  <div class="book-picker">
    <BookOpen size={18} strokeWidth={1.7} aria-hidden="true" />
    <select aria-label={t("notebook", language)} value={bookValue} on:change={(event) => {
      const next = event.currentTarget.value || null;
      event.currentTarget.value = bookValue;
      void onSelect(next);
    }}>
      {#if scoped}<option value="scope" disabled>{t($notesStore.filter === "trash" ? "trash" : $notesStore.filter === "starred" ? "starred" : "tags", language)}</option>{/if}
      <option value="">{t("allNotes", language)}</option>
      <option value="unfiled">{t("unfiledNotes", language)}</option>
      {#each tree as item (item.folder.id)}<option value={item.folder.id}>{item.folder.name}</option>{/each}
    </select>
    <ChevronDown size={14} aria-hidden="true" />
  </div>
  <button type="button" class="add-book" disabled={adding} aria-label={t("newNotebook", language)} title={t("newNotebook", language)} on:click={() => void addFolder(null)}>
    <BookPlus size={18} strokeWidth={1.7} aria-hidden="true" />
  </button>
  <div class="section-tabs">
    {#if book}
      <button type="button" aria-pressed={folderID === book.id} on:click={() => void onSelect(book!.id)}>{t("notebookPages", language)}</button>
      {#each sections as section (section.id)}
        {@const name = buildFolderPath(byID.get(section.id)!, byID).slice(1).map((part) => part.name).join(" / ")}
        <button type="button" title={name} aria-pressed={section.id === folderID} on:click={() => void onSelect(section.id)}>{name}</button>
      {/each}
      {#if book.depth < $foldersStore.settings.max_depth}
        <button type="button" class="add-section" disabled={adding} on:click={() => void addFolder(book!.id)}>
          <Plus size={15} aria-hidden="true" />{t("newSection", language)}
        </button>
      {/if}
    {:else}
      <button type="button" aria-pressed={folderID === "unfiled"} on:click={() => void onSelect("unfiled")}>{t("unfiledNotes", language)}</button>
      {#each tree as item (item.folder.id)}
        <button type="button" title={item.folder.name} on:click={() => void onSelect(item.folder.id)}>{item.folder.name}</button>
      {/each}
    {/if}
  </div>
</nav>

<style>
  .notebook-sections {
    display: flex;
    flex: none;
    align-items: center;
    min-width: 0;
    gap: 4px;
    padding-inline: max(10px, env(safe-area-inset-left)) max(10px, env(safe-area-inset-right));
    border-bottom: 1px solid var(--color-divider);
    background: var(--color-card);
    color: var(--color-text-secondary);
  }
  .book-picker { display: flex; position: relative; align-items: center; gap: 7px; min-width: 0; color: var(--section-ink); }
  .book-picker select {
    appearance: none; cursor: pointer;
    max-width: min(190px, 28vw); min-height: 44px;
    padding: 0 20px 0 0; border: 0; background: transparent; color: var(--color-text);
    text-overflow: ellipsis; font: 600 13px var(--font-ui);
  }
  .book-picker option { color: var(--color-text); background: var(--color-card); }
  .book-picker :global(svg:last-child) { position: absolute; right: 2px; pointer-events: none; }
  button { min-height: 44px; border: 0; background: transparent; color: inherit; font-size: 13px; }
  .add-book { display: grid; place-items: center; flex: none; width: 44px; border-inline-end: 1px solid var(--color-divider); }
  .section-tabs { min-width: 0; display: flex; align-items: end; gap: 3px; overflow-x: auto; scrollbar-width: thin; }
  .section-tabs button { flex: none; max-width: 28ch; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; padding-inline: 14px; }
  .section-tabs button[aria-pressed="true"] { color: var(--section-ink); background: var(--section-wash); box-shadow: inset 0 -3px var(--section-ink); font-weight: 650; }
  .section-tabs .add-section { display: inline-flex; align-items: center; gap: 5px; }
  @media (hover: hover) and (pointer: fine) { button:hover { background: var(--color-surface-secondary); } }
</style>
