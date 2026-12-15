import {
	exteriorOutlineFromFills,
	ribbonFilledPath,
	ribbonUnionFill,
} from './track-outline';
import { bakeOverlayReady, bakeTintColour, type TrackBakeMeta } from './track-bake';
import {
	ASPHALT_STRIP_MIN,
	asphaltStripWidth,
	buildSectorMarks,
	pathFromPoints,
	pathFromRibbons,
	pathIsSolidForLock,
	ribbonsLookFragmented,
	type FinishAnchor,
	type SectorMark,
	type SectorPath,
} from './track-sectors';
import { ackTrackLearnRevision } from '../client';
import { displaySpeed } from '../speed';
import type { RaceDetails, RecoveryCar, SpeedUnit, TelemetrySnapshot } from '../telemetry';

type Point = { x: number; y?: number; z: number };

/** Survives map remount so omitted ribbon payloads can still paint last-good. */
type HeldTrackLearn = {
	trackId: string;
	revision: number;
	ribbons: { points: Point[]; closed: boolean; width: number }[];
};
let heldTrackLearn: HeldTrackLearn | null = null;
type ScreenPoint = { x: number; y: number };
type Bounds = { minX: number; maxX: number; minZ: number; maxZ: number };
type Projection = {
	angle: number;
	cx: number;
	cz: number;
	scale: number;
	fitScale: number;
	width: number;
	height: number;
};
type Gesture = {
	point: ScreenPoint;
	distance: number;
	zoom: number;
	anchor: Point;
	projection: Projection;
};

type Vertex = [number, number, number];

// Roof height, roof front/rear, and axle spacing, estimated from the bundled previews.
const carProfiles: Record<string, [number, number, number, number]> = {
	car01: [0.83, -0.42, 0.72, 1.36],
	car02: [0.79, -0.32, 0.79, 1.39],
	car03: [0.9, -0.48, 0.69, 1.34],
	car04: [0.97, -0.65, 1.17, 1.28],
	car05: [0.83, -0.45, 1.02, 1.31],
	car05_half: [0.54, -0.46, 0.46, 1.25],
	car06: [1.13, -0.98, 1.19, 1.25],
	car07: [0.99, -0.52, 1.47, 1.42],
	car08: [1.0, -0.54, 1.05, 1.38],
	car09: [1.15, -0.83, 0.81, 1.16],
	car10: [1.19, -1.13, 1.15, 1.1],
	car11: [0.83, -0.38, 0.91, 1.43],
	car12: [0.72, -0.47, 0.63, 1.32],
	car13: [1.03, -0.87, 1.22, 1.29],
	car14: [0.75, -0.44, 0.58, 1.41],
	car15: [1.04, -0.78, 1.18, 1.29],
	car16: [0.89, -0.48, 1.26, 1.35],
	car18: [1.14, -0.95, 1.32, 1.34],
	car19: [1.1, -0.85, 1.17, 1.26],
	car21: [0.86, -0.37, 0.82, 1.48],
	car25: [0.8, -0.58, 0.88, 1.4],
	car26: [0.87, -0.51, 0.99, 1.36],
	motorhome: [1.65, -1.15, 1.94, 1.33],
	school_bus: [1.51, -1.61, 1.94, 1.48],
};
function makeWireframe([height, front, rear, axle]: [number, number, number, number]) {
	function rectangle(width: number, y: number, start: number, end: number): Vertex[] {
		return [
			[-width, y, start],
			[width, y, start],
			[width, y, end],
			[-width, y, end],
		];
	}
	const chassis = rectangle(0.95, -0.2, -2.1, 2.1);
	const beltline = rectangle(0.95, 0.35, -2.1, 2.1);
	const roof = rectangle(height > 1.4 ? 0.9 : 0.68, height, front, rear);
	const windows = rectangle(0.85, 0.35, Math.max(-2.1, front - 0.55), Math.min(2.1, rear + 0.4));
	const loops = [chassis, beltline, roof, windows];
	const segments = chassis.map((corner, index) => [corner, beltline[index]]);
	segments.push(...windows.map((corner, index) => [corner, roof[index]]));
	for (const side of [-1, 1]) {
		for (const wheel of [-axle, axle]) {
			const tire: Vertex[] = Array.from({ length: 8 }, (_, index) => {
				const angle = (index * Math.PI) / 4;
				return [side * 1.02, -0.25 + Math.sin(angle) * 0.37, wheel + Math.cos(angle) * 0.37];
			});
			loops.push(tire);
			segments.push([tire[0], tire[4]]);
		}
	}
	return { loops, segments };
}
const wireframes = new Map(
	Object.entries(carProfiles).map(([id, profile]) => [id, makeWireframe(profile)]),
);
const fallbackWireframe = makeWireframe([0.95, -0.55, 0.85, 1.32]);

// SVG map renderer + gestures.
export function mountRescueMap(root: HTMLElement, onUnfollow: () => void) {
	function element<T extends Element>(id: string): T {
		const result = root.querySelector<T>(`#${id}`);
		if (!result) throw new Error(`Rescue map is missing ${id}`);
		return result;
	}
	const NS = 'http://www.w3.org/2000/svg';
	const zoomIn = element<HTMLButtonElement>('zoomIn'),
		zoomOut = element<HTMLButtonElement>('zoomOut'),
		zoomFit = element<HTMLButtonElement>('zoomFit');
	const mapFull = element<HTMLButtonElement>('mapFull'),
		mapExit = element<HTMLButtonElement>('mapExit');
	const listeners = new AbortController(),
		{ signal } = listeners;
	// Medic marker teal (local You stays sky blue).
	const medicFill = '#4fd1c5';
	const medicElevated = '#1a8f84';
	const medicLabel = '#8fe8df';
	let latest: TelemetrySnapshot | null = null,
		unrecoverable: ReadonlySet<string> = new Set(),
		medicSlots: ReadonlySet<number> = new Set(),
		speedUnit: SpeedUnit = 'km/h';
	function node<K extends keyof SVGElementTagNameMap>(
		tag: K,
		attrs: Record<string, string | number> = {},
		text?: string,
	) {
		const n = document.createElementNS(NS, tag);
		for (const [k, v] of Object.entries(attrs)) n.setAttribute(k, String(v));
		if (text !== undefined) n.textContent = text;
		return n;
	}
	let elevated = false;
	let driverUp = true;
	let cameraAngle = 0;
	let driverCentered = true;
	let headingAt = 0;
	let cameraReady = false;
	let cameraFrame: number | null = null;
	function rotate(x: number, z: number, angle: number): [number, number] {
		return [x * Math.cos(angle) - z * Math.sin(angle), x * Math.sin(angle) + z * Math.cos(angle)];
	}
	function depth(point: Point) {
		return elevated ? -point.z * 0.65 - (point.y ?? 0) * 0.76 : -point.z;
	}

	function wireframe(car: RecoveryCar, x: number, y: number, bonnetOnly = false) {
		const heading = ((carHeadings.get(car.slot) ?? 0) * Math.PI) / 180;
		const [qx, qy, qz, qw] = car.orientation ?? [
			0,
			Math.sin(heading / 2),
			0,
			Math.cos(heading / 2),
		];
		// Scale mesh to a typical captured car (packet units).
		const [width, height, length] = car.extents ?? [90, 60, 230];
		const project = ([vx, vy, vz]: Vertex) => {
			const a = (vx * width) / 90;
			const b = (vy * height) / 60;
			const c = (-vz * length) / 230;
			const tx = 2 * (qy * c - qz * b),
				ty = 2 * (qz * a - qx * c),
				tz = 2 * (qx * b - qy * a);
			const rx = a + qw * tx + qy * tz - qz * ty;
			const ry = b + qw * ty + qz * tx - qx * tz;
			const rz = c + qw * tz + qx * ty - qy * tx;
			const [sx, sy] = rotate(rx, depth({ x: rx, y: ry, z: rz }), cameraAngle);
			return [x + sx * 6, y + sy * 6].map((v) => v.toFixed(1)).join(',');
		};
		const { loops, segments } = wireframes.get(car.carId?.split(':')[0] ?? '') ?? fallbackWireframe;
		if (bonnetOnly)
			return 'M' + project([0, 0.4, -1.6]) + 'm-2.5,0a2.5,2.5 0 1,0 5,0a2.5,2.5 0 1,0 -5,0Z';
		return [
			...loops.map((loop) => 'M' + loop.map(project).join('L') + 'Z'),
			...segments.map((segment) => 'M' + segment.map(project).join('L')),
		].join('');
	}
	/** Coarse geom key (~8m / 2m width) — absorb most refines; rarer paint swaps. */
	function ribbonPaintFingerprint(
		ribbons: ReadonlyArray<{ points: Point[]; closed: boolean; width: number }>,
	): string {
		if (!ribbons.length) return '';
		return ribbons
			.map((r) => {
				const step = Math.max(1, Math.floor(r.points.length / 16));
				const pts: string[] = [];
				for (let i = 0; i < r.points.length; i += step) {
					const p = r.points[i];
					pts.push(`${(p.x / 8) | 0},${(p.z / 8) | 0}`);
				}
				const last = r.points[r.points.length - 1];
				pts.push(`${(last.x / 8) | 0},${(last.z / 8) | 0}`);
				return `${r.closed ? 1 : 0}:${(r.width / 2) | 0}:${pts.join(';')}`;
			})
			.join('|');
	}
	const trackSamples = new Map<number, Point[]>();
	/** Solid centerline ribbons from progress-binned learn (hit bins only). */
	let trackRibbons: { points: Point[]; closed: boolean; width: number }[] = [];
	let trackLearnRevision = -1;
	/** Last-good blended road silhouette — never cleared mid-race (same track); Moore never on rAF. */
	let cachedRoadSilhouette: { fill: string; edge: string } | null = null;
	let cachedRibbonRev = -1;
	let cachedFillHash = '';
	let roadBuildJob = 0;
	/** Coarse ribbon fingerprint — quiet absorb when geom ≈ same. */
	let paintedRibbonFp = '';
	/** Phase E bake overlay (published mask + tint). Never used to hide live SVG. */
	let heldBake: TrackBakeMeta | null = null;
	/** Drop painted road immediately on track switch (not mid-race same-track publish). */
	function clearTrackRoadPaint() {
		roadBuildJob++;
		cachedRoadSilhouette = null;
		cachedFillHash = '';
		cachedRibbonRev = -1;
		paintedRibbonFp = '';
		heldBake = null;
		try {
			const learnLayer = element<SVGGElement>('trackLearnLayer');
			learnLayer.querySelector('[data-road=bake]')?.remove();
			learnLayer.querySelector('[data-road=fill]')?.remove();
			learnLayer.querySelector('[data-road=edge]')?.remove();
			const defs = learnLayer.querySelector('defs[data-road=bake-defs]');
			defs?.remove();
		} catch {
			/* map nodes may be gone during teardown */
		}
	}
	let trackBounds: Bounds | null = null,
		selectedSlot: number | null = null,
		followedSlot: number | null = null,
		lastTrackRender = 0;
	/** Last real telemetry pose per slot — hold when sample missing; never invent. */
	const lastRealPose = new Map<number, { x: number; z: number; heading: number }>();
	const carHeadings = new Map<number, number>(),
		lapState = new Map<number, { lap: number }>(),
		lapTrace = new Map<number, Point[]>();
	/** Durable sector boundary marks (ribbon-primary; lapTrace fallback). */
	let sectorMarks: SectorMark[] = [];
	let sectorPathKey = '';
	/** True lap-count / timing line from lap++ — anchors frac 0 (not race grid). */
	let finishAnchor: FinishAnchor | null = null;
	/** Race start grid — separate mark from finish. */
	let raceStartAnchor: FinishAnchor | null = null;
	let raceStartArmed = false;
	/**
	 * After first good finish + path, freeze placement (old closedLap stability).
	 * Still refresh Pino fracs; do not rebind to every publish reshape.
	 */
	let sectorLocked = false;
	let lockedSectorPath: SectorPath | null = null;
	let lockedFinish: FinishAnchor | null = null;
	/** LapTrace fallback path after a closed lap (temporary until ribbons exist). */
	let fallbackLapPath: SectorPath | null = null;
	let zoom = 1,
		viewCenter: Point | null = null,
		mapProjection: Projection | null = null;
	const mapSurface = element<HTMLElement>('mapSurface'),
		mapSVG = element<SVGSVGElement>('map');
	function mapCars(cars: RecoveryCar[]) {
		return cars.filter((c) => c.health !== 0 && c.status === 2);
	}
	function isLocalDriver(c: RecoveryCar) {
		return latest?.localSlot === c.slot;
	}
	function presentedCars(cars: RecoveryCar[]): RecoveryCar[] {
		return mapCars(cars).map((c) =>
			c.incidentId && unrecoverable.has(c.incidentId)
				? { ...c, state: 'out' }
				: isLocalDriver(c)
					? { ...c, state: 'moving' }
					: c,
		);
	}
	function resetMapHistory() {
		trackSamples.clear();
		// Keep learned ribbons + durable finish across race epoch (LearnStoreID).
		carHeadings.clear();
		lapState.clear();
		lapTrace.clear();
		fallbackLapPath = null;
		// New race → re-arm race-start grid capture (finish stays).
		raceStartAnchor = null;
		raceStartArmed = true;
		trackBounds = null;
		roadBuildJob++;
		mapProjection = null;
		viewCenter = null;
		cameraReady = false;
		driverCentered = true;
		paintedRibbonFp = '';
		lastRealPose.clear();
		selectedSlot = null;
		followedSlot = null;
		updateZoomControls(1);
		lastTrackRender = 0;
		// Re-paint marks with same locked path (Pino fracs may change next race).
		refreshSectorMarks(true);
	}
	function resetSectorState() {
		sectorMarks = [];
		sectorPathKey = '';
		finishAnchor = null;
		raceStartAnchor = null;
		raceStartArmed = false;
		sectorLocked = false;
		lockedSectorPath = null;
		lockedFinish = null;
		fallbackLapPath = null;
	}
	function raceFracKey(race?: RaceDetails | null): string {
		if (!race) return '';
		return [race.sectorCount ?? 0, race.sectorFract1 ?? '', race.sectorFract2 ?? ''].join(':');
	}
	/**
	 * Prefer solid asphalt ribbons for placement. LapTrace only while ribbons
	 * are fragmented — never lock sectors onto a skinny driven line forever.
	 */
	function resolveSectorPath(): SectorPath | null {
		const fromRibbons = pathFromRibbons(trackRibbons);
		if (pathIsSolidForLock(fromRibbons) && fromRibbons) {
			const w = Math.max(fromRibbons.width, asphaltStripWidth(trackRibbons));
			return { ...fromRibbons, width: w };
		}
		if (fallbackLapPath && pathIsSolidForLock(fallbackLapPath)) {
			const w = Math.max(
				fallbackLapPath.width,
				asphaltStripWidth(trackRibbons),
				ASPHALT_STRIP_MIN,
			);
			return { ...fallbackLapPath, width: w };
		}
		return null;
	}
	function cloneSectorPath(path: SectorPath): SectorPath {
		return {
			points: path.points.map((p) => ({ x: p.x, y: p.y, z: p.z })),
			distances: path.distances.slice(),
			length: path.length,
			width: path.width,
			closed: path.closed,
			originOffset: path.originOffset,
		};
	}
	function withAsphaltWidth(path: SectorPath): SectorPath {
		const w = Math.max(path.width, asphaltStripWidth(trackRibbons), ASPHALT_STRIP_MIN);
		return w === path.width ? path : { ...path, width: w };
	}
	function tryLockSectors(path: SectorPath, anchor: FinishAnchor) {
		if (!pathIsSolidForLock(path) || !Number.isFinite(anchor.heading)) return;
		const next = withAsphaltWidth(path);
		if (sectorLocked && lockedSectorPath) {
			// Upgrade journey/narrow lock → asphalt centreline + full strip width.
			const asphalt = pathFromRibbons(trackRibbons);
			if (pathIsSolidForLock(asphalt) && asphalt) {
				const wide = withAsphaltWidth(asphalt);
				if (
					wide.width > lockedSectorPath.width + 0.4 ||
					wide.points.length > lockedSectorPath.points.length + 4
				) {
					lockedSectorPath = cloneSectorPath(wide);
					lockedFinish = { x: anchor.x, z: anchor.z, heading: anchor.heading };
					refreshSectorMarks(true);
				}
			}
			return;
		}
		lockedSectorPath = cloneSectorPath(next);
		lockedFinish = { x: anchor.x, z: anchor.z, heading: anchor.heading };
		sectorLocked = true;
	}
	/** Hydrate durable finish/path from learn Snapshot (same track across races). */
	function hydrateSectorsFromLearn(learn: TelemetrySnapshot['trackLearn']) {
		if (!learn?.trackId) return;
		if (
			learn.sectorHasFinish &&
			Number.isFinite(learn.sectorFinishX) &&
			Number.isFinite(learn.sectorFinishZ) &&
			Number.isFinite(learn.sectorFinishHeading)
		) {
			if (!finishAnchor) {
				finishAnchor = {
					x: learn.sectorFinishX as number,
					z: learn.sectorFinishZ as number,
					heading: learn.sectorFinishHeading as number,
				};
			}
		}
		if (sectorLocked) return;
		if (!learn.sectorLocked || !learn.sectorPath || learn.sectorPath.length < 16) return;
		if (
			!Number.isFinite(learn.sectorFinishX) ||
			!Number.isFinite(learn.sectorFinishZ) ||
			!Number.isFinite(learn.sectorFinishHeading)
		) {
			return;
		}
		const width = Math.max(
			ASPHALT_STRIP_MIN,
			learn.sectorPathWidth || ASPHALT_STRIP_MIN,
			asphaltStripWidth(trackRibbons),
		);
		const path = pathFromPoints(
			learn.sectorPath.map((p) => ({ x: p.x, y: p.y, z: p.z })),
			width,
			!!learn.sectorPathClosed,
			learn.sectorOriginOffset || 0,
		);
		if (!path || path.points.length < 16) return;
		finishAnchor = {
			x: learn.sectorFinishX as number,
			z: learn.sectorFinishZ as number,
			heading: learn.sectorFinishHeading as number,
		};
		lockedSectorPath = cloneSectorPath(path);
		lockedFinish = {
			x: finishAnchor.x,
			z: finishAnchor.z,
			heading: finishAnchor.heading,
		};
		sectorLocked = true;
		refreshSectorMarks(true);
	}
	function refreshSectorMarks(force = false) {
		const trackId = latest?.trackLearn?.trackId || heldTrackLearn?.trackId || '';
		const fracs = raceFracKey(latest?.race);
		// Locked finish stays; asphalt path/width may upgrade when ribbons solidify.
		if (sectorLocked && lockedSectorPath && lockedFinish) {
			tryLockSectors(lockedSectorPath, lockedFinish);
			const key = [
				'locked',
				trackId,
				fracs,
				lockedSectorPath.width.toFixed(2),
				lockedSectorPath.points.length,
				raceStartAnchor
					? `${raceStartAnchor.x.toFixed(0)}:${raceStartAnchor.z.toFixed(0)}`
					: '',
			].join('|');
			if (!force && key === sectorPathKey) return;
			sectorPathKey = key;
			if (!trackId) {
				sectorMarks = [];
				return;
			}
			sectorMarks = buildSectorMarks(
				trackId,
				withAsphaltWidth(lockedSectorPath),
				latest?.race,
				lockedFinish,
				raceStartAnchor,
			);
			return;
		}
		// No early spine S/F — start grid ≠ finish. Wait for true lap-line anchor.
		if (!finishAnchor || !Number.isFinite(finishAnchor.heading)) {
			const key = ['waiting', trackId, fracs].join('|');
			if (!force && key === sectorPathKey) return;
			sectorPathKey = key;
			sectorMarks = [];
			return;
		}
		const path = resolveSectorPath();
		const key = [
			trackId,
			trackLearnRevision,
			fracs,
			path
				? `${path.length.toFixed(1)}:${path.width.toFixed(2)}:${path.closed ? 1 : 0}:${path.points.length}`
				: '',
			[
				finishAnchor.x.toFixed(1),
				finishAnchor.z.toFixed(1),
				(finishAnchor.heading as number).toFixed(3),
			].join(':'),
		].join('|');
		if (!force && key === sectorPathKey) return;
		sectorPathKey = key;
		if (!trackId || !path) {
			sectorMarks = [];
			return;
		}
		sectorMarks = buildSectorMarks(trackId, path, latest?.race, finishAnchor, raceStartAnchor);
		tryLockSectors(path, finishAnchor);
	}
	/**
	 * True finish = lap-line on lap++ (not start grid / ribbon spine).
	 * First capture wins for everyone — no re-seat before lock.
	 */
	function captureFinishAnchor(c: RecoveryCar, pos: Point, trace: Point[]) {
		if (sectorLocked || finishAnchor) return;
		const prev = trace.length >= 2 ? trace[trace.length - 1] : trace[0];
		let heading: number | undefined;
		if (prev && Math.hypot(pos.x - prev.x, pos.z - prev.z) > 0.5) {
			heading = Math.atan2(pos.x - prev.x, pos.z - prev.z);
		} else {
			const deg = carHeadings.get(c.slot);
			if (Number.isFinite(deg)) heading = ((deg as number) * Math.PI) / 180;
		}
		if (!Number.isFinite(heading)) return;
		finishAnchor = { x: pos.x, z: pos.z, heading };
		refreshSectorMarks(true);
	}
	/**
	 * Race-start grid: slow cars clustered at the beginning of a race epoch.
	 * Separate from lap finish — never labeled START/FINISH.
	 */
	function maybeCaptureRaceStart(cars: RecoveryCar[]) {
		if (raceStartAnchor || !latest?.sessionRacing) return;
		if (!raceStartArmed && finishAnchor) return;
		const slow = mapCars(cars).filter(
			(c) => Number.isFinite(c.x) && Number.isFinite(c.z) && (c.speed ?? 0) < 28,
		);
		if (slow.length < 3) return;
		let sx = 0,
			sz = 0;
		for (const c of slow) {
			sx += c.x;
			sz += c.z;
		}
		sx /= slow.length;
		sz /= slow.length;
		// Reject if the "grid" is already spread along the whole track.
		let spread = 0;
		for (const c of slow) spread = Math.max(spread, Math.hypot(c.x - sx, c.z - sz));
		if (spread > 55) return;
		let heading = 0;
		let nH = 0;
		for (const c of slow) {
			const deg = carHeadings.get(c.slot);
			if (!Number.isFinite(deg)) continue;
			heading += ((deg as number) * Math.PI) / 180;
			nH++;
		}
		raceStartAnchor = {
			x: sx,
			z: sz,
			heading: nH > 0 ? heading / nH : undefined,
		};
		raceStartArmed = false;
		refreshSectorMarks(true);
	}
	/** Bottom → top: road/bake under trails under features under car markers/labels. */
	function ensureMapPaintOrder() {
		const learn = element<SVGGElement>('trackLearnLayer');
		const trails = element<SVGGElement>('pathLayer');
		const features = element<SVGGElement>('trackFeatureLayer');
		const cars = element<SVGGElement>('carLayer');
		mapSVG.append(learn, trails, features, cars);
	}
	function ensureRoadPaths(learnLayer: SVGGElement, colour: string) {
		let fillEl = learnLayer.querySelector('[data-road=fill]') as SVGPathElement | null;
		let edgeEl = learnLayer.querySelector('[data-road=edge]') as SVGPathElement | null;
		if (!fillEl) {
			fillEl = node('path', {
				'data-road': 'fill',
				fill: colour,
				'fill-opacity': '1',
				'fill-rule': 'nonzero',
				stroke: 'none',
			}) as SVGPathElement;
			learnLayer.append(fillEl);
		} else if (fillEl.parentNode !== learnLayer) {
			learnLayer.append(fillEl);
		}
		if (!edgeEl) {
			edgeEl = node('path', {
				'data-road': 'edge',
				fill: 'none',
				stroke: 'var(--map-canvas)',
				'stroke-opacity': '0.78',
				'stroke-width': '0.85',
				'stroke-linejoin': 'miter',
				'stroke-miterlimit': '2',
				'stroke-linecap': 'butt',
				'vector-effect': 'non-scaling-stroke',
			}) as SVGPathElement;
			learnLayer.append(edgeEl);
		} else if (edgeEl.parentNode !== learnLayer) {
			learnLayer.append(edgeEl);
		}
		// smoke15: never hide SVG for bake — always keep fill/edge paintable.
		fillEl.removeAttribute('display');
		edgeEl.removeAttribute('display');
		return { fillEl, edgeEl };
	}
	/**
	 * Phase E: tinted published bake under the live SVG fill.
	 * Uses feFlood+feComposite (not SVG mask) so WebView won't composite above carLayer.
	 * Additive only — if bake fails, SVG road still paints.
	 */
	function ensureBakeOverlay(learnLayer: SVGGElement, colour: string, bake: TrackBakeMeta) {
		const tint = bakeTintColour(colour);
		const x = bake.minX;
		const y = -bake.maxZ;
		const w = bake.maxX - bake.minX;
		const h = bake.maxZ - bake.minZ;
		if (!(w > 0 && h > 0 && bake.src)) {
			learnLayer.querySelector('[data-road=bake]')?.remove();
			learnLayer.querySelector('defs[data-road=bake-defs]')?.remove();
			return;
		}
		let defs = learnLayer.querySelector('defs[data-road=bake-defs]') as SVGDefsElement | null;
		if (!defs) {
			defs = node('defs', { 'data-road': 'bake-defs' }) as SVGDefsElement;
			learnLayer.insertBefore(defs, learnLayer.firstChild);
		}
		const filterId = 'wf2-track-bake-tint';
		let filter = defs.querySelector('#' + filterId) as SVGFilterElement | null;
		if (!filter) {
			filter = node('filter', {
				id: filterId,
				x: '0',
				y: '0',
				width: '100%',
				height: '100%',
				'color-interpolation-filters': 'sRGB',
			}) as SVGFilterElement;
			const flood = node('feFlood', { result: 'flood' }) as SVGElement;
			flood.setAttribute('flood-color', tint);
			filter.append(flood);
			filter.append(
				node('feComposite', {
					in: 'flood',
					in2: 'SourceAlpha',
					operator: 'in',
				}),
			);
			defs.append(filter);
		} else {
			const flood = filter.querySelector('feFlood');
			flood?.setAttribute('flood-color', tint);
		}
		let bakeEl = learnLayer.querySelector('[data-road=bake]') as SVGImageElement | null;
		if (!bakeEl) {
			bakeEl = node('image', {
				'data-road': 'bake',
				x,
				y,
				width: w,
				height: h,
				preserveAspectRatio: 'none',
				filter: `url(#${filterId})`,
				'pointer-events': 'none',
			}) as SVGImageElement;
			const fillEl = learnLayer.querySelector('[data-road=fill]');
			if (fillEl) learnLayer.insertBefore(bakeEl, fillEl);
			else learnLayer.append(bakeEl);
		} else {
			if (bakeEl.parentNode !== learnLayer) {
				const fillEl = learnLayer.querySelector('[data-road=fill]');
				if (fillEl) learnLayer.insertBefore(bakeEl, fillEl);
				else learnLayer.append(bakeEl);
			}
			bakeEl.setAttribute('x', String(x));
			bakeEl.setAttribute('y', String(y));
			bakeEl.setAttribute('width', String(w));
			bakeEl.setAttribute('height', String(h));
			bakeEl.setAttribute('filter', `url(#${filterId})`);
			bakeEl.removeAttribute('mask');
		}
		if (bakeEl.getAttribute('href') !== bake.src) {
			bakeEl.setAttribute('href', bake.src);
			bakeEl.setAttributeNS('http://www.w3.org/1999/xlink', 'href', bake.src);
		}
	}
	/**
	 * Pipeline C: cheaper two-phase swap — never on snapshot/marker tick.
	 * 1) Fill (Chaikin) on timeout 0 — keep old edge so transition isn't jumpy.
	 * 2) Moore edge on idle.
	 */
	function scheduleRoadBuild() {
		const job = ++roadBuildJob;
		const ribbons = trackRibbons;
		const rev = trackLearnRevision;
		const idle = (
			globalThis as unknown as {
				requestIdleCallback?: (cb: () => void, opts?: { timeout: number }) => number;
			}
		).requestIdleCallback;
		const runFill = () => {
			if (job !== roadBuildJob) return;
			const pieces: { d: string; half: number }[] = [];
			for (const ribbon of ribbons) {
				if (ribbon.points.length < 2) continue;
				const half = Math.max(1.75, Math.min((ribbon.width || 6.0) * 0.5, 6.0));
				const d = ribbonFilledPath(ribbon.points, depth, half, ribbon.closed);
				if (!d) continue;
				pieces.push({ d, half });
			}
			const fill = ribbonUnionFill(pieces);
			if (job !== roadBuildJob) return;
			if (!fill) {
				cachedRibbonRev = rev;
				return;
			}
			if (fill === cachedFillHash && cachedRoadSilhouette) {
				cachedRibbonRev = rev;
				return;
			}
			const prevEdge = cachedRoadSilhouette?.edge || '';
			cachedFillHash = fill;
			cachedRoadSilhouette = { fill, edge: prevEdge };
			cachedRibbonRev = rev;
			queueMapRedraw();
			const runEdge = () => {
				if (job !== roadBuildJob || fill !== cachedFillHash) return;
				const edge = exteriorOutlineFromFills(pieces.map((p) => p.d));
				if (job !== roadBuildJob || fill !== cachedFillHash) return;
				if (!edge) return;
				cachedRoadSilhouette = { fill, edge };
				queueMapRedraw();
			};
			if (typeof idle === 'function') idle(runEdge, { timeout: 250 });
			else setTimeout(runEdge, 0);
		};
		setTimeout(runFill, 0);
	}
	function updateTrackLearning(c: RecoveryCar) {
		if (!raceStartArmed && latest?.sessionRacing && !raceStartAnchor) raceStartArmed = true;
		if (!Number.isFinite(c.x) || !Number.isFinite(c.z) || !Number.isFinite(c.lap) || c.lap < 1)
			return;
		const old = lapState.get(c.slot);
		const pos = { x: c.x, y: c.y, z: c.z };
		const trace = lapTrace.get(c.slot) || [];
		// Lap cross → true S/F anchor (P0). Prefer local; first cross still counts.
		if (old && c.lap === old.lap + 1 && trace.length > 5) {
			captureFinishAnchor(c, pos, trace);
		}
		// LapTrace fallback only — primary sector path is published ribbons (early).
		if (!fallbackLapPath && old && c.lap === old.lap + 1) {
			if (trace.length > 35) {
				const length = (() => {
					let s = 0;
					for (let i = 1; i < trace.length; i++)
						s += Math.hypot(trace[i].x - trace[i - 1].x, trace[i].z - trace[i - 1].z);
					return s;
				})();
				if (
					length > 100 &&
					Math.hypot(trace[0].x - pos.x, trace[0].z - pos.z) < Math.min(60, length * 0.05)
				) {
					fallbackLapPath = pathFromPoints(trace.slice(), 8, true);
					refreshSectorMarks(true);
				}
			}
		}
		if (!old || c.lap !== old.lap) lapTrace.set(c.slot, [pos]);
		else {
			const tr = lapTrace.get(c.slot) || [];
			const prev = tr.at(-1);
			if (!prev || Math.hypot(prev.x - pos.x, prev.z - pos.z) > 3) {
				tr.push(pos);
				if (tr.length > 2500) tr.shift();
				lapTrace.set(c.slot, tr);
			}
		}
		lapState.set(c.slot, { lap: c.lap });
	}

	function mapDraw(cars: RecoveryCar[]) {
		const path = element<SVGGElement>('pathLayer'),
			markers = element<SVGGElement>('carLayer');
		markers.replaceChildren();
		if (!cars.length) {
			path.replaceChildren();
			element<SVGGElement>('trackFeatureLayer').replaceChildren();
			mapProjection = null;
			lastTrackRender = 0;
			return;
		}
		const now = performance.now();
		for (const c of cars) {
			if (!Number.isFinite(c.x) || !Number.isFinite(c.z)) continue;
			let h = trackSamples.get(c.slot) || [];
			const last = h[h.length - 1];
			if (last) {
				const dx = c.x - last.x,
					dz = c.z - last.z;
				if (Math.hypot(dx, dz) > 0.7) carHeadings.set(c.slot, (Math.atan2(dx, dz) * 180) / Math.PI);
			}
			if (!last || Math.hypot(c.x - last.x, c.z - last.z) > 1.8) {
				h.push({ x: c.x, y: c.y, z: c.z });
				if (h.length > 220) h.shift();
				trackSamples.set(c.slot, h);
			}
			if (c.orientation) {
				const [qx, qy, qz, qw] = c.orientation;
				const forwardX = 2 * (qx * qz + qw * qy);
				const forwardZ = 1 - 2 * (qx * qx + qy * qy);
				const forwardY = 2 * (qy * qz - qw * qx);
				if (Math.hypot(forwardX, forwardZ) > 0.1)
					carHeadings.set(
						c.slot,
						(Math.atan2(forwardX, -depth({ x: forwardX, y: forwardY, z: forwardZ })) * 180) /
							Math.PI,
					);
			}
			updateTrackLearning(c);
		}
		maybeCaptureRaceStart(cars);
		const all = [...trackSamples.values()].flat();
		if (!all.length) return;
		const hasAlert = cars.some((c) => c.state === 'alert');
		const xs = all.map((c) => c.x),
			zs = all.map(depth);
		const observed = {
			minX: Math.min(...xs),
			maxX: Math.max(...xs),
			minZ: Math.min(...zs),
			maxZ: Math.max(...zs),
		};
		if (!trackBounds) trackBounds = observed;
		else {
			trackBounds.minX = Math.min(trackBounds.minX, observed.minX);
			trackBounds.maxX = Math.max(trackBounds.maxX, observed.maxX);
			trackBounds.minZ = Math.min(trackBounds.minZ, observed.minZ);
			trackBounds.maxZ = Math.max(trackBounds.maxZ, observed.maxZ);
		}
		// Original autofit: follow growing trackBounds directly (no hysteresis / ease layer).
		const { minX, maxX, minZ, maxZ } = trackBounds;
		const width = mapSVG.clientWidth || 900,
			height = mapSVG.clientHeight || 560;
		mapSVG.setAttribute('viewBox', `0 0 ${width} ${height}`);
		const followed = cars.find((car) => car.slot === followedSlot);
		const local = cars.find(isLocalDriver);
		const tracked = followed ?? (driverUp && driverCentered ? local : undefined);
		const trackedReal = tracked ? lastRealPose.get(tracked.slot) : undefined;
		const cx = trackedReal?.x ?? tracked?.x ?? viewCenter?.x ?? (minX + maxX) / 2,
			cz = trackedReal
				? depth({ x: trackedReal.x, y: tracked?.y ?? 0, z: trackedReal.z })
				: tracked
					? depth(tracked)
					: (viewCenter?.z ?? (minZ + maxZ) / 2);
		const targetAngle =
			driverUp && local ? (-(carHeadings.get(local.slot) ?? 0) * Math.PI) / 180 : 0;
		if (!cameraReady || !driverUp) {
			cameraAngle = targetAngle;
			cameraReady = true;
		} else {
			const delta = Math.atan2(
				Math.sin(targetAngle - cameraAngle),
				Math.cos(targetAngle - cameraAngle),
			);
			const elapsed = Math.min(0.1, Math.max(0, (now - headingAt) / 1000));
			cameraAngle += delta * (1 - Math.exp(-elapsed / 0.12));
			if (Math.abs(delta) > 0.001 && cameraFrame === null) {
				cameraFrame = requestAnimationFrame(() => {
					cameraFrame = null;
					redrawMap();
				});
			}
		}
		headingAt = now;
		const cos = Math.abs(Math.cos(cameraAngle)),
			sin = Math.abs(Math.sin(cameraAngle));
		// Rotation-invariant fit; stops zoom pumping in corners.
		const diagonal = Math.hypot(maxX - minX, maxZ - minZ);
		const boundsWidth = driverUp ? diagonal : (maxX - minX) * cos + (maxZ - minZ) * sin;
		const boundsHeight = driverUp ? diagonal : (maxX - minX) * sin + (maxZ - minZ) * cos;
		const edgeRoom = Math.min(88, Math.max(48, Math.min(width, height) * 0.13));
		const fitScale = Math.min(
			Math.max(1, width - 2 * edgeRoom) / Math.max(boundsWidth, 80),
			Math.max(1, height - 2 * edgeRoom) / Math.max(boundsHeight, 80),
		);
		const scale = fitScale * zoom;
		mapProjection = { cx, cz, scale, fitScale, width, height, angle: cameraAngle };
		const point = (c: Point): [number, number] => {
			const [sx, sy] = rotate(c.x - cx, depth(c) - cz, cameraAngle);
			return [width / 2 + sx * scale, height / 2 + sy * scale];
		};
		const layerXF = `translate(${width / 2} ${height / 2}) rotate(${(cameraAngle * 180) / Math.PI}) scale(${scale}) translate(${-cx} ${-cz})`;
		const learnLayer = element<SVGGElement>('trackLearnLayer');
		learnLayer.setAttribute('transform', layerXF);
		path.setAttribute('transform', layerXF);
		const outlineOn = !!(trackRibbons.length && latest?.settings.drawTrackOutline);
		// Trails are a separate subtle underlay when corridor is on — not a second red stack.
		path.setAttribute(
			'opacity',
			hasAlert ? '.12' : outlineOn ? (elevated ? '.28' : '.18') : elevated ? '.65' : '.34',
		);
		// Pipeline C: paint last-good only on rAF — never Moore/learn here.
		// Phase E: optional bake overlay under SVG; never hide live fill/edge.
		const colour =
			(latest?.settings.trackColour || '').trim() || 'var(--map-label)';
		if (outlineOn && cachedRoadSilhouette) {
			const { fillEl, edgeEl } = ensureRoadPaths(learnLayer, colour);
			fillEl.setAttribute('fill', colour);
			if (fillEl.getAttribute('d') !== cachedRoadSilhouette.fill)
				fillEl.setAttribute('d', cachedRoadSilhouette.fill);
			if (cachedRoadSilhouette.edge && edgeEl.getAttribute('d') !== cachedRoadSilhouette.edge)
				edgeEl.setAttribute('d', cachedRoadSilhouette.edge);
		}
		if (outlineOn && !elevated && heldBake && bakeOverlayReady(heldBake, { bakeReady: true })) {
			ensureBakeOverlay(learnLayer, colour, heldBake);
		} else {
			learnLayer.querySelector('[data-road=bake]')?.remove();
			learnLayer.querySelector('defs[data-road=bake-defs]')?.remove();
		}
		ensureMapPaintOrder();
		// Outline off with no last-good: leave layer alone (never clear mid-race).
		if (now - lastTrackRender > 250 || lastTrackRender === 0) {
			path.replaceChildren();
			for (const [slot, h] of trackSamples) {
				if (h.length < 2) continue;
				const d = h
					.map((v, i) => `${i ? 'L' : 'M'}${v.x.toFixed(1)},${depth(v).toFixed(1)}`)
					.join(' ');
				path.append(
					node('path', {
						d,
						fill: 'none',
						// Corridor on: cool muted strokes (not red) so road fill owns the look.
						stroke: outlineOn
							? ['#6a7a88', '#5c6e6a', '#7a7360', '#5a6578', '#6e5f72'][slot % 5]
							: ['#cc494f', '#3c8f85', '#b99b47', '#556eaa', '#a66396'][slot % 5],
						'stroke-width': outlineOn ? 0.4 : 1.25,
						'stroke-opacity': outlineOn ? '0.2' : '1',
						'vector-effect': 'non-scaling-stroke',
					}),
				);
			}
			lastTrackRender = now;
		}
		const features = element<SVGGElement>('trackFeatureLayer');
		features.replaceChildren();
		// Bottom-right of the map canvas (balances the draw-pen control). SVG layout
		// already excludes the expanded alert dock, so this stays clear of it.
		const compass = node('g', {
			transform:
				'translate(' + (width - 35) + ' ' + (height - 36) + ') rotate(' + (cameraAngle * 180) / Math.PI + ')',
			'pointer-events': 'none',
		});
		compass.append(
			node('title', {}, 'North-up map convention: game +Z points up, +X points right'),
		);
		compass.append(
			node('path', {
				d: 'M0 9 V-10 M-4 -4 L0 -10 L4 -4',
				fill: 'none',
				stroke: 'var(--map-label)',
				'stroke-width': 2,
			}),
		);
		compass.append(
			node(
				'text',
				{
					x: 0,
					y: -18,
					'text-anchor': 'middle',
					fill: 'var(--map-label)',
					'font-size': 12,
					'font-weight': 'bold',
				},
				'N',
			),
		);
		features.append(compass);
		// Bottom-right learn HUD: sessions (bake trust unit) + confidence + bakes.
		const learnHud = latest?.trackLearn;
		if (learnHud?.trackId) {
			// TrackConfidence is 0..1 only. Reject binCount-scale leaks (e.g. 16450).
			const rawConf = Number(learnHud.confidence);
			const conf =
				Number.isFinite(rawConf) && rawConf >= 0 && rawConf <= 1 ? rawConf : 0;
			const bakeKept = Math.max(0, Math.floor(Number(learnHud.bakeCount ?? 0)));
			const sessions = Math.max(0, Math.floor(Number(learnHud.sessionCount ?? 0)));
			const hud = node('g', {
				transform: 'translate(' + (width - 10) + ' ' + (height - 72) + ')',
				'pointer-events': 'none',
			});
			const hudLine = (label: string, y: number) =>
				node(
					'text',
					{
						x: 0,
						y,
						'text-anchor': 'end',
						fill: 'var(--map-label)',
						'font-size': 11,
						'font-family': 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
					},
					label,
				);
			let y = 0;
			hud.append(hudLine('sessions ' + sessions, y));
			y += 14;
			if (bakeKept > 0) {
				hud.append(hudLine('bakes ' + bakeKept, y));
				y += 14;
			}
			hud.append(
				hudLine('confidence ' + (Number.isFinite(conf) ? conf.toFixed(2) : '0.00'), y),
			);
			features.append(hud);
		}
		function featureMark(mark: SectorMark) {
			// Place tick ends in world asphalt space (full strip), then project —
			// heading is travel atan2(dx,dz); left perp is (-tz, tx).
			const half = Math.max(ASPHALT_STRIP_MIN * 0.5, mark.halfWidth || ASPHALT_STRIP_MIN * 0.5);
			const tx = Math.sin(mark.heading);
			const tz = Math.cos(mark.heading);
			const px = -tz;
			const pz = tx;
			const [x1, y1] = point({ x: mark.x - px * half, z: mark.z - pz * half });
			const [x2, y2] = point({ x: mark.x + px * half, z: mark.z + pz * half });
			const [fx, fy] = point({ x: mark.x, z: mark.z });
			const tick = (stroke: string, strokeWidth: number) =>
				node('line', {
					x1,
					y1,
					x2,
					y2,
					stroke,
					'stroke-width': strokeWidth,
					'stroke-linecap': 'round',
					'data-sector-track': mark.trackId,
					'data-sector-index': String(mark.sectorIndex),
					'data-sector-kind': mark.kind,
				});
			features.append(tick('var(--map-canvas)', 5));
			features.append(tick(mark.color, 2.5));
			features.append(
				node(
					'text',
					{
						x: fx + 12,
						y: fy - 8,
						fill: mark.color,
						'font-size': 11,
						'font-weight': 'bold',
						stroke: 'var(--map-canvas)',
						'stroke-width': 3,
						'paint-order': 'stroke',
						'data-sector-track': mark.trackId,
						'data-sector-index': String(mark.sectorIndex),
						'data-sector-kind': mark.kind,
					},
					mark.label,
				),
			);
		}
		refreshSectorMarks();
		for (const mark of sectorMarks) featureMark(mark);
		// Markers: real telemetry only. Update last-real on valid sample; hold when sparse. No invent lerp.
		const liveSlots = new Set<number>();
		for (const c of cars) {
			if (!Number.isFinite(c.x) || !Number.isFinite(c.z)) continue;
			liveSlots.add(c.slot);
			lastRealPose.set(c.slot, {
				x: c.x,
				z: c.z,
				heading: carHeadings.get(c.slot) || 0,
			});
		}
		for (const slot of [...lastRealPose.keys()]) {
			if (!liveSlots.has(slot) && !cars.some((c) => c.slot === slot)) lastRealPose.delete(slot);
		}
		for (const c of cars) {
			const pose =
				Number.isFinite(c.x) && Number.isFinite(c.z)
					? lastRealPose.get(c.slot)
					: lastRealPose.get(c.slot);
			if (!pose) continue;
			const [x, y] = point({ x: pose.x, y: c.y, z: pose.z });
			const heading = pose.heading;
			const local = isLocalDriver(c),
				medic = !local && medicSlots.has(c.slot),
				special = local || medic,
				color = local
					? '#59b7ff'
					: medic
						? medicFill
						: c.state === 'alert'
							? '#f85e63'
							: c.state === 'caution'
								? '#ffc66e'
								: c.state === 'out'
									? '#606769'
									: '#45d4ac';
			if (c.state === 'alert' || special) {
				markers.append(
					node('circle', {
						cx: x,
						cy: y,
						r: special ? 28 : 21,
						fill: color,
						opacity: special ? 0.28 : 0.2,
					}),
				);
			}
			if (c.slot === followedSlot) {
				markers.append(
					node('circle', { cx: x, cy: y, r: 25, fill: 'none', class: 'followed-driver-ring' }),
				);
			}
			const marker = node('path', {
				d: elevated
					? wireframe(c, x, y)
					: special
						? 'M-8 -13 Q-8 -16 -5 -16 H5 Q8 -16 8 -13 V12 Q8 15 5 15 H-5 Q-8 15 -8 12 Z M-9 -7 H9 M-9 8 H9 M-11 -9 V-3 M11 -9 V-3 M-11 7 V12 M11 7 V12'
						: 'M0 -11 L-7 8 L0 4 L7 8 Z',
				transform: elevated
					? ''
					: `translate(${x} ${y}) rotate(${heading + (cameraAngle * 180) / Math.PI})`,
				fill: elevated ? 'none' : color,
				stroke: elevated ? color : '#fff',
				'stroke-width':
					special || c.slot === selectedSlot || c.slot === followedSlot ? 2.3 : 1,
				'stroke-linejoin': 'round',
			});
			const opacity =
				hasAlert &&
				!special &&
				c.state !== 'alert' &&
				c.slot !== selectedSlot &&
				c.slot !== followedSlot
					? 0.28
					: 1;
			marker.setAttribute('opacity', String(opacity));
			markers.append(marker);
			if (elevated || special) {
				const dot = node('path', {
					d: elevated
						? wireframe(c, x, y, true)
						: 'M-2.5 -11a2.5,2.5 0 1,0 5,0a2.5,2.5 0 1,0 -5,0Z',
					transform: elevated
						? ''
						: 'translate(' +
							x +
							' ' +
							y +
							') rotate(' +
							(heading + (cameraAngle * 180) / Math.PI) +
							')',
					fill: '#fff',
					stroke: '#163a50',
					'stroke-width': 1,
					'pointer-events': 'none',
					opacity,
				});
				markers.append(dot);
			}
			if (special) {
				const cross = node('g', {
					transform: elevated
						? 'translate(' + (x - 24) + ' ' + (y - 24) + ')'
						: 'translate(' +
							x +
							' ' +
							y +
							') rotate(' +
							(heading + (cameraAngle * 180) / Math.PI) +
							')',
					'pointer-events': 'none',
				});
				cross.append(
					node('path', {
						d: 'M-4 0 H4 M0 -4 V4',
						fill: 'none',
						stroke: '#fff',
						'stroke-width': 2.5,
					}),
				);
				if (elevated)
					cross.prepend(
						node('circle', {
							r: 8,
							fill: local ? '#1467a5' : medicElevated,
							stroke: '#fff',
						}),
					);
				markers.append(cross);
			}
			const nearRight = x > width - 110;
			const label = node(
				'text',
				{
					x: x + (nearRight ? (special ? -20 : -10) : special ? 20 : 10),
					y: y + 4,
					'text-anchor': nearRight ? 'end' : 'start',
					fill: local ? '#83ceff' : medic ? medicLabel : 'var(--map-label)',
					'font-size': special ? 12 : 11,
					'font-weight': special ? 'bold' : 'normal',
					'paint-order': 'stroke',
					stroke: 'var(--map-canvas)',
					'stroke-width': 3,
					'font-family': 'Segoe UI,Arial',
					opacity,
				},
				`${c.place || '-'} ${c.name}${local ? ' (You)' : medic ? ' (Medic)' : ''}`,
			);
			markers.append(label);
			marker.append(
				node(
					'title',
					{},
					`${c.name} | ${displaySpeed(c.speed, speedUnit)} ${speedUnit} | ${c.health}% health | ${c.state}${medic ? ' | Medic' : ''}`,
				),
			);
			marker.addEventListener('click', () => {
				selectedSlot = c.slot;
				redrawMap();
			});
		}
		// Keep markers/labels above road fill + bake tint every frame.
		ensureMapPaintOrder();
	}

	function redrawMap() {
		mapDraw(presentedCars(latest?.cars || []));
	}
	function updateZoomControls(value: number) {
		zoom = value;
		zoomFit.disabled =
			zoom === 1 && !viewCenter && followedSlot === null && !(driverUp && driverCentered);
	}
	function pointerPoint(event: MouseEvent) {
		const bounds = mapSVG.getBoundingClientRect();
		return { x: event.clientX - bounds.left, y: event.clientY - bounds.top };
	}
	function worldPoint(point: ScreenPoint, projection: Projection) {
		const [x, z] = rotate(
			(point.x - projection.width / 2) / projection.scale,
			(point.y - projection.height / 2) / projection.scale,
			-projection.angle,
		);
		return { x: projection.cx + x, z: projection.cz + z };
	}
	function placeAnchor(anchor: Point, point: ScreenPoint, value: number, projection: Projection) {
		const scale = projection.fitScale * value;
		if (!Number.isFinite(scale) || scale <= 0) return;
		const [dx, dz] = rotate(
			(point.x - projection.width / 2) / scale,
			(point.y - projection.height / 2) / scale,
			-projection.angle,
		);
		const x = anchor.x - dx;
		const z = anchor.z - dz;
		if (!Number.isFinite(x) || !Number.isFinite(z)) return;
		viewCenter = { x, z };
		updateZoomControls(value);
	}
	function zoomAt(value: number, point: ScreenPoint) {
		const projection = mapProjection;
		if (!projection) return;
		const anchor = worldPoint(point, projection);
		if (driverUp && driverCentered && followedSlot === null) {
			updateZoomControls(value);
			redrawMap();
			return;
		}
		placeAnchor(anchor, point, value, projection);
		redrawMap();
	}
	function zoomBy(factor: number) {
		if (mapProjection)
			zoomAt(zoom * factor, { x: mapProjection.width / 2, y: mapProjection.height / 2 });
	}
	zoomIn.onclick = () => zoomBy(1.35);
	zoomOut.onclick = () => zoomBy(1 / 1.35);
	function fitTrack() {
		driverCentered = false;
		viewCenter = null;
		updateZoomControls(1);
		redrawMap();
	}
	zoomFit.onclick = () => {
		if (followedSlot !== null) {
			followedSlot = null;
			onUnfollow();
		}
		fitTrack();
	};
	updateZoomControls(1);

	const pointers = new Map<number, ScreenPoint>();
	let gesture: Gesture | null = null,
		gestureDragged = false,
		mapRedrawPending = false;
	function queueMapRedraw() {
		if (mapRedrawPending) return;
		mapRedrawPending = true;
		requestAnimationFrame(() => {
			mapRedrawPending = false;
			redrawMap();
		});
	}
	function gestureGeometry() {
		const [a, b] = pointers.values();
		return b
			? {
					point: { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 },
					distance: Math.hypot(a.x - b.x, a.y - b.y),
				}
			: { point: a, distance: 0 };
	}
	function beginGesture() {
		if (!pointers.size || !mapProjection) {
			gesture = null;
			return;
		}
		const { point, distance } = gestureGeometry();
		gesture = {
			point,
			distance,
			zoom,
			anchor: worldPoint(point, mapProjection),
			projection: mapProjection,
		};
	}
	function expandedMap() {
		return (
			document.fullscreenElement === mapSurface || mapSurface.classList.contains('map-expanded')
		);
	}
	mapSVG.addEventListener('pointerdown', (event) => {
		if (
			(!expandedMap() && event.pointerType !== 'mouse') ||
			!mapProjection ||
			event.button !== 0 ||
			pointers.size >= 2
		)
			return;
		if (!pointers.size) gestureDragged = false;
		pointers.set(event.pointerId, pointerPoint(event));
		beginGesture();
	});
	window.addEventListener(
		'pointermove',
		(event) => {
			if (!pointers.has(event.pointerId) || !gesture) return;
			pointers.set(event.pointerId, pointerPoint(event));
			const { point, distance } = gestureGeometry();
			if (
				!gestureDragged &&
				pointers.size === 1 &&
				Math.hypot(point.x - gesture.point.x, point.y - gesture.point.y) < 5
			)
				return;
			gestureDragged = true;
			driverCentered = false;
			if (followedSlot !== null) {
				followedSlot = null;
				onUnfollow();
			}
			const factor = gesture.distance > 0 ? distance / gesture.distance : 1;
			placeAnchor(gesture.anchor, point, gesture.zoom * factor, gesture.projection);
			queueMapRedraw();
		},
		{ signal },
	);
	function endGesture(event: PointerEvent) {
		if (!pointers.delete(event.pointerId)) return;
		if (pointers.size && mapProjection) {
			redrawMap();
			beginGesture();
		} else gesture = null;
	}
	window.addEventListener('pointerup', endGesture, { signal });
	window.addEventListener('pointercancel', endGesture, { signal });
	mapSVG.addEventListener(
		'click',
		(event) => {
			if (gestureDragged) {
				event.stopPropagation();
				gestureDragged = false;
			}
		},
		true,
	);
	mapSVG.addEventListener(
		'wheel',
		(event) => {
			if (!expandedMap() || !mapProjection) return;
			event.preventDefault();
			zoomAt(zoom * (event.deltaY < 0 ? 1.2 : 1 / 1.2), pointerPoint(event));
		},
		{ passive: false },
	);
	const fullscreenToggle = element<HTMLButtonElement>('mapTrueFullscreen');
	mapFull.onclick = () => {
		mapSurface.classList.add('map-expanded');
		document.body.classList.add('map-open');
		mapExit.focus();
		redrawMap();
	};
	fullscreenToggle.disabled = !document.fullscreenEnabled;
	fullscreenToggle.onclick = async () => {
		try {
			if (document.fullscreenElement === mapSurface) await document.exitFullscreen();
			else await mapSurface.requestFullscreen();
		} catch {
			fullscreenToggle.disabled = true;
		}
	};
	async function exitMap() {
		if (document.fullscreenElement === mapSurface) await document.exitFullscreen();
		mapSurface.classList.remove('map-expanded');
		document.body.classList.remove('map-open');
		mapFull.focus();
		redrawMap();
	}
	mapExit.onclick = exitMap;
	document.addEventListener(
		'fullscreenchange',
		() => {
			fullscreenToggle.setAttribute(
				'aria-pressed',
				String(document.fullscreenElement === mapSurface),
			);
			redrawMap();
		},
		{ signal },
	);
	document.addEventListener(
		'keydown',
		(event) => {
			if (
				event.key === 'Escape' &&
				mapSurface.classList.contains('map-expanded') &&
				!document.querySelector('[data-scope=dialog][data-state=open][data-part=content]')
			)
				exitMap();
		},
		{ signal },
	);
	const observer = new ResizeObserver(redrawMap);
	observer.observe(mapSVG);

	return {
		update(snapshot: TelemetrySnapshot, dismissed: ReadonlySet<string>, unit: SpeedUnit = 'km/h') {
			speedUnit = unit;
			if (latest && (latest.mode !== snapshot.mode || latest.raceEpoch !== snapshot.raceEpoch))
				resetMapHistory();
			if (
				latest?.settings.drawTrackOutline !== snapshot.settings.drawTrackOutline ||
				(latest?.settings.trackColour || '') !== (snapshot.settings.trackColour || '')
			)
				lastTrackRender = 0;
			const learn = snapshot.trackLearn;
			const learnTrackId = learn?.trackId || '';
			if (
				learn?.bakeDataUrl &&
				learn.bakeReady &&
				Number.isFinite(learn.bakeMinX) &&
				Number.isFinite(learn.bakeMaxX) &&
				Number.isFinite(learn.bakeMinZ) &&
				Number.isFinite(learn.bakeMaxZ)
			) {
				heldBake = {
					trackId: learnTrackId,
					revision: learn.revision,
					confidence: learn.confidence ?? 0,
					sessions: learn.sessionCount,
					minX: learn.bakeMinX as number,
					maxX: learn.bakeMaxX as number,
					minZ: learn.bakeMinZ as number,
					maxZ: learn.bakeMaxZ as number,
					src: learn.bakeDataUrl,
				};
			}
			if (learn && learn.ribbons && learn.ribbons.length && learn.revision !== trackLearnRevision) {
				const next = learn.ribbons
					.filter((r) => r.points?.length >= 2)
					.map((r) => ({
						points: r.points.map((p) => ({ x: p.x, y: p.y, z: p.z })),
						closed: !!r.closed,
						width: r.width || 9,
					}));
				trackLearnRevision = learn.revision;
				heldTrackLearn = { trackId: learnTrackId, revision: learn.revision, ribbons: next };
				void ackTrackLearnRevision(learn.revision);
				const fp = ribbonPaintFingerprint(next);
				if (fp !== paintedRibbonFp) {
					trackRibbons = next;
					paintedRibbonFp = fp;
					// Don't force trail rebuild on road swap — that was jumpy.
					scheduleRoadBuild();
				} else {
					// Quiet absorb — keep last-good silhouette on screen.
					cachedRibbonRev = trackLearnRevision;
				}
			} else if (learn?.ribbons?.length && !trackRibbons.length) {
				trackRibbons = learn.ribbons
					.filter((r) => r.points?.length >= 2)
					.map((r) => ({
						points: r.points.map((p) => ({ x: p.x, y: p.y, z: p.z })),
						closed: !!r.closed,
						width: r.width || 9,
					}));
				trackLearnRevision = learn.revision;
				heldTrackLearn = {
					trackId: learnTrackId,
					revision: learn.revision,
					ribbons: trackRibbons,
				};
				void ackTrackLearnRevision(learn.revision);
				paintedRibbonFp = ribbonPaintFingerprint(trackRibbons);
				cachedRibbonRev = -1;
				scheduleRoadBuild();
			} else if (
				learn &&
				!learn.ribbons?.length &&
				heldTrackLearn &&
				heldTrackLearn.trackId === learnTrackId &&
				heldTrackLearn.revision === learn.revision
			) {
				// Stage 2 lite: payload omitted; reuse held last-good.
				if (!trackRibbons.length) {
					trackRibbons = heldTrackLearn.ribbons;
					trackLearnRevision = heldTrackLearn.revision;
					paintedRibbonFp = ribbonPaintFingerprint(trackRibbons);
					cachedRibbonRev = -1;
					scheduleRoadBuild();
				} else {
					trackLearnRevision = learn.revision;
				}
				void ackTrackLearnRevision(learn.revision);
			} else if (learn && learn.trackId !== latest?.trackLearn?.trackId) {
				// New track: drop old road + sectors immediately (never-clear is same-track only).
				trackRibbons = [];
				trackLearnRevision = -1;
				heldTrackLearn = null;
				resetSectorState();
				clearTrackRoadPaint();
				lastTrackRender = 0;
			}
			latest = snapshot;
			unrecoverable = dismissed;
			medicSlots = new Set(snapshot.medics ?? []);
			hydrateSectorsFromLearn(learn);
			refreshSectorMarks();
			redrawMap();
		},
		follow(slot: number | null) {
			followedSlot = slot;
			updateZoomControls(zoom);
			if (slot === null) fitTrack();
			else redrawMap();
		},
		setDriverUp(value: boolean) {
			driverUp = value;
			driverCentered = value;
			cameraReady = false;
			viewCenter = null;
			updateZoomControls(zoom);
			redrawMap();
		},
		setElevated(value: boolean) {
			if (elevated === value) return;
			elevated = value;
			trackBounds = null;
			lastTrackRender = 0;
			viewCenter = null;
			driverCentered = driverUp;
			cameraReady = false;
			updateZoomControls(1);
			redrawMap();
		},
		focusIncident(slot: number) {
			const cars = mapCars(latest?.cars ?? []);
			const target = cars.find((car) => car.slot === slot);
			if (!target || !mapProjection) return;
			const local = cars.find(isLocalDriver) ?? target;
			const { width, height, fitScale } = mapProjection;
			const [spanX, spanZ] = rotate(target.x - local.x, depth(target) - depth(local), cameraAngle);
			followedSlot = null;
			onUnfollow();
			selectedSlot = slot;
			driverCentered = false;
			viewCenter = { x: (target.x + local.x) / 2, z: (depth(target) + depth(local)) / 2 };
			updateZoomControls(
				Math.min(
					(width * 0.65) / Math.max(Math.abs(spanX), 1) / fitScale,
					(height * 0.55) / Math.max(Math.abs(spanZ), 1) / fitScale,
				),
			);
			redrawMap();
		},
		destroy() {
			if (cameraFrame !== null) cancelAnimationFrame(cameraFrame);
			listeners.abort();
			observer.disconnect();
			document.body.classList.remove('map-open');
		},
	};
}
