<script lang="ts">
	import type { Snippet } from 'svelte';

	/** Shared Settings section chrome — Config + accordion use the same shell. */
	let { children }: { children: Snippet } = $props();
</script>

<div class="settings-section border-b border-surface-300-700/60 pb-1">
	<div
		class="settings-section-header relative flex min-h-9 items-center gap-1.5 rounded-base px-1.5 py-1 transition-colors hover:bg-surface-300-700/60"
	>
		{@render children()}
	</div>
</div>
