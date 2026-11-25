<script lang="ts">
	import { displaySpeed } from './speed';
	import type {
		DashboardView,
		RaceDetails,
		RecoveryCar,
		SpeedUnit,
		Standing,
		TelemetrySnapshot,
	} from './telemetry';

	let {
		snapshot,
		speedUnit,
		race,
		standings,
		localCar,
		localStanding,
		alerts,
		cautionCount,
		raceState,
		connectionLabel,
		view,
		raceRows,
	}: {
		snapshot: TelemetrySnapshot;
		speedUnit: SpeedUnit;
		race?: RaceDetails;
		standings: Standing[];
		localCar?: RecoveryCar;
		localStanding?: Standing;
		alerts: number;
		cautionCount: number;
		raceState: string;
		connectionLabel: string;
		view: DashboardView;
		raceRows: [string, string][];
	} = $props();

	function clock(ms?: number | null) {
		if (ms == null || ms < 0) return '—';
		const minutes = Math.floor(ms / 60000);
		return (
			String(minutes).padStart(2, '0') + ':' + ((ms % 60000) / 1000).toFixed(3).padStart(6, '0')
		);
	}

	function num(v: unknown, digits = 3) {
		if (typeof v !== 'number' || Number.isNaN(v)) return '—';
		return Number.isInteger(v) ? String(v) : v.toFixed(digits);
	}

	function entries(obj: Record<string, unknown> | object | null | undefined): [string, string][] {
		if (!obj) return [];
		return Object.entries(obj as Record<string, unknown>).map(([k, v]) => {
			if (v == null) return [k, '—'];
			if (typeof v === 'number') return [k, num(v)];
			if (typeof v === 'boolean') return [k, v ? 'true' : 'false'];
			if (Array.isArray(v)) return [k, v.length ? v.join(', ') : '[]'];
			if (typeof v === 'object') return [k, '{…}'];
			return [k, String(v)];
		});
	}

	let player = $derived(snapshot.player);
	let car = $derived((player?.carPlayer ?? {}) as Record<string, unknown>);
	let driveline = $derived((car.driveline ?? {}) as Record<string, unknown>);
	let engine = $derived((car.engine ?? {}) as Record<string, unknown>);
	let input = $derived((car.input ?? {}) as Record<string, unknown>);
	let assists = $derived((car.assists ?? {}) as Record<string, unknown>);
	let chassis = $derived((car.chassis ?? {}) as Record<string, unknown>);
	let orientation = $derived((car.orientation ?? {}) as Record<string, unknown>);
	let velocity = $derived((car.velocity ?? {}) as Record<string, unknown>);
	let tires = $derived(
		Array.isArray(car.tires) ? (car.tires as Record<string, unknown>[]) : [],
	);
	let tireLabels = ['FL', 'FR', 'RL', 'RR'];

	let speedShown = $derived(localCar ? displaySpeed(localCar.speed, speedUnit) : null);
</script>

<section class="dev-layout" aria-label="Dev telemetry layout">
	<header class="dev-top">
		<div>
			<p class="dev-kicker">Dev layout</p>
			<h2 class="dev-title">Mapped telemetry</h2>
			<p class="dev-sub">
				Verification dump — not the final carboard look. Switch back to Classic for racing.
			</p>
		</div>
		<div class="dev-meta">
			<span class="pill">{connectionLabel}</span>
			<span class="pill muted">{raceState}</span>
			<span class="pill muted">{view === 'race' ? 'Race view' : 'Recovery view'}</span>
			<span class="pill muted">{speedUnit}</span>
		</div>
	</header>

	<div class="dev-grid">
		<article class="panel highlight">
			<h3>Local glance</h3>
			<dl class="kv">
				<div><dt>driver</dt><dd>{localStanding?.name || player?.participantPlayerInfo?.playerName || '—'}</dd></div>
				<div><dt>carName</dt><dd>{localStanding?.carName || player?.participantPlayerInfo?.carName || '—'}</dd></div>
				<div><dt>localSlot</dt><dd>{snapshot.localSlot ?? '—'}</dd></div>
				<div><dt>place</dt><dd>{localStanding?.place || localCar?.place || '—'}</dd></div>
				<div><dt>lap</dt><dd>{localStanding?.lap || localCar?.lap || '—'}</dd></div>
				<div><dt>speed ({speedUnit})</dt><dd>{speedShown ?? '—'}</dd></div>
				<div><dt>health</dt><dd>{localStanding?.health ?? localCar?.health ?? '—'}</dd></div>
				<div><dt>state</dt><dd>{localCar?.state ?? '—'}</dd></div>
				<div><dt>reason</dt><dd>{localCar?.reason || '—'}</dd></div>
				<div><dt>recovery alerts</dt><dd>{alerts} urgent · {cautionCount} caution</dd></div>
				<div><dt>sessionRacing</dt><dd>{snapshot.sessionRacing ? 'true' : 'false'}</dd></div>
				<div><dt>raceEpoch</dt><dd>{snapshot.raceEpoch ?? '—'}</dd></div>
				<div><dt>mode</dt><dd>{snapshot.mode}</dd></div>
				<div><dt>medics</dt><dd>{(snapshot.medics ?? []).join(', ') || '—'}</dd></div>
			</dl>
		</article>

		<article class="panel">
			<h3>Race / session</h3>
			{#if raceRows.length}
				<dl class="kv">
					{#each raceRows as [label, value] (label)}
						<div><dt>{label}</dt><dd>{value}</dd></div>
					{/each}
				</dl>
			{:else}
				<p class="empty">No race object yet.</p>
			{/if}
			{#if race}
				<details class="raw">
					<summary>race JSON keys</summary>
					<dl class="kv dense">
						{#each entries(race) as [k, v] (k)}
							<div><dt>{k}</dt><dd>{v}</dd></div>
						{/each}
					</dl>
				</details>
			{/if}
		</article>

		<article class="panel">
			<h3>participantPlayerLeaderboard</h3>
			{#if player}
				<dl class="kv dense">
					{#each entries(player.participantPlayerLeaderboard) as [k, v] (k)}
						<div><dt>{k}</dt><dd>{v}</dd></div>
					{/each}
				</dl>
			{:else}
				<p class="empty">No player telemetry.</p>
			{/if}
		</article>

		<article class="panel">
			<h3>participantPlayerTiming</h3>
			{#if player}
				{@const t = player.participantPlayerTiming}
				<dl class="kv dense">
					<div><dt>lapTimeCurrent</dt><dd>{clock(t.lapTimeCurrent)} <small>({t.lapTimeCurrent})</small></dd></div>
					<div><dt>lapTimePenaltyCurrent</dt><dd>{clock(t.lapTimePenaltyCurrent)} <small>({t.lapTimePenaltyCurrent})</small></dd></div>
					<div><dt>lapTimeLast</dt><dd>{clock(t.lapTimeLast)} <small>({t.lapTimeLast})</small></dd></div>
					<div><dt>lapTimeBest</dt><dd>{clock(t.lapTimeBest)} <small>({t.lapTimeBest})</small></dd></div>
					<div><dt>lapBest</dt><dd>{t.lapBest}</dd></div>
					<div><dt>deltaAhead</dt><dd>{t.deltaAhead}</dd></div>
					<div><dt>deltaBehind</dt><dd>{t.deltaBehind}</dd></div>
					<div><dt>lapProgress</dt><dd>{num(t.lapProgress, 4)}</dd></div>
				</dl>
			{:else}
				<p class="empty">No player telemetry.</p>
			{/if}
		</article>

		<article class="panel">
			<h3>participantPlayerTimingSectors</h3>
			{#if player}
				{@const s = player.participantPlayerTimingSectors}
				<dl class="kv dense">
					<div><dt>sectorTimeCurrentLap1</dt><dd>{clock(s.sectorTimeCurrentLap1)} <small>({s.sectorTimeCurrentLap1})</small></dd></div>
					<div><dt>sectorTimeCurrentLap2</dt><dd>{clock(s.sectorTimeCurrentLap2)} <small>({s.sectorTimeCurrentLap2})</small></dd></div>
					<div><dt>sectorTimeLastLap1</dt><dd>{clock(s.sectorTimeLastLap1)} <small>({s.sectorTimeLastLap1})</small></dd></div>
					<div><dt>sectorTimeLastLap2</dt><dd>{clock(s.sectorTimeLastLap2)} <small>({s.sectorTimeLastLap2})</small></dd></div>
					<div><dt>sectorTimeBestLap1</dt><dd>{clock(s.sectorTimeBestLap1)} <small>({s.sectorTimeBestLap1})</small></dd></div>
					<div><dt>sectorTimeBestLap2</dt><dd>{clock(s.sectorTimeBestLap2)} <small>({s.sectorTimeBestLap2})</small></dd></div>
					<div><dt>sectorTimeBest1</dt><dd>{clock(s.sectorTimeBest1)} <small>({s.sectorTimeBest1})</small></dd></div>
					<div><dt>sectorTimeBest2</dt><dd>{clock(s.sectorTimeBest2)} <small>({s.sectorTimeBest2})</small></dd></div>
					<div><dt>sectorTimeBest3</dt><dd>{clock(s.sectorTimeBest3)} <small>({s.sectorTimeBest3})</small></dd></div>
				</dl>
			{:else}
				<p class="empty">No player telemetry.</p>
			{/if}
		</article>

		<article class="panel">
			<h3>participantPlayerInfo</h3>
			{#if player}
				<dl class="kv dense">
					{#each entries(player.participantPlayerInfo) as [k, v] (k)}
						<div><dt>{k}</dt><dd>{v}</dd></div>
					{/each}
				</dl>
			{:else}
				<p class="empty">No player telemetry.</p>
			{/if}
		</article>

		<article class="panel">
			<h3>participantPlayerDamage</h3>
			{#if player}
				<dl class="kv dense">
					<div>
						<dt>damageStates</dt>
						<dd>{(player.participantPlayerDamage?.damageStates ?? []).join(', ') || '—'}</dd>
					</div>
					<div>
						<dt>parts</dt>
						<dd>{(player.participantPlayerDamage?.parts ?? []).join(', ') || '—'}</dd>
					</div>
				</dl>
			{:else}
				<p class="empty">No player telemetry.</p>
			{/if}
		</article>

		<article class="panel">
			<h3>carPlayer.driveline</h3>
			<dl class="kv dense">
				{#each entries(driveline) as [k, v] (k)}
					<div><dt>{k}</dt><dd>{v}</dd></div>
				{:else}
					<div><dt>—</dt><dd>empty</dd></div>
				{/each}
			</dl>
		</article>

		<article class="panel">
			<h3>carPlayer.engine</h3>
			<dl class="kv dense">
				{#each entries(engine) as [k, v] (k)}
					<div><dt>{k}</dt><dd>{v}</dd></div>
				{:else}
					<div><dt>—</dt><dd>empty</dd></div>
				{/each}
			</dl>
		</article>

		<article class="panel">
			<h3>carPlayer.input</h3>
			<dl class="kv dense">
				{#each entries(input) as [k, v] (k)}
					<div><dt>{k}</dt><dd>{v}</dd></div>
				{:else}
					<div><dt>—</dt><dd>empty</dd></div>
				{/each}
			</dl>
		</article>

		<article class="panel">
			<h3>carPlayer.assists</h3>
			<dl class="kv dense">
				{#each entries(assists) as [k, v] (k)}
					<div><dt>{k}</dt><dd>{v}</dd></div>
				{:else}
					<div><dt>—</dt><dd>empty</dd></div>
				{/each}
			</dl>
		</article>

		<article class="panel">
			<h3>carPlayer.chassis</h3>
			<dl class="kv dense">
				{#each entries(chassis) as [k, v] (k)}
					<div><dt>{k}</dt><dd>{v}</dd></div>
				{:else}
					<div><dt>—</dt><dd>empty</dd></div>
				{/each}
			</dl>
		</article>

		<article class="panel">
			<h3>carPlayer.orientation</h3>
			<dl class="kv dense">
				{#each entries(orientation) as [k, v] (k)}
					<div><dt>{k}</dt><dd>{v}</dd></div>
				{:else}
					<div><dt>—</dt><dd>empty</dd></div>
				{/each}
			</dl>
		</article>

		<article class="panel">
			<h3>carPlayer.velocity</h3>
			<dl class="kv dense">
				{#each entries(velocity) as [k, v] (k)}
					<div><dt>{k}</dt><dd>{v}</dd></div>
				{:else}
					<div><dt>—</dt><dd>empty</dd></div>
				{/each}
			</dl>
		</article>

		<article class="panel wide">
			<h3>carPlayer.tires</h3>
			{#if tires.length}
				<div class="table-wrap">
					<table>
						<thead>
							<tr>
								<th>Corner</th>
								<th>rps</th>
								<th>camber</th>
								<th>slipRatio</th>
								<th>slipAngle</th>
								<th>loadV</th>
								<th>forceLat</th>
								<th>forceLong</th>
								<th>tempInner</th>
								<th>tempTread</th>
								<th>suspVel</th>
								<th>suspDisp</th>
								<th>surface</th>
							</tr>
						</thead>
						<tbody>
							{#each tires as tire, i (i)}
								<tr>
									<td>{tireLabels[i] ?? i}</td>
									<td>{num(tire.rps)}</td>
									<td>{num(tire.camber)}</td>
									<td>{num(tire.slipRatio)}</td>
									<td>{num(tire.slipAngle)}</td>
									<td>{num(tire.loadVertical)}</td>
									<td>{num(tire.forceLat)}</td>
									<td>{num(tire.forceLong)}</td>
									<td>{num(tire.temperatureInner, 1)}</td>
									<td>{num(tire.temperatureTread, 1)}</td>
									<td>{num(tire.suspensionVelocity)}</td>
									<td>{num(tire.suspensionDisplacement)}</td>
									<td>{tire.surfaceType ?? '—'}</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{:else}
				<p class="empty">No tire array.</p>
			{/if}
		</article>

		<article class="panel">
			<h3>player flags / inputExtended</h3>
			<dl class="kv dense">
				<div><dt>marshalFlagsPlayer</dt><dd>{player?.marshalFlagsPlayer ?? '—'}</dd></div>
				<div><dt>playerStatusFlags</dt><dd>{player?.playerStatusFlags ?? '—'}</dd></div>
				<div><dt>inputExtended.flags</dt><dd>{player?.inputExtended?.flags ?? '—'}</dd></div>
				<div><dt>inputExtended.ffbForce</dt><dd>{num(player?.inputExtended?.ffbForce)}</dd></div>
				<div><dt>participantVisibility</dt><dd>{snapshot.participantVisibility ?? '—'}</dd></div>
			</dl>
		</article>

		<article class="panel">
			<h3>localStanding (flat)</h3>
			{#if localStanding}
				<dl class="kv dense">
					{#each entries(localStanding) as [k, v] (k)}
						<div><dt>{k}</dt><dd>{v}</dd></div>
					{/each}
				</dl>
			{:else}
				<p class="empty">No local standing.</p>
			{/if}
		</article>

		<article class="panel">
			<h3>localCar (recovery map)</h3>
			{#if localCar}
				<dl class="kv dense">
					{#each entries(localCar) as [k, v] (k)}
						<div><dt>{k}</dt><dd>{v}</dd></div>
					{/each}
				</dl>
			{:else}
				<p class="empty">No local car on map feed.</p>
			{/if}
		</article>

		<article class="panel wide">
			<h3>Standings ({standings.length})</h3>
			<div class="table-wrap">
				<table>
					<thead>
						<tr>
							<th>place</th>
							<th>slot</th>
							<th>name</th>
							<th>carId</th>
							<th>lap</th>
							<th>health</th>
							<th>status</th>
							<th>gap</th>
							<th>best</th>
							<th>last</th>
							<th>current</th>
							<th>progress</th>
						</tr>
					</thead>
					<tbody>
						{#each standings as row (row.slot)}
							<tr class:is-local={row.slot === snapshot.localSlot}>
								<td>{row.place || '—'}</td>
								<td>{row.slot}</td>
								<td>{row.name || '—'}</td>
								<td>{row.carId || '—'}</td>
								<td>{row.lap}</td>
								<td>{row.health}</td>
								<td>{row.status}</td>
								<td>{row.gap != null ? (row.gap / 1000).toFixed(3) + 's' : '—'}</td>
								<td>{clock(row.best)}</td>
								<td>{clock(row.last)}</td>
								<td>{clock(row.current)}</td>
								<td>{row.progress != null ? Math.round(row.progress * 100) + '%' : '—'}</td>
							</tr>
						{:else}
							<tr><td colspan="12">No standings.</td></tr>
						{/each}
					</tbody>
				</table>
			</div>
		</article>
	</div>
</section>

<style>
	.dev-layout {
		display: grid;
		gap: 1rem;
		min-height: 0;
		padding: 0.25rem 0 1.5rem;
	}

	.dev-top {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 0.75rem 1.25rem;
		align-items: flex-end;
	}

	.dev-kicker {
		margin: 0;
		font-size: 0.7rem;
		font-weight: 700;
		letter-spacing: 0.12em;
		text-transform: uppercase;
		color: var(--color-warning-500, #e6a23c);
	}

	.dev-title {
		margin: 0.15rem 0 0;
		font-size: 1.35rem;
		font-weight: 700;
	}

	.dev-sub {
		margin: 0.35rem 0 0;
		max-width: 42rem;
		font-size: 0.9rem;
		color: var(--color-surface-700-300, #8a96a3);
	}

	.dev-meta {
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem;
	}

	.pill {
		display: inline-flex;
		padding: 0.2rem 0.5rem;
		border-radius: var(--radius-base, 0.375rem);
		font-size: 0.72rem;
		font-weight: 600;
		background: color-mix(in oklab, var(--color-warning-500, #e6a23c) 18%, transparent);
		color: var(--color-warning-700-300, #e6a23c);
	}

	.pill.muted {
		background: color-mix(in oklab, var(--color-surface-500, #666) 18%, transparent);
		color: var(--color-surface-700-300, #8a96a3);
	}

	.dev-grid {
		display: grid;
		gap: 0.75rem;
		grid-template-columns: repeat(auto-fit, minmax(17rem, 1fr));
	}

	.panel {
		min-width: 0;
		padding: 0.75rem 0.85rem;
		border-radius: var(--radius-container, 0.75rem);
		border: 1px solid color-mix(in oklab, var(--color-surface-500, #666) 35%, transparent);
		background: color-mix(in oklab, var(--color-surface-100-900, #161c22) 92%, transparent);
	}

	.panel.highlight {
		border-color: color-mix(in oklab, var(--color-warning-500, #e6a23c) 45%, transparent);
	}

	.panel.wide {
		grid-column: 1 / -1;
	}

	.panel h3 {
		margin: 0 0 0.55rem;
		font-size: 0.72rem;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--color-surface-700-300, #8a96a3);
		font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
	}

	.kv {
		margin: 0;
		display: grid;
		gap: 0.2rem;
	}

	.kv.dense {
		gap: 0.12rem;
	}

	.kv div {
		display: grid;
		grid-template-columns: minmax(7rem, 42%) 1fr;
		gap: 0.4rem;
		align-items: baseline;
		font-size: 0.8rem;
		font-variant-numeric: tabular-nums;
	}

	.kv dt {
		margin: 0;
		color: var(--color-surface-700-300, #8a96a3);
		font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
		font-size: 0.72rem;
		overflow-wrap: anywhere;
	}

	.kv dd {
		margin: 0;
		font-weight: 600;
		overflow-wrap: anywhere;
	}

	.empty {
		margin: 0;
		font-size: 0.85rem;
		color: var(--color-surface-700-300, #8a96a3);
	}

	.raw {
		margin-top: 0.65rem;
		font-size: 0.8rem;
	}

	.raw summary {
		cursor: pointer;
		font-weight: 600;
	}

	.table-wrap {
		overflow: auto;
		max-width: 100%;
	}

	table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.75rem;
		font-variant-numeric: tabular-nums;
	}

	th,
	td {
		padding: 0.3rem 0.4rem;
		text-align: left;
		border-bottom: 1px solid color-mix(in oklab, var(--color-surface-500, #666) 28%, transparent);
		white-space: nowrap;
	}

	th {
		font-size: 0.68rem;
		text-transform: uppercase;
		letter-spacing: 0.04em;
		color: var(--color-surface-700-300, #8a96a3);
	}

	tr.is-local td {
		background: color-mix(in oklab, var(--color-primary-500, #52c3ff) 12%, transparent);
	}

	.kv small {
		margin-left: 0.25rem;
		font-weight: 500;
		color: var(--color-surface-700-300, #8a96a3);
	}
</style>
