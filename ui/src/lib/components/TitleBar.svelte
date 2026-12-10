<script lang="ts">
	import type { Snippet } from 'svelte';
	import { onMount } from 'svelte';
	import BrandMark from '#lib/components/BrandMark.svelte';
	import BrandWordmark from '#lib/components/BrandWordmark.svelte';
	import { hasDesktopBridge, whenDesktopRuntimeReady } from '#lib/features/recovery/desktopBridge';
	import { hideToTray } from '#lib/features/recovery/client';

	let {
		actions,
		windowLead,
		connection = 'waiting',
		connectionCount,
		toTray = false,
	}: {
		actions?: Snippet;
		/** Extra window chrome controls rendered immediately before minimise. */
		windowLead?: Snippet;
		/** Game feed connectivity for brand status circle. */
		connection?: 'waiting' | 'live' | 'stale' | 'demo' | 'offline';
		/** Optional count inside the circle (e.g. cars on track). */
		connectionCount?: number | null;
		/** When Device view LAN is on, minimise/close hide to the tray. */
		toTray?: boolean;
	} = $props();

	let maximised = $state(false);
	let windowReady = $state(false);
	let show = $state(hasDesktopBridge());

	let connectionLabel = $derived(
		connection === 'live'
			? 'Game connected'
			: connection === 'demo'
				? 'Demo feed'
				: connection === 'stale'
					? 'Feed lost'
					: connection === 'offline'
						? 'Disconnected'
						: 'Waiting for game',
	);
	let showCount = $derived(
		connectionCount != null && connectionCount > 0 && (connection === 'live' || connection === 'demo'),
	);

	async function loadWindow() {
		const { Window } = await import('@wailsio/runtime');
		return Window;
	}

	async function refreshMaximised() {
		try {
			const Window = await loadWindow();
			maximised = await Window.IsMaximised();
		} catch {
			/* phone / bridge not ready */
		}
	}

	async function minimise() {
		try {
			if (toTray) {
				await hideToTray();
				return;
			}
			(await loadWindow()).Minimise();
		} catch {
			/* ignore */
		}
	}

	async function toggleMaximise() {
		try {
			await (await loadWindow()).ToggleMaximise();
			await refreshMaximised();
		} catch {
			/* ignore */
		}
	}

	async function closeWindow() {
		try {
			if (toTray) {
				await hideToTray();
				return;
			}
			(await loadWindow()).Close();
		} catch {
			/* ignore */
		}
	}

	onMount(() => {
		show = hasDesktopBridge();
		if (!show) return;
		let cancelled = false;
		void (async () => {
			if (!(await whenDesktopRuntimeReady()) || cancelled) return;
			windowReady = true;
			await refreshMaximised();
		})();
		return () => {
			cancelled = true;
		};
	});
</script>

{#if show}
	<header
		class="title-bar flex h-10 shrink-0 items-stretch select-none border-b border-surface-300-700 bg-surface-50-900 text-surface-800-200"
		aria-label="Window"
	>
		<div
			class="title-bar-drag flex min-w-0 flex-1 items-center gap-[0.55rem] px-3"
			role="presentation"
			ondblclick={() => {
				if (windowReady) void toggleMaximise();
			}}
		>
			<BrandMark size={22} class="title-bar-mark shrink-0" />
			<BrandWordmark class="title-bar-word text-[0.78rem] leading-none tracking-[0.04em]" />
			<span
				class="conn-dot ml-[0.15rem] inline-grid size-[1.05rem] shrink-0 place-items-center rounded-full border-[1.5px] border-transparent box-border"
				data-state={connection}
				role="status"
				aria-label={showCount ? `${connectionLabel}, ${connectionCount} cars` : connectionLabel}
				title={showCount ? `${connectionLabel} · ${connectionCount} cars` : connectionLabel}
			>
				{#if showCount}<span class="conn-count text-[0.55rem] font-extrabold leading-none tabular-nums text-surface-50-950">{connectionCount}</span>{/if}
			</span>
		</div>
		{#if actions}
			<div class="title-bar-actions flex items-center gap-[0.15rem] px-1 [&_.btn-icon]:size-8">
				{@render actions()}
			</div>
			<div
				class="title-bar-divider mx-0 ml-[0.15rem] h-[1.15rem] w-px self-center bg-surface-300-700"
				aria-hidden="true"
			></div>
		{/if}
		<div class="title-bar-window flex shrink-0 items-stretch">
			{#if windowLead}{@render windowLead()}{/if}
			<button
				type="button"
				class="title-bar-btn m-0 grid w-11 cursor-pointer place-items-center border-0 bg-transparent p-0 text-inherit [&_svg]:size-[0.7rem]"
				aria-label={toTray ? 'Minimise to tray' : 'Minimise'}
				title={toTray ? 'Minimise to tray' : 'Minimise'}
				disabled={!windowReady}
				onclick={() => void minimise()}
			>
				<svg viewBox="0 0 12 12" aria-hidden="true"
					><path d="M2 6h8" fill="none" stroke="currentColor" stroke-width="1.2" /></svg
				>
			</button>
			<button
				type="button"
				class="title-bar-btn m-0 grid w-11 cursor-pointer place-items-center border-0 bg-transparent p-0 text-inherit [&_svg]:size-[0.7rem]"
				aria-label={maximised ? 'Restore' : 'Maximise'}
				title={maximised ? 'Restore' : 'Maximise'}
				disabled={!windowReady}
				onclick={() => void toggleMaximise()}
			>
				{#if maximised}
					<svg viewBox="0 0 12 12" aria-hidden="true">
						<path
							d="M3.5 4.5h4v4h-4zM4.5 3.5h4v4"
							fill="none"
							stroke="currentColor"
							stroke-width="1.2"
						/>
					</svg>
				{:else}
					<svg viewBox="0 0 12 12" aria-hidden="true">
						<rect
							x="2.5"
							y="2.5"
							width="7"
							height="7"
							fill="none"
							stroke="currentColor"
							stroke-width="1.2"
						/>
					</svg>
				{/if}
			</button>
			<button
				type="button"
				class="title-bar-btn title-bar-close m-0 grid w-11 cursor-pointer place-items-center border-0 bg-transparent p-0 text-inherit [&_svg]:size-[0.7rem]"
				aria-label={toTray ? 'Close to tray' : 'Close'}
				title={toTray ? 'Close to tray' : 'Close'}
				disabled={!windowReady}
				onclick={() => void closeWindow()}
			>
				<svg viewBox="0 0 12 12" aria-hidden="true"
					><path
						d="M3 3l6 6M9 3 3 9"
						fill="none"
						stroke="currentColor"
						stroke-width="1.2"
					/></svg
				>
			</button>
		</div>
	</header>
{/if}

<style>
	/* Connection/theme colors that Tailwind can't express cleanly. Drag regions live in app.css. */
	.conn-dot {
		background: light-dark(var(--color-surface-400), var(--color-surface-600));
		box-shadow: 0 0 0 2px
			color-mix(
				in oklab,
				light-dark(var(--color-surface-400), var(--color-surface-600)) 28%,
				transparent
			);
	}
	.conn-dot[data-state='live'],
	.conn-dot[data-state='demo'] {
		background: light-dark(var(--color-success-600), var(--color-success-400));
		box-shadow: 0 0 0 2px
			color-mix(
				in oklab,
				light-dark(var(--color-success-600), var(--color-success-400)) 30%,
				transparent
			);
	}
	.conn-dot[data-state='waiting'] {
		background: light-dark(var(--color-warning-500), var(--color-warning-400));
		box-shadow: 0 0 0 2px
			color-mix(
				in oklab,
				light-dark(var(--color-warning-500), var(--color-warning-400)) 28%,
				transparent
			);
	}
	.conn-dot[data-state='stale'] {
		background: light-dark(var(--color-warning-700), var(--color-warning-300));
		box-shadow: 0 0 0 2px
			color-mix(
				in oklab,
				light-dark(var(--color-warning-700), var(--color-warning-300)) 28%,
				transparent
			);
	}
	.conn-dot[data-state='offline'] {
		background: light-dark(var(--color-error-600), var(--color-error-400));
		box-shadow: 0 0 0 2px
			color-mix(in oklab, light-dark(var(--color-error-600), var(--color-error-400)) 30%, transparent);
	}
	.conn-dot:not(:has(.conn-count)) {
		width: 0.7rem;
		height: 0.7rem;
	}
	.conn-dot:has(.conn-count) {
		width: 1.15rem;
		height: 1.15rem;
		min-width: 1.15rem;
	}
	/* :global so snippet-provided windowLead controls match native chrome hover. */
	.title-bar-window :global(.title-bar-btn):hover {
		background: light-dark(
			color-mix(in oklab, var(--color-surface-950) 8%, transparent),
			color-mix(in oklab, var(--color-surface-50) 12%, transparent)
		);
	}
	.title-bar-window :global(.title-bar-close):hover {
		background: var(--color-error-500);
		color: var(--color-surface-50);
	}
</style>
