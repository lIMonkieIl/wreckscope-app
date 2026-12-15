/**
 * Durable sector identity + placement on published ribbon (or lapTrace fallback).
 * P0: joined full-loop path; frac 0 anchored to true finish; path oriented with race.
 * First paint: shared style. Later: per-sector colour/confidence can key off index.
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
	/** Full asphalt-strip width (world); half used for tick length. */
	width: number;
	closed: boolean;
	/** Arc-length of race finish along this path (frac 0). */
	originOffset: number;
};

/** True start/finish pose + travel heading (radians, atan2(dx, dz) in world XZ). */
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

type RibbonIn = { points: SectorPoint[]; closed?: boolean; width: number };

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

function polylineLength(points: SectorPoint[]): number {
	let s = 0;
	for (let i = 1; i < points.length; i++) {
		s += Math.hypot(points[i].x - points[i - 1].x, points[i].z - points[i - 1].z);
	}
	return s;
}

function reversePoints(points: SectorPoint[]): SectorPoint[] {
	return points.slice().reverse();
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

/** Full asphalt-strip width floor (world m) — ticks must span the painted road. */
export const ASPHALT_STRIP_MIN = 10;

export function asphaltStripWidth(ribbons: RibbonIn[] | null | undefined): number {
	let w = ASPHALT_STRIP_MIN;
	for (const r of ribbons || []) {
		if (Number.isFinite(r.width) && r.width > w) w = r.width;
	}
	return w;
}

export function pathFromPoints(
	points: SectorPoint[],
	width: number,
	closed: boolean,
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
	const offset =
		Number.isFinite(originOffset) && length > 0
			? ((originOffset % length) + length) % length
			: 0;
	return {
		points: clean,
		distances,
		length,
		width: Math.max(ASPHALT_STRIP_MIN, width || ASPHALT_STRIP_MIN),
		closed,
		originOffset: offset,
	};
}

/** True when ribbon set looks like dual-strip / multi-fragment (not lock-worthy). */
export function ribbonsLookFragmented(ribbons: RibbonIn[]): boolean {
	const parts = (ribbons || []).filter((r) => r.points && r.points.length >= 2);
	if (parts.length >= 3) return true;
	if (parts.length < 2) return false;
	const a = parts[0].points;
	const b = parts[1].points;
	const a0 = a[0];
	const a1 = a[a.length - 1];
	const b0 = b[0];
	const b1 = b[b.length - 1];
	const gap = Math.min(
		Math.hypot(a1.x - b0.x, a1.z - b0.z),
		Math.hypot(a1.x - b1.x, a1.z - b1.z),
		Math.hypot(a0.x - b1.x, a0.z - b1.z),
		Math.hypot(a0.x - b0.x, a0.z - b0.z),
	);
	return gap > 55;
}

/**
 * Lock only on a solid loop (or near-closed). Reject short/open fragments.
 */
export function pathIsSolidForLock(path: SectorPath | null | undefined): boolean {
	if (!path || path.length < 150 || path.points.length < 16) return false;
	if (path.closed) return true;
	const a = path.points[0];
	const b = path.points[path.points.length - 1];
	const gap = Math.hypot(a.x - b.x, a.z - b.z);
	return gap <= Math.min(80, path.length * 0.08);
}

/**
 * Join all published ribbons into one centreline (greedy end-stitch).
 * Prefer a closed loop when ends meet; never fall back to “longest fragment only”.
 */
export function pathFromRibbons(ribbons: RibbonIn[]): SectorPath | null {
	const parts: { points: SectorPoint[]; width: number; len: number }[] = ribbons
		.filter((r) => r.points && r.points.length >= 2)
		.map((r) => ({
			points: r.points.map((p): SectorPoint => ({ x: p.x, y: p.y, z: p.z })),
			width: Math.max(3.5, r.width || 8),
			len: polylineLength(r.points),
		}))
		.filter((p) => p.len > 1);
	if (!parts.length) return null;

	// Seed with longest arm, then attach every remaining piece by nearest end.
	parts.sort((a, b) => b.len - a.len);
	let chain: SectorPoint[] = parts[0].points.slice();
	let width = parts[0].width;
	const unused = parts.slice(1);

	while (unused.length) {
		const head = chain[0];
		const tail = chain[chain.length - 1];
		let bestI = 0;
		let bestDist = Infinity;
		let bestRev = false;
		let bestPre = false;
		for (let i = 0; i < unused.length; i++) {
			const pts = unused[i].points;
			const a0 = pts[0];
			const a1 = pts[pts.length - 1];
			const cands: { d: number; rev: boolean; pre: boolean }[] = [
				{ d: Math.hypot(tail.x - a0.x, tail.z - a0.z), rev: false, pre: false },
				{ d: Math.hypot(tail.x - a1.x, tail.z - a1.z), rev: true, pre: false },
				{ d: Math.hypot(head.x - a1.x, head.z - a1.z), rev: false, pre: true },
				{ d: Math.hypot(head.x - a0.x, head.z - a0.z), rev: true, pre: true },
			];
			for (const c of cands) {
				if (c.d < bestDist) {
					bestDist = c.d;
					bestI = i;
					bestRev = c.rev;
					bestPre = c.pre;
				}
			}
		}
		const next = unused.splice(bestI, 1)[0];
		let pts = next.points.slice();
		if (bestRev) pts = reversePoints(pts);
		chain = bestPre ? pts.concat(chain) : chain.concat(pts);
		if (next.width > width) width = next.width;
	}

	chain = dedupeJoins(chain);
	const openLen = polylineLength(chain);
	const gap = Math.hypot(
		chain[0].x - chain[chain.length - 1].x,
		chain[0].z - chain[chain.length - 1].z,
	);
	// Close when ends nearly meet (oval under reconstruction still benefits from wrap).
	const closed = openLen > 50 && gap <= Math.min(100, Math.max(25, openLen * 0.12));
	return pathFromPoints(chain, Math.max(width, asphaltStripWidth(ribbons)), closed, 0);
}

/** Travel heading atan2(dx, dz) — matches finish capture + prepareSectorPath. */
function headingAt(points: SectorPoint[], index: number): number {
	const a = points[Math.max(0, index - 1)];
	const b = points[Math.min(points.length - 1, index + 1)];
	return Math.atan2(b.x - a.x, b.z - a.z);
}

/**
 * Nearest arc-length along path to a world point (includes closing segment when closed).
 * Optional travel heading prefers matching tangent — avoids paperclip opposite straight.
 */
export function nearestArcDistance(
	path: SectorPath,
	at: { x: number; z: number },
	heading?: number,
): number {
	let bestScore = Infinity;
	let bestArc = 0;
	const pts = path.points;
	const hasHeading = Number.isFinite(heading);
	const hx = hasHeading ? Math.sin(heading as number) : 0;
	const hz = hasHeading ? Math.cos(heading as number) : 0;
	const segCount = path.closed && pts.length > 2 ? pts.length : pts.length - 1;
	for (let i = 0; i < segCount; i++) {
		const a = pts[i];
		const b = pts[(i + 1) % pts.length];
		const abx = b.x - a.x;
		const abz = b.z - a.z;
		const seg = Math.hypot(abx, abz) || 1;
		const t = Math.min(
			1,
			Math.max(0, ((at.x - a.x) * abx + (at.z - a.z) * abz) / (seg * seg)),
		);
		const px = a.x + abx * t;
		const pz = a.z + abz * t;
		const d = Math.hypot(at.x - px, at.z - pz);
		let score = d;
		if (hasHeading) {
			const dot = (abx / seg) * hx + (abz / seg) * hz;
			score += dot < 0 ? 45 : (1 - dot) * 10;
		}
		if (score < bestScore) {
			bestScore = score;
			const base = i < path.distances.length ? path.distances[i] : path.distances.at(-1) ?? 0;
			bestArc = base + seg * t;
		}
	}
	if (path.length > 0) bestArc = ((bestArc % path.length) + path.length) % path.length;
	return bestArc;
}

function tangentAtDistance(
	path: SectorPath,
	arc: number,
): { x: number; z: number } {
	const target =
		path.length > 0 ? ((arc % path.length) + path.length) % path.length : 0;
	const lastD = path.distances[path.distances.length - 1] ?? 0;
	if (path.closed && target > lastD && path.points.length > 2) {
		const a = path.points[path.points.length - 1];
		const b = path.points[0];
		const seg = Math.hypot(b.x - a.x, b.z - a.z) || 1;
		return { x: (b.x - a.x) / seg, z: (b.z - a.z) / seg };
	}
	let i = path.distances.findIndex((d) => d >= target);
	if (i < 0) i = path.distances.length - 1;
	if (i <= 0) {
		const a = path.points[0];
		const b = path.points[Math.min(1, path.points.length - 1)];
		const seg = Math.hypot(b.x - a.x, b.z - a.z) || 1;
		return { x: (b.x - a.x) / seg, z: (b.z - a.z) / seg };
	}
	const a = path.points[i - 1];
	const b = path.points[i];
	const seg = Math.hypot(b.x - a.x, b.z - a.z) || 1;
	return { x: (b.x - a.x) / seg, z: (b.z - a.z) / seg };
}

function reverseSectorPath(path: SectorPath): SectorPath {
	const points = reversePoints(path.points);
	const next = pathFromPoints(points, path.width, path.closed, 0);
	if (!next) return path;
	if (path.closed) {
		next.originOffset =
			path.length > 0
				? (((path.length - path.originOffset) % path.length) + path.length) % path.length
				: 0;
	} else {
		next.originOffset = Math.max(0, path.length - path.originOffset);
	}
	return next;
}

/**
 * Orient path with race travel, then set frac-0 origin to true finish on the centreline.
 */
export function prepareSectorPath(
	path: SectorPath,
	anchor?: FinishAnchor | null,
): SectorPath {
	if (!anchor || !Number.isFinite(anchor.x) || !Number.isFinite(anchor.z)) {
		return path;
	}
	let next: SectorPath = { ...path, points: path.points.slice(), distances: path.distances.slice() };
	const finishArc = nearestArcDistance(next, anchor, anchor.heading);

	if (Number.isFinite(anchor.heading)) {
		const tan = tangentAtDistance(next, finishArc);
		const hx = Math.sin(anchor.heading as number);
		const hz = Math.cos(anchor.heading as number);
		if (tan.x * hx + tan.z * hz < 0) {
			next = reverseSectorPath(next);
		}
	}

	next = {
		...next,
		originOffset: nearestArcDistance(next, anchor, anchor.heading),
	};
	return next;
}

/** Place a mark at race-progress frac (0 = finish) along prepared path. */
export function placeAlongPath(
	path: SectorPath,
	frac: number,
): { x: number; z: number; heading: number; halfWidth: number } | null {
	if (!path.length) return null;
	const f = Math.min(1, Math.max(0, frac));
	const halfWidth = path.width * 0.5;
	let target: number;
	if (path.closed) {
		target =
			(((path.originOffset || 0) + f * path.length) % path.length + path.length) %
			path.length;
	} else {
		target = Math.min(path.length, Math.max(0, (path.originOffset || 0) + f * path.length));
	}
	const lastD = path.distances[path.distances.length - 1] ?? 0;
	// Closing segment on a closed loop.
	if (path.closed && target > lastD && path.points.length > 2) {
		const a = path.points[path.points.length - 1];
		const b = path.points[0];
		const seg = Math.hypot(b.x - a.x, b.z - a.z) || 1;
		const t = Math.min(1, Math.max(0, (target - lastD) / seg));
		return {
			x: a.x + (b.x - a.x) * t,
			z: a.z + (b.z - a.z) * t,
			heading: Math.atan2(b.x - a.x, b.z - a.z),
			halfWidth,
		};
	}
	let i = path.distances.findIndex((d) => d >= target);
	if (i < 0) i = path.distances.length - 1;
	if (i > 0) {
		const d0 = path.distances[i - 1];
		const d1 = path.distances[i];
		const t = d1 > d0 ? (target - d0) / (d1 - d0) : 0;
		const a = path.points[i - 1];
		const b = path.points[i];
		return {
			x: a.x + (b.x - a.x) * t,
			z: a.z + (b.z - a.z) * t,
			heading: Math.atan2(b.x - a.x, b.z - a.z),
			halfWidth,
		};
	}
	const p = path.points[0];
	return { x: p.x, z: p.z, heading: headingAt(path.points, 0), halfWidth };
}

/**
 * Boundary marks: lap finish at frac 0 + internal fracs as SECTOR n.
 * Race-start (grid) is a separate mark — never labeled as finish.
 */
export function buildSectorMarks(
	trackId: string,
	path: SectorPath,
	race?: RaceSectorFracs | null,
	anchor?: FinishAnchor | null,
	raceStart?: FinishAnchor | null,
): SectorMark[] {
	const prepared = prepareSectorPath(path, anchor);
	const identities = buildSectorIdentities(trackId, race);
	if (!identities.length && !raceStart) return [];
	const bounds = boundaryFracsFromRace(race);
	const marks: SectorMark[] = [];
	const half = Math.max(ASPHALT_STRIP_MIN * 0.5, prepared.width * 0.5);

	if (raceStart && Number.isFinite(raceStart.x) && Number.isFinite(raceStart.z)) {
		const placed = placeRaceStartOnPath(prepared, raceStart, half);
		if (placed) marks.push({ ...placed, trackId, sectorIndex: -1, frac: -1 });
	}

	const finish = placeAlongPath(prepared, 0);
	if (finish) {
		marks.push({
			trackId,
			sectorIndex: 0,
			frac: 0,
			kind: 'finish',
			...finish,
			label: 'FINISH',
			color: '#ff6268',
		});
	}
	for (let i = 1; i < bounds.length; i++) {
		const frac = bounds[i];
		const placed = placeAlongPath(prepared, frac);
		if (!placed) continue;
		const sectorIndex = Math.min(i, Math.max(0, identities.length - 1));
		marks.push({
			trackId,
			sectorIndex,
			frac,
			kind: 'sector',
			...placed,
			label: `SECTOR ${i}`,
			color: '#9ca6ad',
		});
	}
	return marks;
}

/** Snap race-start grid onto asphalt with heading preference; label separately. */
function placeRaceStartOnPath(
	path: SectorPath,
	start: FinishAnchor,
	halfWidth: number,
): SectorMark | null {
	// Absolute arc along path (do not reuse finish originOffset).
	const arc = nearestArcDistance(path, start, start.heading);
	const probe: SectorPath = { ...path, originOffset: 0 };
	const frac = path.length > 0 ? (((arc / path.length) % 1) + 1) % 1 : 0;
	const along = placeAlongPath(probe, frac);
	if (!along || Math.hypot(along.x - start.x, along.z - start.z) > 35) {
		// Far from asphalt — keep world grid pose.
		return {
			trackId: '',
			sectorIndex: -1,
			frac: -1,
			kind: 'start',
			x: start.x,
			z: start.z,
			heading: start.heading ?? 0,
			halfWidth,
			label: 'RACE START',
			color: '#5ec8ff',
		};
	}
	return {
		trackId: '',
		sectorIndex: -1,
		frac: -1,
		kind: 'start',
		x: along.x,
		z: along.z,
		heading: along.heading,
		halfWidth: Math.max(halfWidth, along.halfWidth),
		label: 'RACE START',
		color: '#5ec8ff',
	};
}
