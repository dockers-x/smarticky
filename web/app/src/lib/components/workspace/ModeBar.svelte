<script lang="ts">
  import { Columns3, FileText, LayoutGrid, NotebookTabs, Search } from "@lucide/svelte";
  import { preferencesStore, t, workspaceModes, type WorkspaceMode } from "../../stores/preferences";

  export let onSelect: (mode: WorkspaceMode) => void;
  export let onQuickOpen: () => void = () => {};

  const shortcut = typeof navigator !== "undefined" && /Mac|iPad|iPhone/.test(navigator.platform) ? "⌘K" : "Ctrl+K";

  const choices = {
    classic: { icon: Columns3, label: "classicMode" },
    keep: { icon: LayoutGrid, label: "keepMode" },
    notion: { icon: FileText, label: "notionMode" },
    onenote: { icon: NotebookTabs, label: "onenoteMode" },
  } as const;

  function navigate(event: KeyboardEvent, index: number) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.isComposing) return;
    let next: number;
    switch (event.key) {
      case "ArrowUp":
      case "ArrowLeft": next = (index + workspaceModes.length - 1) % workspaceModes.length; break;
      case "ArrowDown":
      case "ArrowRight": next = (index + 1) % workspaceModes.length; break;
      case "Home": next = 0; break;
      case "End": next = workspaceModes.length - 1; break;
      default: return;
    }
    event.preventDefault();
    const group = (event.currentTarget as HTMLElement).parentElement;
    group?.querySelectorAll<HTMLButtonElement>("button")[next]?.focus();
    onSelect(workspaceModes[next]);
  }
</script>

<header class="mode-bar">
  <div class="mode-bar__identity">
    <img src="/static/img/logo.png" alt="" width="26" height="26" />
    <strong>Smarticky</strong>
    <span class="mode-bar__current">{t(choices[$preferencesStore.workspaceMode].label, $preferencesStore.language)}</span>
  </div>
  <div class="mode-bar__controls">
    <button class="quick-trigger" type="button" aria-haspopup="dialog" aria-keyshortcuts="Control+K Meta+K"
      aria-label={t("quickOpen", $preferencesStore.language)} title={`${t("quickOpen", $preferencesStore.language)} (${shortcut})`} on:click={onQuickOpen}>
      <Search size={17} strokeWidth={1.8} aria-hidden="true" />
      <span>{t("quickOpen", $preferencesStore.language)}</span>
      <kbd aria-hidden="true">{shortcut}</kbd>
    </button>
    <span class="mode-bar__label" aria-hidden="true">{t("workspaceMode", $preferencesStore.language)}</span>
    <div class="mode-switch" role="radiogroup" aria-label={t("workspaceMode", $preferencesStore.language)}>
      {#each workspaceModes as mode, index (mode)}
        <button
          type="button"
          role="radio"
          data-mode-choice={mode}
          aria-label={t(choices[mode].label, $preferencesStore.language)}
          title={t(choices[mode].label, $preferencesStore.language)}
          aria-checked={$preferencesStore.workspaceMode === mode}
          tabindex={$preferencesStore.workspaceMode === mode ? 0 : -1}
          on:click={() => onSelect(mode)}
          on:keydown={(event) => navigate(event, index)}
        >
          <svelte:component this={choices[mode].icon} size={19} strokeWidth={1.8} aria-hidden="true" />
        </button>
      {/each}
    </div>
  </div>
</header>

<style>
  .mode-bar, .mode-bar__identity, .mode-bar__controls, .mode-switch {
    display: flex;
    align-items: center;
  }
  .mode-bar {
    flex: none;
    justify-content: space-between;
    gap: 10px;
    padding: max(5px, env(safe-area-inset-top)) max(16px, env(safe-area-inset-right)) 5px max(18px, env(safe-area-inset-left));
    border-bottom: 1px solid var(--color-divider);
    background: var(--color-card);
  }
  .mode-bar__identity { min-width: 0; gap: 9px; }
  .mode-bar__identity img { flex: none; }
  .mode-bar__identity strong { font-size: 16px; letter-spacing: -.035em; }
  .mode-bar__current {
    overflow: hidden;
    border-inline-start: 1px solid var(--color-divider-em);
    padding-inline-start: 12px;
    margin-inline-start: 3px;
    color: var(--color-text-secondary);
    font-size: 13px;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mode-bar__controls { gap: 12px; flex: none; }
  .mode-bar__label { color: var(--color-text-sub); font-size: 12px; }
  .quick-trigger {
    display: inline-flex; align-items: center; justify-content: center; gap: 7px;
    min-width: 40px; min-height: 36px; padding: 0 9px;
    color: var(--color-text-secondary); background: var(--color-surface-secondary);
    border: 1px solid var(--color-divider); border-radius: 8px;
    font: inherit; font-size: 13px; white-space: nowrap;
  }
  .quick-trigger kbd { color: var(--color-text-sub); font: inherit; }
  .mode-switch {
    gap: 2px;
    padding: 2px;
    border: 1px solid var(--color-divider);
    border-radius: 11px;
    background: var(--color-surface-secondary);
  }
  .mode-switch button {
    display: grid;
    place-items: center;
    width: 44px;
    height: 36px;
    padding: 0;
    border: 1px solid transparent;
    border-radius: 8px;
    background: transparent;
    color: var(--color-text-sub);
    transition: transform var(--duration-press) var(--ease-out);
  }
  .mode-switch button[aria-checked="true"] {
    border-color: var(--color-divider-em);
    background: var(--color-card);
    color: var(--sm-orange-600);
    box-shadow: var(--shadow-control);
  }
  @media (hover: hover) and (pointer: fine) {
    .mode-switch button:hover { background: var(--color-card); color: var(--color-text); }
    .mode-switch button:active { transform: scale(.97); }
    .quick-trigger:hover { border-color: var(--color-divider-em); color: var(--color-text); }
    .quick-trigger:active { transform: scale(.97); }
  }
  @media (pointer: coarse), (max-width: 960px) {
    .mode-switch button { height: 44px; }
    .quick-trigger { min-width: 44px; min-height: 44px; }
  }
  @media (max-width: 570px) {
    .mode-bar { padding-inline: max(8px, env(safe-area-inset-left)) max(8px, env(safe-area-inset-right)); }
    .mode-bar__identity { gap: 6px; }
    .mode-bar__label, .mode-bar__identity strong { display: none; }
    .mode-bar__current { border: 0; margin: 0; padding: 0; font-size: 12px; }
    .mode-bar__controls { gap: 6px; }
    .quick-trigger span, .quick-trigger kbd { display: none; }
  }
</style>
