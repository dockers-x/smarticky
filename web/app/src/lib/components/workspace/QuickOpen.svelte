<script lang="ts">
  import { CalendarPlus, Columns3, FileText, LayoutGrid, Lock, Moon, Network, NotebookTabs, Plus, Search, Settings, X } from "@lucide/svelte";
  import { onDestroy, onMount, tick } from "svelte";
  import { findNotesQuickly } from "../../api/noteNavigation";
  import type { NoteMetadata } from "../../api/types";
  import { foldersStore } from "../../stores/folders";
  import { preferencesStore, t } from "../../stores/preferences";

  export let recentIDs: string[];
  export let commands: { id: string; label: string; keywords?: string }[];
  export let onClose: (id?: string) => void;

  type Option = { id: string; label: string; detail?: string; note?: NoteMetadata };
  const actionIcons: Partial<Record<string, typeof Plus>> = {
    today: CalendarPlus, new: Plus, index: Network, theme: Moon, settings: Settings,
    classic: Columns3, keep: LayoutGrid, notion: FileText, onenote: NotebookTabs,
  };
  let groups: { id: string; title: string; options: Option[] }[];
  let panel: HTMLDialogElement;
  let list: HTMLUListElement;
  let query = "";
  let notes: NoteMetadata[] = [];
  let loading = false;
  let failed = false;
  let activeID = "";
  let chosen: string | undefined;
  let pending: ReturnType<typeof setTimeout> | undefined;
  let controller: AbortController | undefined;

  $: language = $preferencesStore.language;
  $: text = query.trim();
  $: commandOptions = commands.filter((command) =>
    `${command.label} ${command.keywords ?? ""}`.toLowerCase().includes(text.toLowerCase()),
  );
  $: folders = new Map($foldersStore.folders.map((folder) => [folder.id, folder.name]));
  $: noteOptions = notes.map((note): Option => ({
    id: `note:${note.id}`,
    label: note.title || t("untitled", language),
    detail: [note.folder_id ? folders.get(note.folder_id) : null, note.daily_date].filter(Boolean).join(" · "),
    note,
  }));
  $: groups = [
    { id: "notes", title: t(text ? "notes" : "recentNotes", language), options: noteOptions },
    { id: "commands", title: t("quickOpenActions", language), options: commandOptions },
  ];
  $: options = groups.flatMap((group) => group.options);
  $: activeOption = options.find((option) => option.id === activeID) ?? options[0];
  $: lookup(text, recentIDs);

  onMount(() => panel.showModal());
  onDestroy(cancelLookup);

  function cancelLookup(): void {
    clearTimeout(pending);
    controller?.abort();
  }

  function lookup(text: string, ids: string[]): void {
    cancelLookup();
    notes = [];
    failed = false;
    activeID = "";
    loading = Boolean(text || ids.length);
    if (!loading) return;

    const request = new AbortController();
    controller = request;
    pending = setTimeout(async () => {
      try {
        const matches = await findNotesQuickly(text, ids, request.signal);
        if (!request.signal.aborted) notes = matches;
      } catch {
        if (!request.signal.aborted) failed = true;
      } finally {
        if (!request.signal.aborted) loading = false;
      }
    }, text ? 120 : 0);
  }

  function updateQuery(event: Event): void {
    if ((event as InputEvent).isComposing) return;
    query = (event.currentTarget as HTMLInputElement).value;
  }

  function choose(option: Option): void {
    chosen = option.id;
    panel.close();
  }

  async function handleKeys(event: KeyboardEvent): Promise<void> {
    if (event.defaultPrevented || event.isComposing || event.keyCode === 229 || !options.length) return;
    if (event.key === "Enter" && activeOption) {
      event.preventDefault();
      if (loading && !text && !activeID) return;
      choose(activeOption);
      return;
    }
    const direction = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
    if (!direction) return;
    event.preventDefault();
    activeID = options[(options.indexOf(activeOption) + direction + options.length) % options.length].id;
    await tick();
    list?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest" });
  }
</script>

<dialog class="quick-open" bind:this={panel} aria-labelledby="quick-open-title" on:close={() => onClose(chosen)}>
  <header>
    <h1 id="quick-open-title">{t("quickOpen", language)}</h1>
    <button class="quick-open__close" type="button" aria-label={t("closeDialog", language)} on:click={() => panel.close()}>
      <X size={18} aria-hidden="true" />
    </button>
  </header>
  <label class="quick-open__search">
    <Search size={19} aria-hidden="true" />
    <span class="visually-hidden">{t("quickOpenQuery", language)}</span>
    <!-- svelte-ignore a11y_autofocus -->
    <input type="text" role="combobox" aria-autocomplete="list" aria-controls="quick-open-results"
      aria-expanded={true} aria-activedescendant={activeOption ? `quick-${activeOption.id}` : undefined}
      maxlength="240" autocomplete="off" spellcheck="false" autofocus
      placeholder={t("quickOpenQuery", language)} on:input={updateQuery} on:compositionend={updateQuery} on:keydown={handleKeys} />
  </label>
  <ul class="quick-open__results" id="quick-open-results" role="listbox" aria-label={t("quickOpenResults", language)} bind:this={list}>
    {#each groups as group (group.id)}
      {#if group.options.length}
        <li role="presentation">
          <p class="quick-open__section" id={`quick-group-${group.id}`}>{group.title}</p>
          <ul role="group" aria-labelledby={`quick-group-${group.id}`}>
            {#each group.options as option (option.id)}
              <li role="presentation">
                <button class="quick-open__option" type="button" role="option" tabindex="-1"
                  id={`quick-${option.id}`} aria-selected={activeOption?.id === option.id} on:click={() => choose(option)}>
                  {#if option.note?.content_redacted}<Lock size={17} aria-hidden="true" />
                  {:else if option.note?.daily_date}<CalendarPlus size={17} aria-hidden="true" />
                  {:else if option.note}<FileText size={17} aria-hidden="true" />
                  {:else}<svelte:component this={actionIcons[option.id] ?? Search} size={17} aria-hidden="true" />{/if}
                  <span>{option.label}</span>
                  {#if option.detail}<small>{option.detail}</small>{/if}
                </button>
              </li>
            {/each}
          </ul>
        </li>
      {/if}
    {/each}
  </ul>
  <div class="quick-open__status" role="status">
    {#if failed}
      {t("loadNotesFailed", language)} <button type="button" on:click={() => lookup(text, recentIDs)}>{t("quickOpenRetry", language)}</button>
    {:else if loading}{t("loading", language)}…
    {:else if !options.length}{t("quickOpenNoResults", language)}{/if}
  </div>
  {#if options.length}
    <footer aria-hidden="true"><span><kbd>↑</kbd> <kbd>↓</kbd> {t("quickOpenNavigate", language)}</span><span><kbd>↵</kbd> {t("quickOpenSelect", language)}</span></footer>
  {/if}
</dialog>

<style>
  .quick-open {
    box-sizing: border-box;
    inset: max(12px, min(12dvh, calc(var(--app-height, 100dvh) * .12))) 0 auto;
    width: min(calc(100% - 24px), 560px);
    max-height: calc(var(--app-height, 100dvh) - max(34px, min(12dvh, calc(var(--app-height, 100dvh) * .12))) - 16px);
    margin: 0 auto;
    padding: 0;
    border: 1px solid var(--color-divider-em);
    border-radius: 16px;
    color: var(--color-text);
    background: var(--color-card);
    box-shadow: var(--shadow-panel);
    overscroll-behavior: contain;
    overflow: auto;
  }
  .quick-open[open] { display: grid; grid-template-rows: auto auto minmax(0, 1fr) auto auto; }
  .quick-open::backdrop { background: var(--color-backdrop); overflow: hidden; overscroll-behavior: contain; }
  header, .quick-open__search, footer { display: flex; align-items: center; }
  header { justify-content: space-between; padding: 4px 8px 0 16px; }
  h1 { margin: 0; font-size: 14px; line-height: 1.3; font-weight: 650; }
  .quick-open__close {
    display: grid;
    place-items: center;
    min-width: 40px;
    min-height: 40px;
    padding: 0;
    color: var(--color-text-secondary);
    border: 0;
    border-radius: 7px;
    background: transparent;
  }
  .quick-open__search {
    gap: 10px;
    margin: 0 12px 6px;
    padding-inline: 10px;
    color: var(--color-text-secondary);
    border: 1px solid var(--color-divider-em);
    border-radius: 9px;
    background: var(--color-surface-secondary);
  }
  .quick-open__search:focus-within { outline: 2px solid var(--color-focus); outline-offset: 1px; }
  .quick-open__search input {
    width: 100%; min-width: 0; min-height: 44px; padding: 0;
    border: 0; outline: 0; background: transparent; color: var(--color-text);
    font: inherit; font-size: 16px;
  }
  .quick-open__search input::placeholder { color: var(--color-text-secondary); }
  ul { list-style: none; margin: 0; padding: 0; }
  .quick-open__results { overflow: auto; overscroll-behavior: contain; padding-inline: 8px; }
  .quick-open__section { margin: 6px 8px 2px; color: var(--color-text-secondary); font-size: 13px; }
  .quick-open__option {
    display: grid;
    grid-template-columns: 18px minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px;
    width: 100%; min-height: 42px; padding: 7px 10px;
    color: var(--color-text);
    border: 1px solid transparent;
    border-radius: 8px;
    background: transparent;
    font: inherit; font-size: 14px; text-align: start;
  }
  .quick-open__option span, .quick-open__option small { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .quick-open__option small { max-width: min(28vw, 13rem); color: var(--color-text-secondary); font-size: 13px; }
  .quick-open__option[aria-selected="true"] { border-color: var(--color-divider-em); background: var(--color-surface-secondary); }
  .quick-open__option[aria-selected="true"] :global(svg) { color: var(--color-text); }
  .quick-open__option :global(svg) { color: var(--color-text-secondary); }
  .quick-open__status { color: var(--color-text-secondary); font-size: 14px; }
  .quick-open__status:not(:empty) { padding: 10px 16px; }
  .quick-open__status button { margin-inline-start: 4px; }
  footer { gap: 16px; margin-top: 4px; padding: 8px 16px; border-top: 1px solid var(--color-divider); color: var(--color-text-secondary); font-size: 13px; }
  kbd { font: inherit; }
  @media (hover: hover) and (pointer: fine) {
    .quick-open__close:hover, .quick-open__option:hover { background: var(--color-surface-secondary); }
  }
  @media (hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference) {
    .quick-open button:active { transform: scale(.985); }
  }
  @media (pointer: coarse) {
    .quick-open__close, .quick-open__option { min-height: 44px; }
    footer { display: none; }
  }
</style>
