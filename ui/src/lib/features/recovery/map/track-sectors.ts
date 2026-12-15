/**
 * Sector / finish marks on a driven closedLap (lapTrace) — old stable method.
 * Ribbons are for road paint only; never used for sector placement here.
 * Pino only sends sectorFract / lapProgress (0..1); we invent world poses.
 */

export type SectorPoint = { x: number; y?: number; z: number };

export type SectorIdentity = {
	trackId: string;
	index: number;
	startFrac: number;
	endFrac: number;
};

export type SectorPath = {
	points: SectorPoint[];
	distances: number[];
	length: number;
	/** Visual tick span (world m); closedLap uses a modest fixed width. */
	width: number;
	closed: boolean;
	/** Unused for closedLap paint (frac 0 = start of driven lap ≈ finish). */
	originOffset: number;
};

/** True finish or race-start pose + travel heading (radians, atan2(dx, dz)). */
export type FinishAnchor = {
	x: number;
	z: number;
	heading?: number;
};

export type SectorMark = {
	trackId: string;
	/** Sector that starts at this boundary (finish → 0). */
	sectorIndex: number;
	frac: number;
	/** finish = lap-count line; start = race grid; sector = Pino split. */
	kind: 'finish' | 'start' | 'sector';
	x: number;
	z: number;
	heading: number;
	halfWidth: number;
	label: string;
	color: string;
};

export type RaceSectorFracs = {
	sectorCount?: number;
	sectorFract1?: number;
	sectorFract2?: number;
};

/** Modest tick half-width (world m) — short mark, not dual-arm asphalt span. */
export const CLOSED_LAP_TICK_HALF = 6.5;

/** Merge RACE START into FINISH when grid sits on/near the timing line. */
export const START_FINISH_MERGE_M = 30;

/** Finish 0/1 + sorted unique Pino fracs in (0,1). */
export function boundaryFracsFromRace(race?: RaceSectorFracs | null): number[] {
	if (!race) return [0];
	const count = race.sectorCount ?? 0;
	const splits: number[] = [];
	const take = (value: number | undefined, minSectors: number) => {
		if (count < minSectors || value == null || !Number.isFinite(value)) return;
		if (value > 0 && value < 1) splits.push(value);
	};
	take(race.sectorFract1, 2);
	take(race.sectorFract2, 3);
	const uniq = [...new Set(splits)].sort((a, b) => a - b);
	return [0, ...uniq];
}

/** Sector ranges from finish + fracts → contiguous (startFrac, endFrac] covering 0..1. */
export function buildSectorIdentities(
	trackId: string,
	race?: RaceSectorFracs | null,
): SectorIdentity[] {
	if (!trackId) return [];
	const bounds = boundaryFracsFromRace(race);
	const edges = [...new Set([...bounds, 1])].sort((a, b) => a - b);
	if (edges[0] !== 0) edges.unshift(0);
	const ids: SectorIdentity[] = [];
	for (let i = 0; i < edges.length - 1; i++) {
		ids.push({ trackId, index: i, startFrac: edges[i], endFrac: edges[i + 1] });
	}
	return ids.length ? ids : [{ trackId, index: 0, startFrac: 0, endFrac: 1 }];
}

function dedupeJoins(points: SectorPoint[]): SectorPoint[] {
	if (points.length < 2) return points;
	const out: SectorPoint[] = [points[0]];
	for (let i = 1; i < points.length; i++) {
		const prev = out[out.length - 1];
		if (Math.hypot(points[i].x - prev.x, points[i].z - prev.z) > 0.35) out.push(points[i]);
	}
	return out.length >= 2 ? out : points;
}

/** Build closedLap path from a driven lapTrace polyline. */
export function pathFromPoints(
	points: SectorPoint[],
	width = CLOSED_LAP_TICK_HALF * 2,
	closed = true,
	originOffset = 0,
): SectorPath | null {
	const clean = dedupeJoins(points);
	if (clean.length < 2) return null;
	const distances = [0];
	for (let i = 1; i < clean.length; i++) {
		distances.push(
			distances[i - 1] +
				Math.hypot(clean[i].x - clean[i - 1].x, clean[i].z - clean[i - 1].z),
		);
	}
	let length = distances[distances.length - 1] ?? 0;
	if (closed && clean.length > 2) {
		length += Math.hypot(
			clean[0].x - clean[clean.length - 1].x,
			clean[0].z - clean[clean.length - 1].z,
		);
	}
	if (!(length > 1)) return null;
	return {
		points: clean,
		distances,
		length,
		width: Math.max(1, width || CLOSED_LAP_TICK_HALF * 2),
		closed,
		originOffset: Number.isFinite(originOffset) ? originOffset : 0,
	};
}

/** Travel heading atan2(dx, dz) along the driven lap. */
export function trackHeading(points: SectorPoint[], index: number): number {
	const a = points[Math.max(0, index - 1)];
	const b = points[Math.min(points.length - 1, index + 1)];
	return Math.atan2(b.x - a.x, b.z - a.z);
}

/**
 * Old stable placement: target = length * frac from start of closedLap
 * (trace starts just after previous finish → frac 0 ≈ finish line going forward).
 */
export function markersAlongLap(
	path: SectorPath,
	fracs: number[],
): { x: number; z: number; heading: number; halfWidth: number }[] {
	if (!path.points.length || !(path.length > 0) || !fracs.length) return [];
	const halfWidth = Math.min(CLOSED_LAP_TICK_HALF, path.width * 0.5);
	return fracs.map((frac) => {
		const f = Math.min(1, Math.max(0, frac));
		const target = path.length * f;
		let i = path.distances.findIndex((d) => d >= target);
		if (i < 0) i = path.distances.length - 1;
		const p = path.points[i] || path.points[path.points.length - 1];
		return {
			x: p.x,
			z: p.z,
			heading: trackHeading(path.points, i),
			halfWidth,
		};
	});
}

export function startFinishClose(
	a?: FinishAnchor | null,
	b?: FinishAnchor | null,
	maxDist = START_FINISH_MERGE_M,
): boolean {
	if (!a || !b) return false;
	if (!Number.isFinite(a.x) || !Number.isFinite(a.z) || !Number.isFinite(b.x) || !Number.isFinite(b.z))
		return false;
	return Math.hypot(a.x - b.x, a.z - b.z) <= maxDist;
}

/**
 * Boundary marks on closedLap.
 * path may be null for RACE START-only (before first closed lap).
 * Finish + race-start world poses; merge to START/FINISH when within ~30m.
 */
export function buildSectorMarks(
	trackId: string,
	path: SectorPath | null,
	race?: RaceSectorFracs | null,
	finish?: FinishAnchor | null,
	raceStart?: FinishAnchor | null,
): SectorMark[] {
	if (!trackId) return [];
	const identities = path ? buildSectorIdentities(trackId, race) : [];
	const bounds = path ? boundaryFracsFromRace(race) : [0];
	const marks: SectorMark[] = [];
	const half = CLOSED_LAP_TICK_HALF;
	const merge = startFinishClose(raceStart, finish);

	if (merge && finish && Number.isFinite(finish.x) && Number.isFinite(finish.z)) {
		marks.push({
			trackId,
			sectorIndex: 0,
			frac: 0,
			kind: 'finish',
			x: finish.x,
			z: finish.z,
			heading: Number.isFinite(finish.heading)
				? (finish.heading as number)
				: path
					? trackHeading(path.points, path.points.length - 1)
					: 0,
			halfWidth: half,
			label: 'START / FINISH',
			color: '#ff6268',
		});
	} else {
		if (raceStart && Number.isFinite(raceStart.x) && Number.isFinite(raceStart.z)) {
			marks.push({
				trackId,
				sectorIndex: -1,
				frac: -1,
				kind: 'start',
				x: raceStart.x,
				z: raceStart.z,
				heading: Number.isFinite(raceStart.heading) ? (raceStart.heading as number) : 0,
				halfWidth: half,
				label: 'RACE START',
				color: '#5ec8ff',
			});
		}
		if (finish && Number.isFinite(finish.x) && Number.isFinite(finish.z)) {
			marks.push({
				trackId,
				sectorIndex: 0,
				frac: 0,
				kind: 'finish',
				x: finish.x,
				z: finish.z,
				heading: Number.isFinite(finish.heading)
					? (finish.heading as number)
					: path
						? trackHeading(path.points, path.points.length - 1)
						: 0,
				halfWidth: half,
				label: 'FINISH',
				color: '#ff6268',
			});
		} else if (path && path.points.length) {
			const placed = markersAlongLap(path, [0])[0];
			if (placed) {
				marks.push({
					trackId,
					sectorIndex: 0,
					frac: 0,
					kind: 'finish',
					...placed,
					label: 'FINISH',
					color: '#ff6268',
				});
			}
		}
	}

	if (!path) return marks;

	const sectorFracs = bounds.filter((f) => f > 0 && f < 1);
	const placed = markersAlongLap(path, sectorFracs);
	for (let i = 0; i < placed.length; i++) {
		const frac = sectorFracs[i];
		marks.push({
			trackId,
			sectorIndex: Math.min(i + 1, Math.max(0, identities.length - 1)),
			frac,
			kind: 'sector',
			...placed[i],
			label: `SECTOR ${i + 1}`,
			color: '#9ca6ad',
		});
	}
	return marks;
}
