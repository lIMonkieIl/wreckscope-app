<script lang="ts">
	import { clock } from './timingDisplay';
	import type { BetweenRacePack, BetweenRaceSlide } from './betweenRace';
	import type { Standing } from './telemetry';

	let {
		slide,
		pack,
		carPreview,
	}: {
		slide: BetweenRaceSlide;
		pack: BetweenRacePack;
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

	function placeLabel(car: Standing) {
		return car.place ? `P${car.place}` : '—';
	}

	function driverName(car: Standing) {
		return car.name || `Car ${car.slot + 1}`;
	}
</script>

<div
	class="between-race-slideshow"
	data-slide={slide}
	role="status"
	aria-live="polite"
	aria-label={slide === 'replay' ? 'Last 30 seconds' : 'Results'}
>
	<div class="between-race-chrome">
		<span class="between-race-kicker">{pack.track || 'Between races'}</span>
		<span class="between-race-title"
			>{slide === 'replay' ? 'Last 30 seconds' : 'Results'}</span
		>
	</div>

	<div class="slide-layers">
		<div class="slide-layer" class:active={slide === 'replay'} aria-hidden={slide !== 'replay'}>
			<p class="between-race-hint">Next race loading</p>
		</div>

		<div
			class="slide-layer slide-layer-card"
			class:active={slide === 'podium'}
			aria-hidden={slide !== 'podium'}
		>
			<div class="between-race-card" aria-label="Results">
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
		</div>
	</div>
</div>

<style>
	.between-race-slideshow {
		pointer-events: none;
		position: absolute;
		inset: 0;
		z-index: 3;
		display: grid;
		grid-template-rows: auto 1fr;
		padding: 0.75rem 0.85rem 1rem;
		background: linear-gradient(
			180deg,
			color-mix(in oklab, var(--map-canvas) 72%, transparent) 0%,
			transparent 32%,
			transparent 68%,
			color-mix(in oklab, var(--map-canvas) 48%, transparent) 100%
		);
		transition: background 700ms ease;
	}
	.between-race-slideshow[data-slide='podium'] {
		background: color-mix(in oklab, var(--map-canvas) 86%, transparent);
	}
	.between-race-chrome {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.35rem 0.75rem;
		justify-content: space-between;
		z-index: 1;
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
	}
	.slide-layer {
		position: absolute;
		inset: 0;
		display: grid;
		align-content: end;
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
	.slide-layer-card {
		align-content: center;
	}
	.between-race-hint {
		align-self: end;
		margin: 0;
		font-size: 0.8rem;
		opacity: 0.65;
		color: var(--map-label, inherit);
	}
	.between-race-card {
		display: grid;
		gap: 0.75rem;
		align-content: center;
		align-self: center;
		max-width: 44rem;
		width: 100%;
		margin: 0 auto;
	}
	.fastest-lap {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0.35rem 0.65rem;
		margin: 0;
		padding: 0.55rem 0.75rem;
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
		gap: 0.65rem;
		justify-items: stretch;
	}
	.podium-card {
		display: grid;
		gap: 0.25rem;
		justify-items: center;
		text-align: center;
		padding: 0.9rem 0.55rem;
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
		font-size: 0.9rem;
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
		height: 2.5rem;
		width: auto;
		max-width: 100%;
		object-fit: contain;
	}
	.podium-name {
		font-size: 0.98rem;
		line-height: 1.2;
		overflow: hidden;
		text-overflow: ellipsis;
		max-width: 100%;
	}
	.podium-meta,
	.podium-best {
		font-size: 0.72rem;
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
		padding: 0.35rem 0.45rem;
		display: grid;
		gap: 0.2rem;
		border-radius: var(--radius-container, 0.75rem);
		background: color-mix(in oklab, var(--color-surface-100-900, #1a2224) 88%, transparent);
		border: 1px solid color-mix(in oklab, var(--map-label, #9aa8b0) 16%, transparent);
	}
	.field-row {
		display: grid;
		grid-template-columns: 2.2rem 2rem minmax(0, 1fr) auto;
		align-items: center;
		gap: 0.4rem;
		padding: 0.2rem 0.35rem;
		font-size: 0.78rem;
		color: var(--map-label, inherit);
	}
	.field-place {
		font-weight: 700;
		opacity: 0.8;
		font-variant-numeric: tabular-nums;
	}
	.field-car {
		height: 1.15rem;
		width: 1.85rem;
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
