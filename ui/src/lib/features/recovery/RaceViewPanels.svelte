<script lang="ts">
	import { displaySpeed } from './speed';
	import { clock, gap } from './timingDisplay';
	import { completedLaps } from './laps';
	import type { RecoveryCar, SpeedUnit, Standing } from './telemetry';

	let {
		compactLayout,
		leaderboardOpen = $bindable(),
		raceDetailsOpen = $bindable(),
		standings,
		carsBySlot,
		driverStatuses,
		trackStatuses,
		raceLaps,
		fastestBest,
		speedUnit,
		trackImage,
		raceTrack,
		demoMode,
		raceState,
		raceRows,
		carPreview,
	}: {
		compactLayout: boolean;
		leaderboardOpen: boolean;
		raceDetailsOpen: boolean;
		standings: Standing[];
		carsBySlot: Map<number, RecoveryCar>;
		driverStatuses: string[];
		trackStatuses: string[];
		raceLaps?: number;
		fastestBest?: number | null;
		speedUnit: SpeedUnit;
		trackImage: string;
		raceTrack?: string;
		demoMode: boolean;
		raceState: string;
		raceRows: Array<[string, string | number | undefined] | string[]>;
		carPreview: (id?: string) => string;
	} = $props();
</script>

<section class="race-panel card p-3 leaderboard-panel">
	<h2 class="panel-title">
		{#if compactLayout}
			<button
				type="button"
				class="panel-toggle"
				aria-expanded={leaderboardOpen}
				aria-controls="raceLeaderboard"
				onclick={() => (leaderboardOpen = !leaderboardOpen)}
			>
				<span>Ext. leaderboard</span><span class="badge preset-tonal-surface"
					>{standings.length} drivers</span
				><span aria-hidden="true">{leaderboardOpen ? '▴' : '▾'}</span>
			</button>
		{:else}
			Ext. leaderboard <span class="badge preset-tonal-surface">{standings.length} drivers</span>
		{/if}
	</h2>
	<div id="raceLeaderboard" class="table-wrap" hidden={compactLayout && !leaderboardOpen}>
		<table class="table extended-standings">
			<thead
				><tr
					><th>Pos</th><th>Player</th><th>Car</th><th>Status</th><th>Track status</th><th>Lap</th
					><th>Progress</th><th>HP</th><th>Frags / wrecks</th><th>Gap</th><th>Last lap</th><th
						>Best lap</th
					><th>Best sectors 1/2/3</th><th>Speed</th></tr
				></thead
			>
			<tbody>
				{#each standings as car (car.slot)}
					{@const live = carsBySlot.get(car.slot)}
					<tr>
						<td>{car.place ? 'P' + car.place : '—'}</td>
						<td
							><strong>{car.name || 'Car ' + (car.slot + 1)}</strong><small class="driver-slot"
								>Slot: {car.slot}</small
							></td
						>
						<td
							><span class="flex items-center gap-2"
								>{#if carPreview(car.carId)}<img
										src={carPreview(car.carId)}
										class="h-8 w-14 shrink-0 object-contain"
										alt=""
										loading="lazy"
									/>{/if}{car.carName || car.carId || '—'}</span
							></td
						>
						<td
							><span
								class="timing-badge"
								class:stat-good={car.status === 2}
								class:stat-finished={car.status === 3}
								class:stat-danger={car.status >= 4}
								>{#if car.status >= 4 && car.status !== 5}DNF<br />({car.status === 7
										? 'Timeout'
										: driverStatuses[car.status]}){:else}{driverStatuses[car.status] ??
										'—'}{/if}</span
							></td
						>
						<td
							>{car.trackStatus == null ? '—' : (trackStatuses[car.trackStatus] ?? 'Unknown')}</td
						>
						<td
							><strong>{completedLaps(car.lap)}</strong>{#if raceLaps}
								<span class="timing-muted">/ {raceLaps}</span>{/if}</td
						>
						<td
							>{#if car.progress != null}<span class="timing-progress"
									><progress
										class="lap-progress"
										max="1"
										value={car.progress}
										aria-label="Lap progress"
									></progress><strong>{Math.round(car.progress * 100)}%</strong></span
								>{:else}—{/if}</td
						>
						<td
							><span
								class="health-badge"
								class:stat-good={car.health >= 70}
								class:stat-low={car.health >= 30 && car.health < 70}
								class:stat-danger={car.health < 30}>{car.health}%</span
							></td
						>
						<td
							>{#if car.frags != null && car.wrecks != null}<strong class="stat-good sector-time"
									>F: {car.frags}</strong
								><strong class="stat-danger sector-time">W: {car.wrecks}</strong
								>{:else}—{/if}</td
						>
						<td
							>{#if car.place === 1}<strong class="stat-good">Leader</strong>{:else}{gap(
									car.gap,
								)}{/if}</td
						>
						<td>{clock(car.last)}</td>
						<td
							><strong
								class="best-time"
								class:fastest-time={car.best != null && car.best === fastestBest}
								>{clock(car.best)}</strong
							></td
						>
						<td
							>{#if car.bestSectors}{#each car.bestSectors as sector, index (index)}<span
										class="sector-time"
										><span class="timing-muted">S{index + 1}:</span> {clock(sector)}</span
									>{/each}{:else}—{/if}</td
						>
						<td
							>{#if live}<strong>{displaySpeed(live.speed, speedUnit)}</strong>
								<small class="timing-muted">{speedUnit}</small>{:else}—{/if}</td
						>
					</tr>
				{:else}<tr><td colspan="14">No participants yet</td></tr>{/each}
			</tbody>
		</table>
	</div>
</section>
<aside class="race-panel card p-3 session-panel">
	<h2 class="panel-title">
		{#if compactLayout}
			<button
				type="button"
				class="panel-toggle"
				aria-expanded={raceDetailsOpen}
				aria-controls="raceDetails"
				onclick={() => (raceDetailsOpen = !raceDetailsOpen)}
			>
				<span>Race details</span><span class="badge preset-tonal-surface">{raceState}</span
				><span aria-hidden="true">{raceDetailsOpen ? '▴' : '▾'}</span>
			</button>
		{:else}
			Race details
		{/if}
	</h2>
	<div id="raceDetails" hidden={compactLayout && !raceDetailsOpen}>
		{#if trackImage}<img
				src={trackImage}
				alt={raceTrack || 'Track preview'}
				class="mt-3 max-h-40 w-full rounded-container object-contain"
				loading="lazy"
			/>{#if demoMode}<p class="mt-1 text-xs">
					Example track preview · map uses simulated positions
				</p>{/if}{/if}
		<dl class="session-rows">
			{#each raceRows as [label, value]}<dt>{label}</dt>
				<dd
					class:stat-good={label === 'Race status' && value === 'Racing'}
					class:race-status-value={label === 'Race status' && value !== 'Racing'}
					class:timing-muted={label === 'Track ID'}
					class:track-name-value={label === 'Track name'}
				>
					{value}
				</dd>{/each}
		</dl>
	</div>
</aside>
