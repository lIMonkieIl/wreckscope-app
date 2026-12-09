<script lang="ts">
  let {
    notes = "",
    empty = "No release notes for this version.",
  }: { notes?: string; empty?: string } = $props();

  let text = $derived(notes.trim());
</script>

{#if text}
  <div
    class="m-0 text-sm leading-[1.45] whitespace-pre-wrap wrap-anywhere text-surface-800-200">
    {text}
  </div>
{:else}
  <p class="text-sm text-surface-600-400">{empty}</p>
{/if}
