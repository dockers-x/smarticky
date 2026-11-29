<script lang="ts">
  import { CornerDownLeft, PencilLine } from "@lucide/svelte";
  import { preferencesStore, t } from "../../stores/preferences";
  import PaperColor from "./PaperColor.svelte";

  export let text: string;
  export let color: string;
  export let busy: boolean;
  export let error: boolean;
  export let onSave: () => Promise<void>;

  let input: HTMLTextAreaElement;
  async function submit() {
    if (busy || !text.trim()) return;
    await onSave();
    if (input?.isConnected && (document.activeElement === document.body || input.form?.contains(document.activeElement))) {
      input.focus({ preventScroll: true });
    }
  }

  function shortcut(event: KeyboardEvent) {
    if (event.key === "Enter" && !event.isComposing && (event.ctrlKey || event.metaKey)) {
      event.preventDefault();
      void submit();
    }
  }
</script>

<form class="keep-capture" data-paper={color} on:submit|preventDefault={submit}>
  <PencilLine size={20} strokeWidth={1.6} aria-hidden="true" />
  <textarea bind:this={input} bind:value={text} readonly={busy} rows="2" aria-label={t("quickCapture", $preferencesStore.language)}
    placeholder={t("quickCapture", $preferencesStore.language)} on:keydown={shortcut}></textarea>
  {#if error}<p role="alert">{t("noteCreateFailed", $preferencesStore.language)}</p>{/if}
  <div class="capture-actions">
    <PaperColor value={color} disabled={busy} onChange={(value) => (color = value)} />
    <button type="submit" disabled={busy || !text.trim()} aria-busy={busy}>
      {t("addToBoard", $preferencesStore.language)}
      <CornerDownLeft size={15} aria-hidden="true" />
    </button>
  </div>
</form>

<style>
  .keep-capture {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: start;
    column-gap: 12px;
    width: min(100%, 700px);
    margin: 4px auto 22px;
    padding: 16px 16px 8px;
    border: 1px solid var(--color-divider-em);
    border-radius: 14px;
    background: var(--paper-fill, var(--color-card));
    box-shadow: var(--shadow-paper);
  }
  .keep-capture:focus-within { border-color: var(--color-focus); }
  .keep-capture :global(> svg) { margin-top: 3px; color: var(--color-text-sub); }
  textarea {
    width: 100%;
    min-height: 50px;
    max-height: 24vh;
    resize: vertical;
    border: 0;
    outline: 0;
    padding: 2px 0;
    background: transparent;
    color: var(--color-text);
    font: 16px/1.5 var(--font-ui);
  }
  .capture-actions {
    grid-column: 2;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 36px;
    padding: 0 12px;
    border: 1px solid var(--color-divider-em);
    border-radius: 8px;
    color: var(--color-text);
    background: var(--color-card);
    font-weight: 600;
  }
  button:disabled { color: var(--color-text-sub); cursor: default; }
  p { grid-column: 2; color: var(--color-danger); margin: 2px 0; font-size: 13px; }
  @media (pointer: coarse), (max-width: 960px) { button { min-height: 44px; } }
</style>
