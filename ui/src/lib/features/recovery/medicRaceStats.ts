/**
 * Race-scoped medic recovery stats + soft-rescue touch tracking.
 * Soft rescue: linger near stuck car (dwell + close approach), then Cleared within window.
 * Tightened after false Rescue credits on brief flybys (was 12 m / 12 s / 0.5 s).
 */
import type { RecoveryCar, TelemetrySnapshot } from './telemetry';

/** Outer presence radius — dwell accumulates only inside this. */
export const MEDIC_TOUCH_RADIUS_M = 8;
/** Must have been this close at least once during the current presence streak. */
export const MEDIC_CLOSE_APPROACH_M = 5;
/** Clear must land within this many seconds of the last qualifying touch. */
export const MEDIC_RESCUE_WINDOW_S = 6;
/** Continuous time inside outer radius before a touch can qualify (kills flybys). */
export const MEDIC_TOUCH_DWELL_S = 2;

export type MedicIncidentOutcome =
	| 'Active'
	| 'Cleared'
	| 'Session ended'
	| 'Unrecoverable'
	| 'False alarm';

export type MedicIncidentRecord = {
	id: string;
	raceEpoch?: number;
	driver: string;
	slot: number;
	started: string;
	ended?: string;
	state: 'caution' | 'alert';
	score?: number;
	factors?: RecoveryCar['scoreFactors'];
	reason: string;
	outcome: MedicIncidentOutcome;
	isBot?: boolean;
	/** performance.now() of last qualifying medic touch. */
	lastTouchAt?: number;
	touchMedicSlots?: number[];
	rescued?: boolean;
	localTouched?: boolean;
};

export type MedicRescuedRow = {
	driver: string;
	reason: string;
	durationSec: number;
	title: string;
};

export type MedicReasonChip = {
	label: string;
	count: number;
};

export type MedicPerMedicRow = {
	slot: number;
	name: string;
	rescues: number;
};

export type MedicRaceStats = {
	raceEpoch?: number;
	accidents: number;
	checks: number;
	recovered: number;
	unrecoverable: number;
	rescues: number;
	yours: number;
	peakQueue: number;
	longestStuckSec: number;
	longestStuckDriver?: string;
	reasonMix: MedicReasonChip[];
	rescuedList: MedicRescuedRow[];
	/** Cheap per-medic rescue counts (optional on card). */
	perMedic?: MedicPerMedicRow[];
};

type DwellKey = string; // `${incidentId}:${medicSlot}`

type TrackerState = {
	history: MedicIncidentRecord[];
	peakQueue: number;
	raceEpoch?: number;
	/** Continuous in-outer-radius dwell (ms) per incident+medic. */
	dwellMs: Map<DwellKey, number>;
	/** Closest approach (m) during the current presence streak. */
	closestM: Map<DwellKey, number>;
	/** Last tick timestamp for dwell accumulation. */
	lastTickAt?: number;
	/** Medic names by slot for freeze. */
	medicNames: Map<number, string>;
};

function clearPresence(state: TrackerState, key: DwellKey) {
	state.dwellMs.delete(key);
	state.closestM.delete(key);
}

function clearIncidentPresence(state: TrackerState, incidentId: string) {
	for (const key of [...state.dwellMs.keys()]) {
		if (key.startsWith(`${incidentId}:`)) clearPresence(state, key);
	}
}

function dwellKey(incidentId: string, medicSlot: number): DwellKey {
	return `${incidentId}:${medicSlot}`;
}

function poseFresh(updated: string | undefined, nowMs: number): boolean {
	if (!updated) return false;
	const t = Date.parse(updated);
	if (!Number.isFinite(t)) return false;
	return nowMs - t <= 2000;
}

function hypot2(ax: number, az: number, bx: number, bz: number): number {
	const dx = ax - bx;
	const dz = az - bz;
	return Math.sqrt(dx * dx + dz * dz);
}

/** Same title buckets as Incident.svelte. */
export function incidentTitle(reason: string, checking = false): string {
	if (checking) return 'Moving again · confirming';
	if (/overturn|rollover|upside/i.test(reason)) return 'On its roof';
	if (/damage|deceleration/i.test(reason)) return 'Crashed and stopped';
	if (/orientation|sideways|tilt/i.test(reason)) return 'Possibly stuck on its side';
	return 'Not moving';
}

export function durationSec(started: string, ended?: string, nowMs = Date.now()): number {
	const a = Date.parse(started);
	const b = ended ? Date.parse(ended) : nowMs;
	if (!Number.isFinite(a) || !Number.isFinite(b)) return 0;
	return Math.max(0, Math.floor((b - a) / 1000));
}

function emptyStats(raceEpoch?: number): MedicRaceStats {
	return {
		raceEpoch,
		accidents: 0,
		checks: 0,
		recovered: 0,
		unrecoverable: 0,
		rescues: 0,
		yours: 0,
		peakQueue: 0,
		longestStuckSec: 0,
		reasonMix: [],
		rescuedList: [],
		perMedic: [],
	};
}

export function packHasMedicCard(stats: MedicRaceStats | null | undefined): boolean {
	if (!stats) return false;
	return (
		stats.accidents > 0 ||
		stats.checks > 0 ||
		stats.recovered > 0 ||
		stats.unrecoverable > 0 ||
		stats.rescues > 0 ||
		stats.rescuedList.length > 0
	);
}

/** Build frozen medic card stats from race-scoped history + peak queue. */
export function freezeMedicRaceStats(
	history: readonly MedicIncidentRecord[],
	opts: {
		raceEpoch?: number;
		peakQueue: number;
		hideBots: boolean;
		medicNames?: ReadonlyMap<number, string>;
		nowMs?: number;
	},
): MedicRaceStats {
	const nowMs = opts.nowMs ?? Date.now();
	const epoch = opts.raceEpoch;
	const rows = history.filter((e) => {
		if (opts.hideBots && e.isBot) return false;
		if (epoch != null && e.raceEpoch != null && e.raceEpoch !== epoch) return false;
		return true;
	});
	const stats = emptyStats(epoch);
	stats.peakQueue = opts.peakQueue;
	const reasonCounts = new Map<string, number>();
	const perMedic = new Map<number, number>();

	for (const e of rows) {
		if (e.state === 'alert') stats.accidents++;
		else stats.checks++;
		if (e.outcome === 'Cleared') stats.recovered++;
		if (e.outcome === 'Unrecoverable') stats.unrecoverable++;
		if (e.rescued && e.outcome === 'Cleared') {
			stats.rescues++;
			if (e.localTouched) stats.yours++;
			const dur = durationSec(e.started, e.ended, nowMs);
			stats.rescuedList.push({
				driver: e.driver,
				reason: e.reason,
				durationSec: dur,
				title: incidentTitle(e.reason),
			});
			for (const slot of e.touchMedicSlots ?? []) {
				perMedic.set(slot, (perMedic.get(slot) ?? 0) + 1);
			}
		}
		const title = incidentTitle(e.reason);
		reasonCounts.set(title, (reasonCounts.get(title) ?? 0) + 1);
		if (e.outcome !== 'Active') {
			const dur = durationSec(e.started, e.ended, nowMs);
			if (dur > stats.longestStuckSec) {
				stats.longestStuckSec = dur;
				stats.longestStuckDriver = e.driver;
			}
		} else {
			const dur = durationSec(e.started, undefined, nowMs);
			if (dur > stats.longestStuckSec) {
				stats.longestStuckSec = dur;
				stats.longestStuckDriver = e.driver;
			}
		}
	}

	stats.reasonMix = [...reasonCounts.entries()]
		.map(([label, count]) => ({ label, count }))
		.sort((a, b) => b.count - a.count || a.label.localeCompare(b.label));
	stats.rescuedList.sort(
		(a, b) => b.durationSec - a.durationSec || a.driver.localeCompare(b.driver),
	);
	stats.rescuedList = stats.rescuedList.slice(0, 8);
	stats.perMedic = [...perMedic.entries()]
		.map(([slot, rescues]) => ({
			slot,
			name: opts.medicNames?.get(slot) || `Car ${slot + 1}`,
			rescues,
		}))
		.sort((a, b) => b.rescues - a.rescues || a.name.localeCompare(b.name));
	return stats;
}

export type MedicRaceTracker = {
	history: () => MedicIncidentRecord[];
	peakQueue: () => number;
	/** Feed tick: incidents, soft touches, peak queue. */
	tick: (
		snapshot: TelemetrySnapshot,
		medicSlots: ReadonlySet<number>,
		dismissed: ReadonlySet<string>,
		opts: { paused: boolean; sessionChanged: boolean; now?: number },
	) => void;
	markUnrecoverable: (id: string) => void;
	undoUnrecoverable: (id: string) => void;
	markFalseAlarm: (id: string) => void;
	freeze: (hideBots: boolean) => MedicRaceStats;
	reset: () => void;
};

export function createMedicRaceTracker(): MedicRaceTracker {
	const state: TrackerState = {
		history: [],
		peakQueue: 0,
		dwellMs: new Map(),
		closestM: new Map(),
		medicNames: new Map(),
	};

	function endActive(sessionChanged: boolean, nowIso: string) {
		for (const entry of state.history) {
			if (entry.outcome !== 'Active') continue;
			if (sessionChanged) {
				entry.outcome = 'Session ended';
				entry.ended = nowIso;
			}
		}
	}

	function upsertIncident(car: RecoveryCar, raceEpoch: number | undefined, nowIso: string) {
		const id = car.incidentId;
		if (!id || (car.state !== 'caution' && car.state !== 'alert')) return;
		const existing = state.history.find((e) => e.id === id);
		if (
			existing?.state === 'alert' ||
			existing?.state === car.state ||
			existing?.outcome === 'False alarm'
		) {
			if (existing && existing.outcome === 'Active') {
				existing.state = car.state;
				existing.score = car.score;
				existing.factors = car.scoreFactors;
				existing.reason = car.reason;
				existing.isBot = car.isBot;
			}
			return;
		}
		const entry: MedicIncidentRecord = {
			id,
			raceEpoch,
			driver: car.name || `Car ${car.slot + 1}`,
			slot: car.slot,
			started: car.incidentSince ?? car.updated ?? nowIso,
			state: car.state,
			score: car.score,
			factors: car.scoreFactors,
			reason: car.reason,
			outcome: existing?.outcome ?? 'Active',
			isBot: car.isBot,
			lastTouchAt: existing?.lastTouchAt,
			touchMedicSlots: existing?.touchMedicSlots ? [...existing.touchMedicSlots] : undefined,
			rescued: existing?.rescued,
			localTouched: existing?.localTouched,
		};
		if (existing) Object.assign(existing, entry);
		else state.history = [entry, ...state.history].slice(0, 100);
	}

	function clearIncident(
		entry: MedicIncidentRecord,
		outcome: MedicIncidentOutcome,
		nowIso: string,
		nowPerf: number,
		localSlot: number | undefined,
	) {
		if (entry.outcome !== 'Active') return;
		entry.outcome = outcome;
		entry.ended = nowIso;
		if (outcome === 'Cleared') {
			const touched =
				entry.lastTouchAt != null &&
				nowPerf - entry.lastTouchAt <= MEDIC_RESCUE_WINDOW_S * 1000;
			if (touched) {
				entry.rescued = true;
				entry.localTouched =
					localSlot != null && (entry.touchMedicSlots ?? []).includes(localSlot);
			}
		}
		clearIncidentPresence(state, entry.id);
	}

	return {
		history: () => state.history,
		peakQueue: () => state.peakQueue,
		reset() {
			state.history = [];
			state.peakQueue = 0;
			state.raceEpoch = undefined;
			state.dwellMs.clear();
			state.closestM.clear();
			state.lastTickAt = undefined;
			state.medicNames.clear();
		},
		markUnrecoverable(id) {
			const entry = state.history.find((e) => e.id === id);
			if (!entry) return;
			entry.outcome = 'Unrecoverable';
			entry.ended = entry.ended ?? new Date().toISOString();
			entry.rescued = false;
		},
		undoUnrecoverable(id) {
			const entry = state.history.find((e) => e.id === id);
			if (!entry) return;
			entry.outcome = 'Active';
			entry.ended = undefined;
		},
		markFalseAlarm(id) {
			const entry = state.history.find((e) => e.id === id);
			if (!entry) return;
			entry.outcome = 'False alarm';
			entry.ended = entry.ended ?? new Date().toISOString();
			entry.rescued = false;
		},
		freeze(hideBots) {
			return freezeMedicRaceStats(state.history, {
				raceEpoch: state.raceEpoch,
				peakQueue: state.peakQueue,
				hideBots,
				medicNames: state.medicNames,
			});
		},
		tick(snapshot, medicSlots, dismissed, opts) {
			const nowPerf = opts.now ?? performance.now();
			const nowWall = Date.now();
			const nowIso = new Date(nowWall).toISOString();
			const epoch = snapshot.raceEpoch;
			const localSlot = snapshot.localSlot;
			const hideBots = !!snapshot.settings?.hideBots;
			const sessionChanged = opts.sessionChanged;

			if (sessionChanged) {
				endActive(true, nowIso);
				state.peakQueue = 0;
				state.dwellMs.clear();
				state.closestM.clear();
				state.lastTickAt = undefined;
			}
			state.raceEpoch = epoch;

			const cars = snapshot.cars ?? [];
			const bySlot = new Map(cars.map((c) => [c.slot, c]));
			for (const slot of medicSlots) {
				const car = bySlot.get(slot);
				if (car?.name) state.medicNames.set(slot, car.name);
			}

			const activeIds = new Set<string>();
			let queueCount = 0;

			for (const car of cars) {
				const id = car.incidentId;
				if (!id || (car.state !== 'caution' && car.state !== 'alert')) continue;
				if (localSlot != null && car.slot === localSlot) continue;
				if (hideBots && car.isBot) continue;
				if (dismissed.has(id)) continue;
				activeIds.add(id);
				queueCount++;
				upsertIncident(car, epoch, nowIso);
			}
			if (queueCount > state.peakQueue) state.peakQueue = queueCount;

			// Cleared: was Active in history, no longer in active set (and not dismissed this tick).
			for (const entry of state.history) {
				if (entry.outcome !== 'Active') continue;
				if (epoch != null && entry.raceEpoch != null && entry.raceEpoch !== epoch) continue;
				if (activeIds.has(entry.id)) continue;
				if (dismissed.has(entry.id)) {
					clearIncident(entry, 'Unrecoverable', nowIso, nowPerf, localSlot);
					continue;
				}
				clearIncident(entry, 'Cleared', nowIso, nowPerf, localSlot);
			}

			const dt =
				state.lastTickAt != null ? Math.max(0, Math.min(500, nowPerf - state.lastTickAt)) : 0;
			state.lastTickAt = nowPerf;

			if (opts.paused || !snapshot.sessionRacing) {
				// Don't accumulate touches while paused / not racing.
				return;
			}

			for (const entry of state.history) {
				if (entry.outcome !== 'Active') continue;
				if (!activeIds.has(entry.id)) continue;
				const victim = bySlot.get(entry.slot);
				if (!victim || !Number.isFinite(victim.x) || !Number.isFinite(victim.z)) continue;
				if (!poseFresh(victim.updated, nowWall)) continue;

				for (const medicSlot of medicSlots) {
					if (medicSlot === entry.slot) continue;
					const medic = bySlot.get(medicSlot);
					const key = dwellKey(entry.id, medicSlot);
					if (
						!medic ||
						!Number.isFinite(medic.x) ||
						!Number.isFinite(medic.z) ||
						!poseFresh(medic.updated, nowWall)
					) {
						clearPresence(state, key);
						continue;
					}
					const dist = hypot2(medic.x, medic.z, victim.x, victim.z);
					if (dist > MEDIC_TOUCH_RADIUS_M) {
						// Left the scene — reset streak so a later flyby can't piggyback.
						clearPresence(state, key);
						continue;
					}
					const nextDwell = (state.dwellMs.get(key) ?? 0) + dt;
					state.dwellMs.set(key, nextDwell);
					const closest = Math.min(state.closestM.get(key) ?? dist, dist);
					state.closestM.set(key, closest);
					// Qualifying touch: linger + actually close (not a 7–8 m drive-by).
					if (nextDwell < MEDIC_TOUCH_DWELL_S * 1000) continue;
					if (closest > MEDIC_CLOSE_APPROACH_M) continue;
					entry.lastTouchAt = nowPerf;
					const slots = new Set(entry.touchMedicSlots ?? []);
					slots.add(medicSlot);
					entry.touchMedicSlots = [...slots];
				}
			}
		},
	};
}
