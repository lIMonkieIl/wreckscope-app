<script lang="ts">
	import { clock } from './timingDisplay';
	import {
		DEFAULT_REPLAY_SECONDS,
		slideTitle,
		type BetweenRaceAssets,
		type BetweenRaceImage,
		type BetweenRacePack,
		type BetweenRaceSlide,
	} from './betweenRace';
	import type { Standing } from './telemetry';

	let {
		slide,
		pack,
		assets = null,
		replaySeconds = DEFAULT_REPLAY_SECONDS,
		carPreview,
	}: {
		slide: BetweenRaceSlide;
		pack: BetweenRacePack;
		assets?: BetweenRaceAssets | null;
		replaySeconds?: number;
		carPreview: (id?: string) => string;
	} = $props();

	let top3 = $derived(pack.top3.length ? pack.top3 : pack.standings.slice(0, 3));
	let fieldRest = $derived(
		pack.fieldRest.length
			? pack.fieldRest
			: pack.standings
					.filter((s) => s.place >= 4 && s.place <= 10)
					.sort((a, b) => a.place - b.place),
	);
	let fastest = $derived(pack.fastest ?? null);
	let medic = $derived(pack.medicStats ?? null);
	let screenshots = $derived(assets?.screenshots ?? []);
	let collage = $derived(assets?.collage ?? []);
	let artWall = $derived(assets?.artWall ?? []);
	let gameArt = $derived(assets?.gameArt ?? []);
	/** Live seconds left on the Last-Ns once-slide (matches dashboard advance timer). */
	let replayLeftSec = $state(replaySeconds);
	let title = $derived(
		slide === 'replay' ? replayCountdownTitle(replayLeftSec) : slideTitle(slide, replaySeconds),
	);

	function formatStuck(sec: number) {
		if (sec < 60) return `${sec}s`;
		const m = Math.floor(sec / 60);
		const s = sec % 60;
		return s ? `${m}m ${s}s` : `${m}m`;
	}

	$effect(() => {
		if (slide !== 'replay') {
			replayLeftSec = replaySeconds;
			return;
		}
		const durationMs = Math.max(1, Math.round(replaySeconds) * 1000);
		const startedAt = performance.now();
		const tick = () => {
			const leftMs = Math.max(0, durationMs - (performance.now() - startedAt));
			replayLeftSec = Math.max(0, Math.ceil(leftMs / 1000));
		};
		tick();
		const id = setInterval(tick, 200);
		return () => clearInterval(id);
	});

	function replayCountdownTitle(sec: number) {
		const n = Math.max(0, Math.floor(sec));
		if (n <= 0) return '0s left';
		return n === 1 ? '1s left' : `${n}s left`;
	}

	function placeLabel(car: Standing) {
		return car.place ? `P${car.place}` : '—';
	}

	function driverName(car: Standing) {
		return car.name || `Car ${car.slot + 1}`;
	}

	function mosaicClass(images: BetweenRaceImage[], mode: 'cover' | 'contain' = 'cover') {
		const n = images.length;
		const fit = mode === 'contain' ? ' mosaic-contain mosaic-wall' : '';
		if (n <= 1) return 'mosaic mosaic-1' + fit;
		if (n === 2) return 'mosaic mosaic-2' + fit;
		if (n <= 4) return 'mosaic mosaic-4' + fit;
		if (n <= 6) return 'mosaic mosaic-6' + fit;
		if (n <= 9) return 'mosaic mosaic-many' + fit;
		return 'mosaic mosaic-12' + fit;
	}
</script>

<div
	class="between-race-slideshow"
	data-slide={slide}
	role="status"
	aria-live="polite"
	aria-label={title}
>
	<div class="between-race-chrome">
		<span class="between-race-kicker">{pack.track || 'Between races'}</span>
		<span class="between-race-title">{title}</span>
	</div>

	<div class="slide-layers">
		<div
			class="slide-layer slide-layer-fill"
			class:active={slide === 'replay'}
			aria-hidden={slide !== 'replay'}
		>
			<p class="between-race-hint">Next race loading</p>
		</div>

		<div
			class="slide-layer slide-layer-fill slide-layer-results"
			class:active={slide === 'podium'}
			aria-hidden={slide !== 'podium'}
		>
			<div class="results-panel" aria-label="Results">
				{#if fastest}
					<p class="fastest-lap">
						<span class="fastest-label">Fastest lap</span>
						<strong class="fastest-name">{driverName(fastest)}</strong>
						<span class="fastest-time">{clock(fastest.best)}</span>
						{#if fastest.place}
							<span class="fastest-place">{placeLabel(fastest)}</span>
						{/if}
					</p>
				{/if}

				{#if top3.length}
					<div class="podium-row" aria-label="Top three">
						{#each top3 as car (car.slot)}
							<article class="podium-card" data-place={car.place}>
								<span class="podium-place">{placeLabel(car)}</span>
								{#if carPreview(car.carId)}
									<img
										src={carPreview(car.carId)}
										class="podium-car"
										alt=""
										loading="lazy"
									/>
								{/if}
								<strong class="podium-name">{driverName(car)}</strong>
								<span class="podium-meta">{car.carName || car.carId || '—'}</span>
								<span class="podium-best">Best {clock(car.best)}</span>
							</article>
						{/each}
					</div>
				{:else}
					<p class="podium-empty">No finishing order captured.</p>
				{/if}

				{#if fieldRest.length}
					<ul class="field-rest" aria-label="Places four to ten">
						{#each fieldRest as car (car.slot)}
							<li class="field-row">
								<span class="field-place">{placeLabel(car)}</span>
								{#if carPreview(car.carId)}
									<img
										src={carPreview(car.carId)}
										class="field-car"
										alt=""
										loading="lazy"
									/>
								{/if}
								<span class="field-name">{driverName(car)}</span>
								<span class="field-best">{clock(car.best)}</span>
							</li>
						{/each}
					</ul>
				{/if}
			</div>
			<p class="between-race-hint">Next race loading</p>
		</div>

		<div
			class="slide-layer slide-layer-fill slide-layer-results"
			class:active={slide === 'medic'}
			aria-hidden={slide !== 'medic'}
		>
			{#if medic}
				<div class="results-panel medic-panel" aria-label="Medic results">
					<div class="medic-hero" aria-label="Headline stats">
						<article class="medic-stat">
							<span class="medic-stat-label">Accidents</span>
							<strong class="medic-stat-value">{medic.accidents}</strong>
						</article>
						<article class="medic-stat" data-accent="rescue">
							<span class="medic-stat-label">Rescues</span>
							<strong class="medic-stat-value">{medic.rescues}</strong>
						</article>
						<article class="medic-stat">
							<span class="medic-stat-label">Unrecoverable</span>
							<strong class="medic-stat-value">{medic.unrecoverable}</strong>
						</article>
					</div>

					<p class="medic-subline">
						<span>Recovered {medic.recovered}</span>
						<span>Checks {medic.checks}</span>
						<span>Peak queue {medic.peakQueue}</span>
						<span class="medic-yours">Yours {medic.yours}</span>
					</p>

					{#if medic.longestStuckSec > 0}
						<p class="medic-longest">
							Longest stuck
							<strong>{medic.longestStuckDriver || '—'}</strong>
							<span>{formatStuck(medic.longestStuckSec)}</span>
						</p>
					{/if}

					{#if medic.reasonMix.length}
						<ul class="medic-reasons" aria-label="Reason mix">
							{#each medic.reasonMix as chip (chip.label)}
								<li>
									<span>{chip.label}</span>
									<strong>{chip.count}</strong>
								</li>
							{/each}
						</ul>
					{/if}

					{#if medic.rescuedList.length}
						<ul class="medic-rescued" aria-label="Rescued">
							{#each medic.rescuedList as row (row.driver + row.durationSec)}
								<li>
									<strong>{row.driver}</strong>
									<span>{row.title}</span>
									<span>{formatStuck(row.durationSec)}</span>
								</li>
							{/each}
						</ul>
					{/if}

					{#if medic.perMedic && medic.perMedic.length > 1}
						<ul class="medic-crew" aria-label="Medic rescues">
							{#each medic.perMedic as row (row.slot)}
								<li>
									<span>{row.name}</span>
									<strong>{row.rescues}</strong>
								</li>
							{/each}
						</ul>
					{/if}

					<p class="medic-footer">Rescue = medic nearby, then car cleared soon after.</p>
				</div>
			{:else}
				<p class="podium-empty">No medic stats for this race.</p>
			{/if}
			<p class="between-race-hint">Next race loading</p>
		</div>

		<div
			class="slide-layer slide-layer-fill"
			class:active={slide === 'screenshots'}
			aria-hidden={slide !== 'screenshots'}
		>
			{#if screenshots.length}
				<div class={mosaicClass(screenshots)} aria-label="Screenshots">
					{#each screenshots.slice(0, 9) as img (img.name)}
						<figure class="mosaic-cell">
							<img src={img.dataURL} alt="" loading="lazy" />
						</figure>
					{/each}
				</div>
			{/if}
			<p class="between-race-hint">Next race loading</p>
		</div>

		<div
			class="slide-layer slide-layer-fill"
			class:active={slide === 'collage'}
			aria-hidden={slide !== 'collage'}
		>
			{#if collage.length}
				<div class={mosaicClass(collage, 'contain')} aria-label="Garage wall">
					{#each collage.slice(0, 12) as img (img.name)}
						<figure class="mosaic-cell" data-kind="car_icon">
							<img src={img.dataURL} alt="" loading="lazy" />
						</figure>
					{/each}
				</div>
			{/if}
			<p class="between-race-hint">Next race loading</p>
		</div>

		<div
			class="slide-layer slide-layer-fill"
			class:active={slide === 'artwall'}
			aria-hidden={slide !== 'artwall'}
		>
			{#if artWall.length}
				<div class={mosaicClass(artWall, 'contain')} aria-label="Art wall">
					{#each artWall.slice(0, 12) as img (img.name)}
						<figure class="mosaic-cell" data-kind="decal">
							<img src={img.dataURL} alt="" loading="lazy" />
						</figure>
					{/each}
				</div>
			{/if}
			<p class="between-race-hint">Next race loading</p>
		</div>

		<div
			class="slide-layer slide-layer-fill"
			class:active={slide === 'gameart'}
			aria-hidden={slide !== 'gameart'}
		>
			{#if gameArt.length}
				<div class={mosaicClass(gameArt)} aria-label="Game art">
					{#each gameArt.slice(0, 9) as img (img.name)}
						<figure class="mosaic-cell">
							<img src={img.dataURL} alt="" loading="lazy" />
						</figure>
					{/each}
				</div>
			{/if}
			<p class="between-race-hint">Next race loading</p>
		</div>
	</div>
</div>

<style>
	.between-race-slideshow {
		pointer-events: none;
		position: absolute;
		inset: 0;
		z-index: 3;
		width: 100%;
		height: 100%;
		box-sizing: border-box;
		display: grid;
		grid-template-rows: auto minmax(0, 1fr);
		padding: 0.75rem 0.85rem 1rem;
		background: linear-gradient(
			180deg,
			color-mix(in oklab, var(--map-canvas) 78%, transparent) 0%,
			transparent 28%,
			transparent 62%,
			color-mix(in oklab, var(--map-canvas) 55%, transparent) 100%
		);
		transition: background 700ms ease;
	}
	.between-race-slideshow[data-slide='podium'],
	.between-race-slideshow[data-slide='medic'],
	.between-race-slideshow[data-slide='screenshots'],
	.between-race-slideshow[data-slide='collage'],
	.between-race-slideshow[data-slide='artwall'],
	.between-race-slideshow[data-slide='gameart'] {
		background: linear-gradient(
			180deg,
			color-mix(in oklab, var(--map-canvas) 90%, transparent) 0%,
			color-mix(in oklab, var(--map-canvas) 78%, transparent) 40%,
			color-mix(in oklab, var(--map-canvas) 88%, transparent) 100%
		);
	}
	.between-race-chrome {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.35rem 0.75rem;
		justify-content: space-between;
		z-index: 2;
	}
	.between-race-kicker {
		font-size: 0.75rem;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		opacity: 0.72;
		color: var(--map-label, inherit);
	}
	.between-race-title {
		font-size: 1.05rem;
		font-weight: 700;
		color: var(--map-label, inherit);
		transition: opacity 500ms ease;
	}
	.slide-layers {
		position: relative;
		min-height: 0;
		height: 100%;
		width: 100%;
	}
	.slide-layer {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		display: grid;
		opacity: 0;
		transform: translateY(0.35rem);
		transition:
			opacity 700ms ease,
			transform 700ms ease;
		pointer-events: none;
	}
	.slide-layer.active {
		opacity: 1;
		transform: none;
		z-index: 1;
	}
	.slide-layer-fill {
		grid-template-rows: minmax(0, 1fr) auto;
		align-content: stretch;
		gap: 0.45rem;
		min-height: 0;
	}
	/* Image slides: mosaic owns the panel; hint overlays the bottom edge. */
	.slide-layer-fill:has(.mosaic) {
		grid-template-rows: minmax(0, 1fr);
		gap: 0;
	}
	.slide-layer-fill:has(.mosaic) .between-race-hint {
		position: absolute;
		left: 0;
		bottom: 0;
		z-index: 2;
		padding: 0.35rem 0.15rem;
		text-shadow: 0 1px 2px color-mix(in oklab, black 70%, transparent);
	}
	.between-race-hint {
		align-self: end;
		margin: 0;
		font-size: 0.8rem;
		opacity: 0.65;
		color: var(--map-label, inherit);
	}
	.results-panel {
		min-height: 0;
		height: 100%;
		display: grid;
		gap: 0.85rem;
		align-content: center;
		justify-items: stretch;
		max-width: min(52rem, 100%);
		width: 100%;
		margin: 0 auto;
		padding: 0.35rem 0.15rem;
		overflow: auto;
	}
	.mosaic {
		min-height: 0;
		width: 100%;
		height: 100%;
		display: grid;
		gap: 0.45rem;
		align-content: stretch;
		align-items: stretch;
		justify-items: stretch;
		padding: 0;
		box-sizing: border-box;
	}
	/* Explicit 1fr rows so cells grow with the panel (incl. fullscreen). */
	.mosaic-1 {
		grid-template-columns: minmax(0, 1fr);
		grid-template-rows: minmax(0, 1fr);
		width: 100%;
		max-width: none;
		margin: 0;
		gap: 0;
	}
	.mosaic-2 {
		grid-template-columns: repeat(2, minmax(0, 1fr));
		grid-template-rows: minmax(0, 1fr);
	}
	.mosaic-4 {
		grid-template-columns: repeat(2, minmax(0, 1fr));
		grid-template-rows: repeat(2, minmax(0, 1fr));
	}
	.mosaic-6 {
		grid-template-columns: repeat(3, minmax(0, 1fr));
		grid-template-rows: repeat(2, minmax(0, 1fr));
	}
	.mosaic-many {
		grid-template-columns: repeat(3, minmax(0, 1fr));
		grid-template-rows: repeat(3, minmax(0, 1fr));
	}
	.mosaic-12 {
		grid-template-columns: repeat(4, minmax(0, 1fr));
		grid-template-rows: repeat(3, minmax(0, 1fr));
	}
	.mosaic-wall {
		gap: clamp(0.35rem, 0.8vmin, 0.65rem);
	}
	.mosaic-cell {
		margin: 0;
		min-width: 0;
		min-height: 0;
		width: 100%;
		height: 100%;
		overflow: hidden;
		border-radius: 0.45rem;
		background: color-mix(in oklab, var(--color-surface-100-900, #1a2224) 70%, transparent);
		border: 1px solid color-mix(in oklab, var(--map-label, #9aa8b0) 14%, transparent);
	}
	/* Single screenshot / game-art: full-bleed cover like the map SVG. */
	.mosaic-1 .mosaic-cell {
		border-radius: 0.35rem;
		border: none;
		background: transparent;
	}
	.mosaic-cell img {
		display: block;
		width: 100%;
		height: 100%;
		object-fit: cover;
		object-position: center;
	}
	/* Garage / art wall tiles: contain so the full car or decal stays visible. */
	.mosaic-cell[data-kind='car_icon'] img,
	.mosaic-cell[data-kind='decal'] img {
		object-fit: contain;
		object-position: center;
		padding: clamp(0.35rem, 1.2vmin, 0.75rem);
		background: color-mix(in oklab, black 28%, transparent);
	}
	/* Fullscreen / expanded map: mosaics edge-to-edge inside the surface. */
	:global(.map-surface:is(:fullscreen, .map-expanded)) .between-race-slideshow {
		padding: 0.55rem 0.55rem 0.65rem;
	}
	:global(.map-surface:is(:fullscreen, .map-expanded)) .mosaic {
		height: 100%;
		width: 100%;
	}
	:global(.map-surface:is(:fullscreen, .map-expanded)) .mosaic-1 .mosaic-cell,
	:global(.map-surface:is(:fullscreen, .map-expanded)) .mosaic-1 .mosaic-cell img {
		border-radius: 0;
	}
	.fastest-lap {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.35rem 0.65rem;
		margin: 0;
		padding: 0.65rem 0.85rem;
		border-radius: var(--radius-container, 0.75rem);
		background: color-mix(in oklab, var(--color-surface-100-900, #1a2224) 92%, transparent);
		border: 1px solid color-mix(in oklab, #e8c56a 28%, transparent);
		color: var(--map-label, inherit);
	}
	.fastest-label {
		font-size: 0.7rem;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		opacity: 0.75;
	}
	.fastest-name {
		font-size: 0.95rem;
	}
	.fastest-time {
		font-variant-numeric: tabular-nums;
		font-weight: 700;
		color: #e8c56a;
	}
	.fastest-place {
		margin-left: auto;
		font-size: 0.75rem;
		opacity: 0.7;
	}
	.podium-row {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 0.75rem;
		justify-items: stretch;
	}
	.podium-card {
		display: grid;
		gap: 0.3rem;
		justify-items: center;
		text-align: center;
		padding: 1rem 0.65rem;
		border-radius: var(--radius-container, 0.75rem);
		background: color-mix(in oklab, var(--color-surface-100-900, #1a2224) 92%, transparent);
		border: 1px solid color-mix(in oklab, var(--map-label, #9aa8b0) 22%, transparent);
	}
	.podium-card[data-place='1'] {
		order: 2;
		transform: translateY(-0.35rem);
	}
	.podium-card[data-place='2'] {
		order: 1;
	}
	.podium-card[data-place='3'] {
		order: 3;
	}
	.podium-place {
		font-size: 0.95rem;
		font-weight: 700;
		letter-spacing: 0.06em;
		opacity: 0.85;
	}
	.podium-card[data-place='1'] .podium-place {
		color: #e8c56a;
	}
	.podium-card[data-place='2'] .podium-place {
		color: #c5d0d8;
	}
	.podium-card[data-place='3'] .podium-place {
		color: #d0a07a;
	}
	.podium-car {
		height: 3rem;
		width: auto;
		max-width: 100%;
		object-fit: contain;
	}
	.podium-name {
		font-size: 1.05rem;
		line-height: 1.2;
		overflow: hidden;
		text-overflow: ellipsis;
		max-width: 100%;
	}
	.podium-meta,
	.podium-best {
		font-size: 0.75rem;
		opacity: 0.7;
	}
	.podium-empty {
		text-align: center;
		opacity: 0.7;
		margin: 0;
	}
	.field-rest {
		list-style: none;
		margin: 0;
		padding: 0.45rem 0.55rem;
		display: grid;
		gap: 0.25rem;
		border-radius: var(--radius-container, 0.75rem);
		background: color-mix(in oklab, var(--color-surface-100-900, #1a2224) 88%, transparent);
		border: 1px solid color-mix(in oklab, var(--map-label, #9aa8b0) 16%, transparent);
	}
	.field-row {
		display: grid;
		grid-template-columns: 2.2rem 2rem minmax(0, 1fr) auto;
		align-items: center;
		gap: 0.4rem;
		padding: 0.25rem 0.4rem;
		font-size: 0.82rem;
		color: var(--map-label, inherit);
	}
	.field-place {
		font-weight: 700;
		opacity: 0.8;
		font-variant-numeric: tabular-nums;
	}
	.field-car {
		height: 1.2rem;
		width: 1.9rem;
		object-fit: contain;
	}
	.field-name {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.field-best {
		font-variant-numeric: tabular-nums;
		opacity: 0.7;
	}
	@media (max-width: 40rem) {
		.podium-row {
			grid-template-columns: 1fr;
			max-width: 18rem;
			margin: 0 auto;
		}
		.podium-card[data-place='1'],
		.podium-card[data-place='2'],
		.podium-card[data-place='3'] {
			order: 0;
			transform: none;
		}
		.field-row {
			grid-template-columns: 2rem 1.75rem minmax(0, 1fr) auto;
		}
		.mosaic-many,
		.mosaic-6,
		.mosaic-12 {
			grid-template-columns: repeat(2, minmax(0, 1fr));
			grid-template-rows: repeat(auto-fit, minmax(0, 1fr));
		}
	}
	.medic-panel {
		gap: 0.65rem;
		align-content: start;
	}
	.medic-hero {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 0.55rem;
	}
	.medic-stat {
		display: grid;
		gap: 0.2rem;
		justify-items: center;
		text-align: center;
		padding: 0.75rem 0.45rem;
		border-radius: var(--radius-container, 0.75rem);
		background: color-mix(in oklab, var(--color-surface-100-900, #1a2224) 92%, transparent);
		border: 1px solid color-mix(in oklab, var(--map-label, #9aa8b0) 18%, transparent);
		color: var(--map-label, inherit);
	}
	.medic-stat[data-accent='rescue'] {
		border-color: color-mix(in oklab, #55c3fe 40%, transparent);
	}
	.medic-stat-label {
		font-size: 0.68rem;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		opacity: 0.72;
	}
	.medic-stat-value {
		font-size: 1.55rem;
		font-variant-numeric: tabular-nums;
		line-height: 1;
	}
	.medic-subline,
	.medic-longest,
	.medic-footer {
		margin: 0;
		color: var(--map-label, inherit);
	}
	.medic-subline {
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem 0.85rem;
		font-size: 0.8rem;
		opacity: 0.85;
	}
	.medic-yours {
		font-weight: 700;
	}
	.medic-longest {
		font-size: 0.82rem;
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem 0.55rem;
		align-items: baseline;
	}
	.medic-reasons,
	.medic-rescued,
	.medic-crew {
		list-style: none;
		margin: 0;
		padding: 0.4rem 0.55rem;
		display: grid;
		gap: 0.25rem;
		border-radius: var(--radius-container, 0.75rem);
		background: color-mix(in oklab, var(--color-surface-100-900, #1a2224) 88%, transparent);
		border: 1px solid color-mix(in oklab, var(--map-label, #9aa8b0) 14%, transparent);
		color: var(--map-label, inherit);
	}
	.medic-reasons {
		grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
		gap: 0.35rem 0.75rem;
	}
	.medic-reasons li,
	.medic-crew li {
		display: flex;
		justify-content: space-between;
		gap: 0.5rem;
		font-size: 0.78rem;
	}
	.medic-rescued li {
		display: grid;
		grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr) auto;
		gap: 0.35rem 0.55rem;
		align-items: baseline;
		font-size: 0.8rem;
	}
	.medic-rescued li span:last-child,
	.medic-crew li strong,
	.medic-reasons li strong {
		font-variant-numeric: tabular-nums;
		opacity: 0.85;
	}
	.medic-footer {
		font-size: 0.72rem;
		opacity: 0.55;
	}
	@media (max-width: 640px) {
		.medic-hero {
			grid-template-columns: 1fr;
		}
		.medic-rescued li {
			grid-template-columns: minmax(0, 1fr) auto;
		}
		.medic-rescued li span:nth-child(2) {
			grid-column: 1 / -1;
			opacity: 0.75;
			font-size: 0.72rem;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.between-race-slideshow,
		.slide-layer,
		.between-race-title {
			transition: none;
		}
		.slide-layer {
			transform: none;
		}
	}
</style>
