<script lang="ts">
  import BrandMark from "#lib/components/BrandMark.svelte";
  import BrandWordmark from "#lib/components/BrandWordmark.svelte";

  let { fading = false }: { fading?: boolean } = $props();
</script>

<div
  class="fixed inset-0 z-100 grid place-items-center transition-opacity duration-280 ease-in-out motion-reduce:transition-none bg-[light-dark(var(--color-surface-100,#f4f6f8),var(--color-surface-950,#111820))] {fading
    ? 'pointer-events-none opacity-0'
    : ''}"
  role="status"
  aria-live="polite"
  aria-label="Loading WreckScope">
  <div class="grid justify-items-center gap-[0.85rem]">
    <BrandMark size={72} />
    <BrandWordmark class="text-[1.35rem] tracking-[0.04em]" />
  </div>
</div>
