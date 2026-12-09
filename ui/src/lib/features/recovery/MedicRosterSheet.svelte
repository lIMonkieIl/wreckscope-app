<script lang="ts">
	import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import type { MedicEntry } from './telemetry';

	let {
		open = $bindable(false),
		roster = [],
		onUnmark,
	}: {
		open?: boolean;
		roster?: MedicEntry[];
		onUnmark: (name: string) => void;
	} = $props();

	// Skeleton Dialog drawer recipe (https://www.skeleton.dev/docs/svelte/framework-components/dialog#drawer).
	// Docs use justify-start / -translate-x (left); we mirror to justify-end / translate-x (right).
	const animBackdrop =
		'transition transition-discrete opacity-0 starting:data-[state=open]:opacity-0 data-[state=open]:opacity-100';
	const animDrawer =
		'sm:transition sm:transition-discrete sm:opacity-0 sm:translate-x-full sm:starting:data-[state=open]:opacity-0 sm:starting:data-[state=open]:translate-x-full sm:data-[state=open]:opacity-100 sm:data-[state=open]:translate-x-0';

	let offset = $state(0);
	let drag: { id: number; y: number } | undefined;
	let suppressClick = false;

	function formatWhen(iso?: string): string {
		if (!iso) return '—';
		const t = Date.parse(iso);
		if (Number.isNaN(t)) return '—';
		return new Date(t).toLocaleString(undefined, {
			dateStyle: 'medium',
			timeStyle: 'short',
		});
	}

	function formatLastSeen(entry: MedicEntry): string {
		if (!entry.lastSeen) return 'Not seen yet';
		const t = Date.parse(entry.lastSeen);
		if (Number.isNaN(t)) return 'Not seen yet';
		if (Date.now() - t < 4000) return 'In this race';
		return new Date(t).toLocaleString(undefined, {
			dateStyle: 'medium',
			timeStyle: 'short',
		});
	}

	function beginDrag(event: PointerEvent & { currentTarget: HTMLButtonElement }) {
		if (event.button !== 0) return;
		suppressClick = false;
		drag = { id: event.pointerId, y: event.clientY };
		event.currentTarget.setPointerCapture(event.pointerId);
	}
	function moveDrag(event: PointerEvent) {
		if (drag?.id !== event.pointerId) return;
		offset = Math.max(0, event.clientY - drag.y);
		if (Math.abs(event.clientY - drag.y) > 8) suppressClick = true;
	}
	function resetDrag() {
		drag = undefined;
		offset = 0;
	}
	function finishDrag(event: PointerEvent, close: () => void) {
		if (drag?.id !== event.pointerId) return;
		const dismiss = event.clientY - drag.y >= 64;
		resetDrag();
		if (dismiss) {
			suppressClick = true;
			close();
		}
	}
</script>

<Dialog
	preventScroll
	closeOnInteractOutside
	{open}
	onOpenChange={({ open: next }) => {
		open = next;
	}}
>
	<Dialog.Trigger
		class="btn-icon preset-ghost relative"
		aria-label={roster.length > 0 ? `Medics, ${roster.length}` : 'Medics'}
		title={roster.length > 0 ? `Medics · ${roster.length}` : 'Medics'}
	>
		<ControlIcon name="medic" />
		{#if roster.length > 0}
			<span
				class="medic-count absolute top-0.5 right-0.5 grid min-w-3.5 place-items-center rounded-full px-0.5 text-[0.55rem] font-extrabold leading-none tabular-nums"
				aria-hidden="true">{roster.length}</span
			>
		{/if}
	</Dialog.Trigger>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-[100] bg-surface-950/60 {animBackdrop}" />
		<!-- Phone: bottom sheet. sm+: Skeleton drawer Positioner (justify-end = right dock). -->
		<Dialog.Positioner
			class="fixed inset-0 z-[100] flex items-end justify-center sm:items-stretch sm:justify-end"
		>
			<Dialog.Content
				style={`--sheet-offset: ${offset}px`}
				class="medic-roster-panel responsive-dialog flex max-h-[85dvh] w-full max-w-full flex-col overflow-hidden rounded-t-(--radius-container) border border-surface-300-700 bg-surface-50-950 shadow-xl sm:h-screen sm:max-h-none sm:w-sm sm:rounded-none sm:border-y-0 sm:border-r-0 {animDrawer}"
			>
				<Dialog.Context>
					{#snippet children(dialog)}
						<button
							type="button"
							class="sheet-grab sm:hidden"
							aria-label="Dismiss medics"
							onpointerdown={beginDrag}
							onpointermove={moveDrag}
							onpointerup={(event) => finishDrag(event, () => dialog().setOpen(false))}
							onpointercancel={resetDrag}
							onlostpointercapture={resetDrag}
							onclick={() => {
								if (!suppressClick) dialog().setOpen(false);
								suppressClick = false;
							}}
						>
							<span aria-hidden="true"></span>
						</button>
					{/snippet}
				</Dialog.Context>
				<header
					class="sticky top-0 z-10 flex shrink-0 items-center justify-between gap-3 border-b border-surface-300-700 bg-surface-50-950 px-5 pt-[max(0.25rem,env(safe-area-inset-top))] pb-3 sm:pt-4"
				>
					<Dialog.Title class="h4 min-w-0 truncate">Medics</Dialog.Title>
					<Dialog.CloseTrigger
						class="btn-icon preset-ghost hidden sm:inline-flex"
						aria-label="Close medics"
					>
						<ControlIcon name="close" />
					</Dialog.CloseTrigger>
				</header>
				<div
					class="min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain px-5 py-4"
				>
					{#if roster.length === 0}
						<p class="text-sm text-surface-700-300">
							No medics marked. Use Mark as medic on a player in the map or standings.
						</p>
					{:else}
						<ul
							class="divide-y divide-surface-300-700/50 rounded-container border border-surface-300-700/60"
						>
							{#each roster as entry (entry.name)}
								<li class="flex min-w-0 items-center gap-3 px-3 py-2.5">
									<div class="min-w-0 flex-1 space-y-0.5">
										<p class="truncate text-sm font-semibold">{entry.name}</p>
										<p class="text-xs text-surface-700-300">
											Marked {formatWhen(entry.markedAt)}
											<span aria-hidden="true">·</span>
											{formatLastSeen(entry)}
										</p>
									</div>
									<button
										type="button"
										class="btn preset-ghost shrink-0"
										onclick={() => onUnmark(entry.name)}
									>
										Unmark
									</button>
								</li>
							{/each}
						</ul>
					{/if}
				</div>
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>

<style>
	@media (min-width: 640px) {
		/* Drawer owns translate-x; clear phone sheet --sheet-offset translate. */
		:global(.medic-roster-panel.responsive-dialog) {
			translate: none;
		}
	}
	.medic-count {
		background: light-dark(#4fd1c5, #1a8f84);
		color: light-dark(#083b36, #e8fffc);
	}
</style>
