<script lang="ts">
  import { Palette } from "@lucide/svelte";
  import { preferencesStore, t } from "../../stores/preferences";

  export let value: string;
  export let name = "";
  export let disabled = false;
  export let onChange: (color: string) => void;

  const colors = {
    "": "paperDefault", yellow: "paperYellow", green: "paperGreen",
    blue: "paperBlue", pink: "paperPink", purple: "paperPurple",
  } as const;
  $: label = [t("paperColor", $preferencesStore.language), name].filter(Boolean).join(" · ");
</script>

<label class="paper-color" title={label}>
  <Palette size={17} strokeWidth={1.7} aria-hidden="true" />
  <select value={Object.hasOwn(colors, value) ? value : ""} {disabled} aria-label={label} on:change={(e) => {
    const next = e.currentTarget.value;
    e.currentTarget.value = Object.hasOwn(colors, value) ? value : "";
    onChange(next);
  }}>
    {#each Object.entries(colors) as [color, key]}
      <option value={color}>{t(key, $preferencesStore.language)}</option>
    {/each}
  </select>
</label>

<style>
  .paper-color {
    position: relative;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: var(--radius-control);
    color: var(--color-text-secondary);
  }
  select { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; }
  .paper-color:has(:focus-visible) { outline: 2px solid var(--color-focus); outline-offset: 1px; }
  @media (pointer: coarse), (max-width: 960px) { .paper-color { width: 44px; height: 44px; } }
</style>
