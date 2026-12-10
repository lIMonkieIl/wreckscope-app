<script lang="ts">
  import ControlIcon from "#lib/components/ControlIcon.svelte";

  let {
    latest = "",
    busy = false,
    onDownload,
    onLater,
  }: {
    latest?: string;
    busy?: boolean;
    onDownload?: () => void;
    onLater?: () => void;
  } = $props();

  let versionLabel = $derived(`v${(latest || "update").replace(/^v/i, "")}`);
</script>

<div
  class="update-banner fixed right-[max(0.75rem,env(safe-area-inset-right))] bottom-[max(0.75rem,env(safe-area-inset-bottom))] z-60 flex max-w-[min(26rem,calc(100vw-1.5rem))] flex-wrap items-center gap-x-[0.85rem] gap-y-[0.65rem] rounded-container border border-surface-300-700 bg-surface-50-900 px-4 py-[0.85rem] shadow-[0_10px_30px_color-mix(in_oklab,#000_22%,transparent)]"
  role="status"
  aria-live="polite">
  <p class="m-0 text-[0.95rem] text-surface-800-200">
    Update <span class="font-mono">{versionLabel}</span> available
  </p>
  <div class="ml-auto flex flex-wrap items-center gap-2">
    <button
      type="button"
      class="btn preset-filled-success-500 gap-0 overflow-hidden p-0"
      disabled={busy}
      aria-label={`Download ${versionLabel}`}
      title={`Download ${versionLabel}`}
      onclick={() => onDownload?.()}>
      <span
        class="inline-flex items-center justify-center border-r border-white/25 px-2.5 py-2">
        {#if busy}
          <svg
            class="size-4 animate-spin"
            viewBox="0 0 24 24"
            fill="none"
            aria-hidden="true">
            <circle
              class="opacity-25"
              cx="12"
              cy="12"
              r="9"
              stroke="currentColor"
              stroke-width="2.5" />
            <path
              class="opacity-90"
              d="M21 12a9 9 0 0 0-9-9"
              stroke="currentColor"
              stroke-width="2.5"
              stroke-linecap="round" />
          </svg>
        {:else}
          <ControlIcon name="download" />
        {/if}
      </span>
      <span class="px-3 font-mono text-sm leading-none">{versionLabel}</span>
    </button>
    <button
      type="button"
      class="btn preset-ghost"
      disabled={busy}
      onclick={() => onLater?.()}>
      Later
    </button>
  </div>
</div>

<style>
  .update-banner {
    animation: update-banner-in 220ms ease-out;
  }
  @keyframes update-banner-in {
    from {
      opacity: 0;
      translate: 0 0.5rem;
    }
    to {
      opacity: 1;
      translate: 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .update-banner {
      animation: none;
    }
  }
</style>
