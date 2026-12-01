<script lang="ts">
  import { X } from "@lucide/svelte";
  import { onMount } from "svelte";
  import type { OutlineHeading } from "../../editor/outline";
  import { preferencesStore, t } from "../../stores/preferences";

  export let headings: OutlineHeading[];
  export let onClose: (position?: number) => void;

  let panel: HTMLDialogElement;
  let selected: number | undefined;
  $: language = $preferencesStore.language;
  onMount(() => panel.showModal());

  function select(position: number): void {
    selected = position;
    panel.close();
  }
</script>

<dialog class="document-outline" bind:this={panel} aria-labelledby="document-outline-title" on:close={() => onClose(selected)}>
  <header>
    <h1 id="document-outline-title">{t("documentOutline", language)}</h1>
    <button class="close" type="button" aria-label={t("closeDialog", language)} on:click={() => panel.close()}>
      <X size={18} aria-hidden="true" />
    </button>
  </header>
  {#if headings.length}
    <ol>
      {#each headings as heading (heading.position)}
        <li>
          <button class="heading" type="button" style:--level={heading.depth - 1} on:click={() => select(heading.position)}>
            <span>{heading.text}</span>
          </button>
        </li>
      {/each}
    </ol>
  {:else}
    <p>{t("documentOutlineEmpty", language)}</p>
  {/if}
</dialog>

<style>
  .document-outline {
    box-sizing: border-box;
    width: min(calc(100% - 24px), 430px);
    max-height: min(70dvh, calc(var(--app-height, 100dvh) - 24px));
    padding: 0;
    color: var(--color-text);
    background: var(--color-card);
    border: 1px solid var(--color-divider-em);
    border-radius: 14px;
    box-shadow: var(--shadow-panel);
    overscroll-behavior: contain;
  }
  .document-outline::backdrop { background: var(--color-backdrop); overflow: hidden; overscroll-behavior: contain; }
  header {
    display: flex;
    position: sticky;
    top: 0;
    justify-content: space-between;
    align-items: center;
    padding: 4px 8px 4px 16px;
    border-bottom: 1px solid var(--color-divider);
    background: var(--color-card);
  }
  h1 { margin: 0; font-size: 16px; }
  p { padding: 0 16px; color: var(--color-text-secondary); }
  ol { padding: 6px 8px; margin: 0; list-style: none; }
  button { border: 0; background: transparent; color: inherit; border-radius: 7px; }
  .close { display: grid; place-items: center; min-width: 44px; min-height: 44px; padding: 0; }
  .heading {
    width: 100%; min-height: 40px;
    padding: 7px 10px;
    padding-inline-start: calc(10px + 10px * var(--level));
    text-align: start; overflow-wrap: anywhere; font: inherit; font-size: 14px;
  }
  .heading:focus-visible { outline-offset: -2px; }
  @media (pointer: coarse) { .heading { min-height: 44px; } }
  @media (hover: hover) and (pointer: fine) { button:hover { background: var(--color-surface-secondary); } }
</style>
