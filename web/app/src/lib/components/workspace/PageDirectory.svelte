<script lang="ts">
  import { ArrowDown, ArrowDownUp, ArrowUp, FileText, LockKeyhole } from "@lucide/svelte";
  import type { Folder, Note } from "../../api/types";
  import { notesStore } from "../../stores/notes";
  import { preferencesStore, t } from "../../stores/preferences";
  import { noteDates } from "./noteDates";
  import { matchExcerpt, notePreview, previewLocked } from "./notePreview";

  export let limit = 40;
  export let notes: Note[];
  export let folders: Map<string, Folder>;
  export let selectedIDs: string[];
  export let onToggle: (id: string) => void;
  export let search: string;

  type Column = "title" | "folder" | "updated";
  const columns = [
    { key: "title", label: "pageName" }, { key: "folder", label: "notebook" }, { key: "updated", label: "lastEdited" },
  ] as const;
  let sort: Column = "updated";
  let ascending = false;
  $: language = $preferencesStore.language;
  $: dates = noteDates(language, $preferencesStore.timeZone);
  $: collator = new Intl.Collator(language, { numeric: true, sensitivity: "base" });
  $: pages = notes.map((note) => ({
    note,
    title: note.title || t("untitled", language),
    folder: folders.get(note.folder_id ?? "")?.name ?? t("unfiledNotes", language),
    updated: new Date(note.updated_at),
  })).sort((a, b) => {
    const order = sort === "updated" ? a.updated.getTime() - b.updated.getTime() : collator.compare(a[sort], b[sort]);
    return ascending ? order : -order;
  });

  function orderBy(key: Column) {
    ascending = sort === key ? !ascending : key !== "updated";
    sort = key;
  }
</script>

<table class="page-directory" aria-label={t("pages", language)}>
  <thead>
    <tr>
      {#each columns as column}
        <th scope="col" class:folder-column={column.key === "folder"} aria-sort={sort === column.key ? ascending ? "ascending" : "descending" : undefined}>
          <button type="button" on:click={() => orderBy(column.key)}>
            {t(column.label, language)}
            {#if sort === column.key}
              <svelte:component this={ascending ? ArrowUp : ArrowDown} size={14} aria-hidden="true" />
            {/if}
          </button>
          {#if column.key === "title"}
            <label class="mobile-sort">
              {t("pageName", language)} <ArrowDownUp size={14} aria-hidden="true" />
              <select aria-label={language === "zh" ? "页面排序" : "Sort pages"} value={sort + (ascending ? "-asc" : "-desc")}
                on:change={(event) => {
                  const [key, direction] = event.currentTarget.value.split("-");
                  sort = key as Column;
                  ascending = direction === "asc";
                }}>
                {#each columns as field}
                  <option value={field.key + "-asc"}>{t(field.label, language)} · {language === "zh" ? "升序" : "Ascending"}</option>
                  <option value={field.key + "-desc"}>{t(field.label, language)} · {language === "zh" ? "降序" : "Descending"}</option>
                {/each}
              </select>
            </label>
          {/if}
        </th>
      {/each}
      <th scope="col"><span class="visually-hidden">{t("selectAll", language)}</span></th>
    </tr>
  </thead>
  <tbody>
    {#each pages.slice(0, limit) as page (page.note.id)}
      {@const title = matchExcerpt(page.title, search)}
      <tr data-note-id={page.note.id} class:selected={selectedIDs.includes(page.note.id)}>
        <td>
          <button type="button" data-open-note aria-label={page.title}
            on:click={() => selectedIDs.length ? onToggle(page.note.id) : notesStore.select(page.note)}>
            <svelte:component this={previewLocked(page.note) ? LockKeyhole : FileText} size={17} strokeWidth={1.6} aria-hidden="true" />
            <span class="page-copy">
              <strong>{title.before}{#if title.match}<mark>{title.match}</mark>{/if}{title.after}</strong>
              {#if !search}<small class="mobile-folder">{page.folder}</small>{/if}
              {#if search}
                {@const excerpt = matchExcerpt(notePreview(page.note, { empty: t("contentEmpty", language), locked: t("noteLocked", language) }, search), previewLocked(page.note) ? "" : search)}
                <small>{excerpt.before}{#if excerpt.match}<mark>{excerpt.match}</mark>{/if}{excerpt.after}</small>
              {/if}
            </span>
          </button>
        </td>
        <td class="folder-column" title={page.folder}>{page.folder}</td>
        <td><time datetime={page.note.updated_at}>{dates.short(page.updated)}</time></td>
        <td><label>
          <input type="checkbox" checked={selectedIDs.includes(page.note.id)} aria-label={(language === "zh" ? "选择页面 " : "Select page ") + page.title} on:change={() => onToggle(page.note.id)} />
        </label></td>
      </tr>
    {/each}
  </tbody>
</table>

<style>
  .page-directory { width: 100%; border-collapse: collapse; table-layout: fixed; font-size: 14px; }
  th, td { border-bottom: 1px solid var(--color-divider); text-align: start; }
  th { color: var(--color-text-sub); font-size: 12px; font-weight: 500; }
  th:first-child { width: 49%; }
  th:last-child { width: 44px; }
  td { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--color-text-sub); }
  th button, td button {
    min-width: 0;
    min-height: 44px;
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    border: 0;
    padding: 6px 8px;
    border-radius: 4px;
    background: transparent;
    color: inherit;
    text-align: start;
  }
  td button { min-height: 50px; color: var(--color-text); }
  td button :global(svg) { flex: none; color: var(--color-text-sub); }
  .page-copy, strong, small { min-width: 0; overflow: hidden; text-overflow: ellipsis; display: block; }
  strong { font-weight: 580; }
  small { color: var(--color-text-sub); font-size: 12px; margin-top: 4px; }
  td + td { padding-inline-start: 8px; font-size: 13px; }
  td:last-child { padding: 0; }
  label { display: grid; place-items: center; min-height: 48px; cursor: pointer; }
  input { accent-color: var(--color-ink-accent); width: 16px; height: 16px; }
  time { font-variant-numeric: tabular-nums; }
  .mobile-sort, .mobile-folder { display: none; }
  tr.selected { background: var(--color-surface-secondary); }
  @media (hover: hover) and (pointer: fine) {
    tbody tr:hover { background: var(--color-surface-secondary); }
  }
  @media (max-width: 620px) {
    th:first-child button { display: none; }
    .mobile-sort { position: relative; display: flex; justify-content: start; gap: 8px; padding-inline-start: 8px; }
    .mobile-sort select { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; }
    .mobile-sort:has(:focus-visible) { outline: 2px solid var(--color-focus); outline-offset: -2px; }
    .mobile-folder { display: block; }
    .folder-column { display: none; }
    th:first-child { width: auto; }
    th:nth-child(3) { width: 100px; }
  }
</style>
