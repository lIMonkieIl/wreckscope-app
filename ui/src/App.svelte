<script lang="ts">
	import { onMount } from 'svelte';
	import RecoveryDashboard from '#lib/features/recovery/RecoveryDashboard.svelte';
	import BootSplash from '#lib/features/recovery/BootSplash.svelte';
	import { hasDesktopBridge } from '#lib/features/recovery/desktopBridge.ts';

	let showSplash = $state(true);
	let splashFading = $state(false);
	let desktopShell = $state(hasDesktopBridge());

	function removeHtmlSplash() {
		document.getElementById('boot-splash')?.remove();
	}

	function hideSplash() {
		splashFading = true;
		window.setTimeout(() => {
			showSplash = false;
			removeHtmlSplash();
		}, 280);
	}

	onMount(() => {
		desktopShell = hasDesktopBridge();
		// Hand off from the HTML placeholder to the themed Svelte splash, then fade.
		// Never waits on update checks — those stay in the background.
		removeHtmlSplash();
		const timer = window.setTimeout(hideSplash, 320);
		return () => window.clearTimeout(timer);
	});
</script>

<div
	class="flex min-h-dvh min-w-0 flex-col {desktopShell ? 'h-dvh overflow-hidden' : ''}"
>
	{#if showSplash}
		<BootSplash fading={splashFading} />
	{/if}
	<div
		class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden [&_.race-shell]:flex [&_.race-shell]:min-h-0 [&_.race-shell]:flex-1 [&_.race-shell]:flex-col [&_.race-content]:min-h-0 [&_.race-content]:flex-1 [&_.race-content]:overflow-auto"
	>
		<RecoveryDashboard />
	</div>
</div>
