<script lang="ts">
	import { Popover, Portal } from '@skeletonlabs/skeleton-svelte';
	import Incident from './Incident.svelte';
	import { clock, gap } from './timingDisplay';
	import type { RecoveryCar, SpeedUnit, Standing } from './telemetry';

	type IncidentRecord = {
		id: string;
		driver: string;
		started: string;
		state: 'caution' | 'alert';
		score?: number;
		factors?: RecoveryCar['scoreFactors'];
		reason: string;
		outcome: 'Active' | 'Cleared' | 'Session ended' | 'Unrecoverable' | 'False alarm';
	};

	let {
		raceView,
		incidents,
		alerts,
		incidentHistory,
		speedUnit,
		currentLap,
		raceLaps,
		raceTrack,
		standings,
		followedSlot,
		localSlot,
		medicSlots,
		alwaysMedicNames,
		carsBySlot,
		driverStatuses,
		onFocusIncident,
		onDismiss,
		onMarkFalseAlarm,
		onToggleFollow,
		onMarkMedic,
	}: {
		raceView: boolean;
		incidents: RecoveryCar[];
		alerts: number;
		incidentHistory: IncidentRecord[];
		speedUnit: SpeedUnit;
		currentLap: number;
		raceLaps?: number;
		raceTrack?: string;
		standings: Standing[];
		followedSlot: number | null;
		localSlot?: number | null;
		medicSlots: Set<number>;
		alwaysMedicNames: Set<string>;
		carsBySlot: Map<number, RecoveryCar>;
		driverStatuses: string[];
		onFocusIncident: (slot: number) => void;
		onDismiss: (id?: string) => void;
		onMarkFalseAlarm: (entry: IncidentRecord) => void;
		onToggleFollow: (slot: number) => void;
		onMarkMedic: (slot: number) => void;
	} = $props();
</script>

<aside class="race-panel card p-3">
	{#if !raceView}<h2 class="panel-title">
			Recovery queue
			<span class="flex flex-wrap gap-1">
				{#if alerts}<span class="badge preset-tonal-error" title="Need recovery"
						>{alerts} urgent</span
					>{/if}
				{#if incidents.length > alerts}<span class="badge preset-tonal-warning" title="Possible issues"
						>{incidents.length - alerts} to check</span
					>{/if}
			</span>
		</h2>
		<div class="queue rounded-container bg-surface-100-900 p-2">
			{#each incidents as car (car.incidentId || car.slot)}
				<Incident
					{car}
					{speedUnit}
					select={() => onFocusIncident(car.slot)}
					dismiss={() => onDismiss(car.incidentId)}
				/>
			{:else}<p class="text-sm">All clear</p>{/each}
		</div>
	{/if}
	{#if !raceView}
		<details class="my-3 rounded-container border border-surface-300-700 p-2">
			<summary class="cursor-pointer text-sm font-semibold"
				>Incident history ({incidentHistory.length})</summary
			>
			<div class="mt-2 max-h-72 space-y-2 overflow-auto">
				{#each incidentHistory as entry (entry.id)}
					<article class="rounded-base bg-surface-100-900 p-2 text-sm">
						<strong>{entry.driver}</strong> · {entry.state === 'alert'
							? 'Needs help'
							: 'Check car'} · {entry.outcome}
						<p>{new Date(entry.started).toLocaleTimeString()} · {entry.score ?? '—'} / 100</p>
						{#if entry.factors?.length}
							<ul class="my-1 space-y-0.5">
								{#each entry.factors as factor (factor.label)}
									<li>+{factor.points} · {factor.label}</li>
								{/each}
							</ul>
						{:else}<p>{entry.reason || 'Score breakdown unavailable'}</p>{/if}
						{#if entry.outcome !== 'False alarm'}
							<button
								type="button"
								class="btn preset-tonal-surface mt-1"
								onclick={() => onMarkFalseAlarm(entry)}>False alarm</button
							>
						{/if}
					</article>
				{:else}<p class="text-sm">No incidents recorded.</p>{/each}
			</div>
		</details>
	{/if}
	<h2 class="panel-title">Mini-leaderboard</h2>
	<p class="lap-summary">
		Current lap: <span
			><strong>{currentLap}{raceLaps ? ' / ' + raceLaps : ''}</strong>{#if raceTrack}<b
					>{raceTrack}</b
				>{/if}</span
		>
	</p>
	<div class="table-wrap mini-standings">
		<table class="table">
			<thead><tr><th>Pos</th><th>Driver</th><th>HP</th><th>Time</th><th>Gap</th></tr></thead>
			<tbody>
				{#each standings as car (car.slot)}
					<tr
						class="mini-driver-row"
						class:following-driver={followedSlot === car.slot}
						class:medic-driver={medicSlots.has(car.slot)}
					>
						<td>{car.place || '—'}</td>
						<td
							><Popover positioning={{ placement: 'bottom-start' }}>
								<Popover.Trigger
									class="mini-driver-action"
									aria-label={'Actions for ' + (car.name || 'Car ' + (car.slot + 1))}
								>
									<strong>{car.name || 'Car ' + (car.slot + 1)}</strong
									>{#if medicSlots.has(car.slot)}
										<small class="stat-medic">Medic</small>{/if}
									{#if followedSlot === car.slot}
										<small class="stat-good">Following</small>{/if}
								</Popover.Trigger>
								<Portal>
									<Popover.Positioner class="z-40">
										<Popover.Content
											class="card grid border border-surface-300-700 bg-surface-50-950 p-1 shadow-xl"
										>
											<Popover.Title class="sr-only">Driver actions</Popover.Title>
											<Popover.Context>
												{#snippet children(menu)}
													<button
														type="button"
														class="btn justify-start"
														disabled={followedSlot !== car.slot && !carsBySlot.has(car.slot)}
														onclick={() => {
															onToggleFollow(car.slot);
															menu().setOpen(false);
														}}>{followedSlot === car.slot ? 'Unfollow' : 'Follow'}</button
													>
													{#if localSlot != null && car.slot === localSlot}
														<button type="button" class="btn justify-start" disabled
															>Medic follows view</button
														>
													{:else if alwaysMedicNames.has(car.name)}
														<button type="button" class="btn justify-start" disabled
															>Always medic</button
														>
													{:else}
														<button
															type="button"
															class="btn justify-start"
															onclick={() => {
																onMarkMedic(car.slot);
																menu().setOpen(false);
															}}
															>{medicSlots.has(car.slot) ? 'Unmark as medic' : 'Mark as medic'}</button
														>
													{/if}
												{/snippet}
											</Popover.Context>
										</Popover.Content>
									</Popover.Positioner>
								</Portal>
							</Popover>{#if car.status === 3}
								<span class="stat-finished" title="Finished">(F)</span>
							{:else if car.status >= 4}
								<span class="stat-danger" title={driverStatuses[car.status]}
									>{({ 5: '(DSQ)', 6: '(DNF r)', 8: '(DNF w)' } as Record<number, string>)[
										car.status
									] ?? '(DNF)'}</span
								>
							{/if}</td
						>
						<td
							><span
								class:stat-good={car.health >= 70}
								class:stat-low={car.health >= 30 && car.health < 70}
								class:stat-danger={car.health < 30}>{car.health}%</span
							></td
						>
						<td
							>{clock(
								car.status === 3 ? (car.best ?? car.last ?? car.current) : car.current,
							)}</td
						>
						<td
							>{#if car.place === 1}<strong class="stat-good">Lead</strong>{:else}{gap(
									car.gap,
								)}{/if}</td
						>
					</tr>
				{:else}<tr><td colspan="5">Waiting for standings</td></tr>{/each}
			</tbody>
		</table>
	</div>
</aside>
