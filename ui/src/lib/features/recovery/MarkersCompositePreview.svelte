<script lang="ts">
	import {
		PLACE_MARKER_COLOURS,
		getMarkerEntry,
		markerPreviewInnerHtml,
		markerViewBox,
		medicCrossPath,
		medicCrossStrokeWidth,
		medicPreviewColour,
		normalizeMarkerOpacityPct,
		normalizeMarkerStyle,
		racerPlaceDy,
		racerPreviewColour,
	} from './map/map-markers';
	import type { DetectionSettings } from './telemetry';

	let {
		liveSettings,
		defaults,
	}: {
		liveSettings: DetectionSettings;
		defaults: DetectionSettings;
	} = $props();

	const HEX = /^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$/;

	function colourOr(value: string | undefined, fallback: string) {
		const v = (value || '').trim();
		return HEX.test(v) ? v : fallback;
	}

	const fieldFill = $derived(
		racerPreviewColour(liveSettings.fieldColour || defaults.fieldColour),
	);
	const medicFill = $derived(
		medicPreviewColour(liveSettings.medicColour || defaults.medicColour),
	);
	/** Same default as Settings “Draw track” colour picker. */
	const trackStroke = $derived(colourOr(liveSettings.trackColour, '#9aa8b0e0'));
	const showTrails = $derived(!liveSettings.hideTrails);
	const trailOpacity = $derived(
		(normalizeMarkerOpacityPct(
			liveSettings.trailOpacityPct ?? defaults.trailOpacityPct,
			defaults.trailOpacityPct ?? 100,
		) /
			100) *
			0.9,
	);

	const racerStyle = $derived(
		normalizeMarkerStyle(liveSettings.racerMarkerStyle, defaults.racerMarkerStyle || 'b', 'racer'),
	);
	const medicStyle = $derived(
		normalizeMarkerStyle(liveSettings.medicMarkerStyle, defaults.medicMarkerStyle || 'a', 'medic'),
	);
	const racerEntry = $derived(getMarkerEntry('racer', racerStyle));
	const medicEntry = $derived(getMarkerEntry('medic', medicStyle));
	const showNumber = $derived(!liveSettings.racerOverlayHide);
	const showCross = $derived(!liveSettings.medicOverlayHide);

	const roadY = 26;
	/** Travel left → right; marker SVGs face north (0°) so +90° points along the strip. */
	const faceDeg = 90;
	const slots = $derived([
		{ kind: 'racer' as const, place: 1, x: 48, fill: PLACE_MARKER_COLOURS[0] },
		{ kind: 'racer' as const, place: 2, x: 104, fill: PLACE_MARKER_COLOURS[1] },
		{ kind: 'racer' as const, place: 3, x: 160, fill: PLACE_MARKER_COLOURS[2] },
		{ kind: 'racer' as const, place: 7, x: 216, fill: fieldFill },
		{ kind: 'medic' as const, place: 0, x: 276, fill: medicFill },
	]);
</script>

<div
	class="overflow-hidden rounded-base border border-surface-300-700/70 bg-surface-200-800/35"
	role="img"
	aria-label="Live preview of track, trails, racers, and medic colours"
>
	<svg class="block h-auto w-full" viewBox="0 0 320 52" aria-hidden="true">
		<!-- Straight strip = Draw track colour only (no invented centre dashes). -->
		<line
			x1="4"
			y1={roadY}
			x2="316"
			y2={roadY}
			stroke={trackStroke}
			stroke-width="14"
			stroke-linecap="butt"
		/>

		{#if showTrails}
			{#each slots as slot (slot.kind + '-' + slot.place)}
				<line
					x1={slot.x - 24}
					y1={roadY}
					x2={slot.x - 3}
					y2={roadY}
					stroke={slot.fill}
					stroke-width="1.8"
					stroke-linecap="round"
					opacity={trailOpacity}
				/>
			{/each}
		{/if}

		{#each slots as slot (slot.kind + '-' + slot.place)}
			{@const entry = slot.kind === 'medic' ? medicEntry : racerEntry}
			{#if entry}
				<g
					transform="translate({slot.x} {roadY}) rotate({faceDeg}) scale(0.72)"
					class="markers-composite-mark marker-body-outline"
				>
					<svg
						x="-14"
						y="-14"
						width="28"
						height="28"
						viewBox={markerViewBox(entry.svg)}
						overflow="visible"
					>
						<g class="marker-body">{@html markerPreviewInnerHtml(entry.svg, slot.fill)}</g>
						{#if slot.kind === 'racer' && showNumber}
							<text
								x="0"
								y={racerPlaceDy(racerStyle)}
								text-anchor="middle"
								dominant-baseline="middle"
								fill="var(--color-surface-50)"
								font-size="8"
								font-weight="bold"
								font-family="Segoe UI,Arial"
								paint-order="stroke"
								stroke="#163a50"
								stroke-width="2.2"
							>{slot.place}</text>
						{:else if slot.kind === 'medic' && showCross && medicCrossPath(medicStyle)}
							<path
								d={medicCrossPath(medicStyle) || ''}
								fill="none"
								stroke="#163a50"
								stroke-width={medicCrossStrokeWidth(medicStyle) + 2.2}
								stroke-linecap="round"
							/>
							<path
								d={medicCrossPath(medicStyle) || ''}
								fill="none"
								stroke="var(--color-surface-50)"
								stroke-width={medicCrossStrokeWidth(medicStyle)}
								stroke-linecap="round"
							/>
						{/if}
					</svg>
				</g>
			{/if}
		{/each}
	</svg>
</div>

<style>
	.markers-composite-mark.marker-body-outline .marker-body :global(path),
	.markers-composite-mark.marker-body-outline .marker-body :global(circle),
	.markers-composite-mark.marker-body-outline .marker-body :global(rect),
	.markers-composite-mark.marker-body-outline .marker-body :global(polygon),
	.markers-composite-mark.marker-body-outline .marker-body :global(ellipse) {
		stroke: #163a50;
		stroke-width: 1.6;
		stroke-linejoin: round;
		paint-order: stroke fill;
	}
</style>
