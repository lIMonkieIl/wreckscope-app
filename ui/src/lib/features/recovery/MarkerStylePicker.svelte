<script lang="ts">
	import { Popover, Portal } from '@skeletonlabs/skeleton-svelte';
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import { overlayPopoverMotion } from '#lib/components/overlayMotion';
	import {
		listMarkerOptions,
		markerPreviewInnerHtml,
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
		value = 'b',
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
	} = $props();

	const options = $derived(listMarkerOptions(kind));
	const selected = $derived(normalizeMarkerStyle(value, kind === 'medic' ? 'a' : 'b', kind));
	const selectedOpt = $derived(options.find((o) => o.id === selected) || options[0]);

	const iconScale = $derived(normalizeMarkerSizePct(iconSizePct, 100) / 100);
	const markOpacity = $derived(normalizeMarkerOpacityPct(opacityPct, 100) / 100);
	const overlayScale = $derived(normalizeMarkerSizePct(overlaySizePct, 100) / 100);
	const nudgeE = $derived(normalizeMarkerOverlayOffset(offsetE, 0));
	const nudgeN = $derived(normalizeMarkerOverlayOffset(offsetN, 0));
	/** Racer = Field/pack; Medic = Medic colour — never share a tint. */
	const previewFill = $derived(
		kind === 'medic' ? medicPreviewColour(medicColour) : racerPreviewColour(fieldColour),
	);

	let pickerOpen = $state(false);

	function pick(id: MarkerStyleId) {
		if (id !== selected) onChange?.(id);
		pickerOpen = false;
	}
</script>

{#snippet markerPreview(opt: (typeof options)[number], sizeClass: string)}
	<svg
		class="marker-preview {sizeClass} overflow-visible"
		class:marker-body-outline={showBodyOutline}
		data-marker-kind={kind}
		viewBox={markerViewBox(opt.svg)}
		aria-hidden="true"
		style="opacity: {markOpacity}"
	>
		<g transform="scale({iconScale})">
			<g class="marker-body">{@html markerPreviewInnerHtml(opt.svg, previewFill)}</g>
			{#if showGlyph && kind === 'racer'}
				<text
					x={nudgeE}
					y={racerPlaceDy(opt.id) - nudgeN}
					text-anchor="middle"
					dominant-baseline="middle"
					fill="var(--color-surface-50)"
					font-size={8 * overlayScale}
					font-weight="bold"
					font-family="Segoe UI,Arial"
					paint-order={showOutline ? 'stroke' : undefined}
					stroke={showOutline ? '#163a50' : undefined}
					stroke-width={showOutline ? 2.2 * overlayScale : undefined}
				>7</text>
			{:else if showGlyph && kind === 'medic' && medicCrossPath(opt.id)}
				<g transform="translate({nudgeE} {-nudgeN}) scale({overlayScale})">
					{#if showOutline}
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
	{@render markerPreview(selectedOpt, 'size-8')}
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
			open={pickerOpen}
			onOpenChange={(d) => {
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
				{@render markerPreview(selectedOpt, 'size-8')}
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
									{@render markerPreview(opt, 'size-7')}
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

<style>
	.marker-preview.marker-body-outline .marker-body :global(path),
	.marker-preview.marker-body-outline .marker-body :global(circle),
	.marker-preview.marker-body-outline .marker-body :global(rect),
	.marker-preview.marker-body-outline .marker-body :global(polygon),
	.marker-preview.marker-body-outline .marker-body :global(ellipse) {
		stroke: var(--color-surface-50);
		stroke-width: 1.4;
		stroke-linejoin: round;
	}
	.marker-preview:not(.marker-body-outline) .marker-body :global(path),
	.marker-preview:not(.marker-body-outline) .marker-body :global(circle),
	.marker-preview:not(.marker-body-outline) .marker-body :global(rect),
	.marker-preview:not(.marker-body-outline) .marker-body :global(polygon),
	.marker-preview:not(.marker-body-outline) .marker-body :global(ellipse) {
		stroke: none;
		stroke-width: 0;
	}
</style>
