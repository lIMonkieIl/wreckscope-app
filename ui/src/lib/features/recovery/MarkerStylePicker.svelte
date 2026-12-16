<script lang="ts">
	import { Popover, Portal } from '@skeletonlabs/skeleton-svelte';
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import { overlayPopoverMotion } from '#lib/components/overlayMotion';
	import {
		MARKER_BODY_SIZE,
		MARKER_OVERLAY_SIZE,
		listMarkerOptions,
		markerPreviewMarkup,
		markerViewBox,
		medicCrossPath,
		medicCrossStrokeWidth,
		medicPreviewColour,
		normalizeMarkerOpacityPct,
		normalizeMarkerOverlayOffset,
		normalizeMarkerSizePct,
		normalizeMarkerStyle,
		racerPlaceDy,
		racerPreviewColour,
		type MarkerStyleId,
	} from './map/map-markers';

	let {
		kind,
		value = 'sedan',
		label,
		onChange,
		onReset,
		showReset = false,
		/** Single live preview of the selected style (no style controls). */
		compact = false,
		/** Pack/rest Field colour for racer previews (live settings). */
		fieldColour,
		/** Medic colour for medic previews (live settings). */
		medicColour,
		iconSizePct = 100,
		opacityPct = 100,
		overlaySizePct = 100,
		offsetE = 0,
		offsetN = 0,
		showBodyOutline = true,
		showOutline = true,
		showGlyph = true,
		/**
		 * When false (parent popover/dialog closed), keep this picker closed via
		 * derived `open` — never write open inside $effect (Zag flushSync + Svelte
		 * null-batch schedule crash).
		 */
		parentOpen = true,
	}: {
		kind: 'racer' | 'medic';
		value?: string;
		label: string;
		onChange?: (id: string) => void;
		onReset?: () => void;
		showReset?: boolean;
		compact?: boolean;
		fieldColour?: string;
		medicColour?: string;
		iconSizePct?: number;
		opacityPct?: number;
		overlaySizePct?: number;
		offsetE?: number;
		offsetN?: number;
		showBodyOutline?: boolean;
		showOutline?: boolean;
		showGlyph?: boolean;
		parentOpen?: boolean;
	} = $props();

	const options = $derived(listMarkerOptions(kind));
	const selected = $derived(
		normalizeMarkerStyle(value, kind === 'medic' ? 'wrecker' : 'sedan', kind),
	);
	const selectedOpt = $derived(options.find((o) => o.id === selected) || options[0]);

	const iconScale = $derived(normalizeMarkerSizePct(iconSizePct, 100, MARKER_BODY_SIZE) / 100);
	const markOpacity = $derived(normalizeMarkerOpacityPct(opacityPct, 100) / 100);
	const overlayScale = $derived(
		normalizeMarkerSizePct(overlaySizePct, 100, MARKER_OVERLAY_SIZE) / 100,
	);
	const nudgeE = $derived(normalizeMarkerOverlayOffset(offsetE, 0));
	const nudgeN = $derived(normalizeMarkerOverlayOffset(offsetN, 0));
	/** Racer = Field/pack; Medic = Medic colour — never share a tint. Ignored for png-fixed. */
	const previewFill = $derived(
		kind === 'medic' ? medicPreviewColour(medicColour) : racerPreviewColour(fieldColour),
	);

	let pickerOpen = $state(false);
	/** Prop-driven close — no $effect write (avoids Zag sync flush during effect run). */
	const menuOpen = $derived(pickerOpen && parentOpen);

	function pick(id: MarkerStyleId) {
		if (id !== selected) onChange?.(id);
		pickerOpen = false;
	}
</script>

<!--
  Size/opacity/overlay apply only to the active (selected) style preview.
  Other catalogue rows stay at a neutral baseline so browsing shapes isn't
  rewritten by the shared slider draft.
-->
{#snippet markerPreview(
	opt: (typeof options)[number],
	sizeClass: string,
	uid: string,
	applyLive = false,
)}
	{@const scale = applyLive ? iconScale : 1}
	{@const opacity = applyLive ? markOpacity : 1}
	{@const oScale = applyLive ? overlayScale : 1}
	{@const dx = applyLive ? nudgeE : 0}
	{@const dy = applyLive ? nudgeN : 0}
	<svg
		class="marker-preview {sizeClass} overflow-visible"
		data-marker-kind={kind}
		data-marker-lane={opt.lane}
		viewBox={markerViewBox(opt)}
		aria-hidden="true"
		style="opacity: {opacity}"
	>
		<g transform="scale({scale})">
			<g class="marker-body"
				>{@html markerPreviewMarkup(opt, previewFill, {
					outline: applyLive ? showBodyOutline : true,
					stroke: '#f4f7f8',
					strokeWidth: 1.4,
					uid,
				})}</g
			>
			{#if showGlyph && kind === 'racer'}
				<text
					x={dx}
					y={racerPlaceDy(opt.id) - dy}
					text-anchor="middle"
					dominant-baseline="middle"
					fill="var(--color-surface-50)"
					font-size={8 * oScale}
					font-weight="bold"
					font-family="Segoe UI,Arial"
					paint-order={applyLive ? (showOutline ? 'stroke' : undefined) : 'stroke'}
					stroke={applyLive ? (showOutline ? '#163a50' : undefined) : '#163a50'}
					stroke-width={applyLive
						? showOutline
							? 2.2 * oScale
							: undefined
						: 2.2}
				>7</text>
			{:else if showGlyph && kind === 'medic' && medicCrossPath(opt.id)}
				<g transform="translate({dx} {-dy}) scale({oScale})">
					{#if !applyLive || showOutline}
						<path
							class="marker-cross"
							d={medicCrossPath(opt.id) || ''}
							fill="none"
							stroke="#163a50"
							stroke-width={medicCrossStrokeWidth(opt.id) + 2.2}
							stroke-linecap="round"
						/>
					{/if}
					<path
						class="marker-cross"
						d={medicCrossPath(opt.id) || ''}
						fill="none"
						stroke="var(--color-surface-50)"
						stroke-width={medicCrossStrokeWidth(opt.id)}
						stroke-linecap="round"
					/>
				</g>
			{/if}
		</g>
	</svg>
{/snippet}

{#if compact && selectedOpt}
	{@render markerPreview(selectedOpt, 'size-8', `${kind}-compact-${selectedOpt.id}`, true)}
{:else if selectedOpt}
	<div class="space-y-1.5">
		<div class="flex min-w-0 items-center gap-1.5 px-0.5">
			<span class="truncate text-sm leading-none font-semibold">{label}</span>
			{#if onReset && showReset}
				<button
					type="button"
					class="btn-icon preset-ghost size-6 shrink-0"
					aria-label="Reset {label}"
					title="Reset {label}"
					onclick={() => onReset()}
				>
					<ControlIcon name="reset" />
				</button>
			{/if}
		</div>
		<Popover
			open={menuOpen}
			onOpenChange={(d) => {
				// Ignore close echoes while parent is shutting down.
				if (!parentOpen) {
					pickerOpen = false;
					return;
				}
				pickerOpen = d.open;
			}}
			positioning={{
				placement: 'bottom-start',
				gutter: 6,
				flip: true,
				slide: true,
				fitViewport: true,
				overflowPadding: 10,
				sameWidth: true,
				strategy: 'fixed',
			}}
		>
			<Popover.Trigger
				type="button"
				class="input flex min-h-11 w-full cursor-pointer items-center gap-2 text-left hover:bg-surface-200-800"
				aria-label="{label}: {selectedOpt.label}"
				aria-haspopup="listbox"
			>
				{@render markerPreview(selectedOpt, 'size-8', `${kind}-sel-${selectedOpt.id}`, true)}
				<span class="min-w-0 flex-1 truncate text-sm font-medium">{selectedOpt.label}</span>
				<svg
					class="size-4 shrink-0 opacity-70"
					viewBox="0 0 24 24"
					fill="none"
					stroke="currentColor"
					stroke-width="2"
					aria-hidden="true"
				>
					<path d="m6 9 6 6 6-6" />
				</svg>
			</Popover.Trigger>
			<Portal>
				<Popover.Positioner class="z-[130]">
					<Popover.Content
						class="card max-h-[min(16rem,var(--available-height,50dvh))] overflow-y-auto overscroll-contain border border-surface-300-700 bg-surface-100-900 p-1 shadow-xl {overlayPopoverMotion}"
					>
						<Popover.Title class="sr-only">{label}</Popover.Title>
						<div class="grid gap-0.5" role="listbox" aria-label={label}>
							{#each options as opt (opt.id)}
								<button
									type="button"
									role="option"
									aria-selected={selected === opt.id}
									aria-label={opt.label}
									title={opt.label}
									class="flex min-h-10 w-full cursor-pointer items-center gap-2 rounded-base px-2 text-left text-sm transition-colors hover:bg-surface-300-700 {selected ===
									opt.id
										? 'bg-primary-500/15'
										: ''}"
									onclick={() => pick(opt.id)}
								>
									{@render markerPreview(
										opt,
										'size-7',
										`${kind}-opt-${opt.id}`,
										opt.id === selected,
									)}
									<span class="min-w-0 flex-1 truncate font-medium">{opt.label}</span>
								</button>
							{/each}
						</div>
					</Popover.Content>
				</Popover.Positioner>
			</Portal>
		</Popover>
	</div>
{/if}

<!-- Outline is baked into markerPreviewMarkup (silhouette filter); no CSS shape strokes. -->
