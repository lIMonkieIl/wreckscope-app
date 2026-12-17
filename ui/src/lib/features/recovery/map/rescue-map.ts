import {
	exteriorOutlineFromFills,
	ribbonFilledPath,
	ribbonUnionFill,
} from './track-outline';
import { bakeOverlayReady, bakeTintColour, type TrackBakeMeta } from './track-bake';
import {
	CLOSED_LAP_TICK_HALF,
	buildSectorMarks,
	pathFromPoints,
	type FinishAnchor,
	type SectorMark,
	type SectorPath,
} from './track-sectors';
import { ackTrackLearnRevision } from '../client';
import { displaySpeed } from '../speed';
import {
	POSE_BUFFER_MAX_MS,
	fastestFromStandings,
	fieldRestFromStandings,
	isBetweenRaceMoment,
	isGamePaused,
	isLiveMapHoldMoment,
	isSessionCountdown,
	isSessionPostRace,
	isSessionPreRace,
	replayWindowMs,
	sampleAtTime,
	top3FromStandings,
	type BetweenRacePack,
	type BetweenRaceSlide,
	type ReplayCar,
	type ReplaySample,
} from '../betweenRace';
import {
	effectiveMedicSlots,
	type RaceDetails,
	type RecoveryCar,
	type SpeedUnit,
	type TelemetrySnapshot,
} from '../telemetry';
import {
	MARKER_BODY_SIZE,
	MARKER_OVERLAY_SIZE,
	MEDIC_MARKER_COLOUR,
	PLACE_MARKER_COLOURS,
	appendMarkerBody,
	getMarkerEntry,
	medicCrossPath,
	medicCrossStrokeWidth,
	normalizeMarkerOpacityPct,
	normalizeMarkerOverlayOffset,
	normalizeMarkerSizePct,
	normalizeMarkerStyle,
	racerPlaceDy,
} from './map-markers';

type Point = { x: number; y?: number; z: number };

type PoseBufferSample = ReplaySample & {
	place: number;
	name: string;
	carId?: string;
	carName?: string;
	best?: number | null;
};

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
export function mountRescueMap(
	root: HTMLElement,
	onUnfollow: () => void,
	onBetweenRacePack?: (pack: BetweenRacePack | null) => void,
) {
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
	// Medic labels; body fill comes from settings.medicColour (self + others).
	const medicLabel = '#8fe8df';
	/** Fixed race places 1–3; P4+ use settings fieldColour. */
	const PLACE_COLOURS = PLACE_MARKER_COLOURS;
	const FIELD_TRAIL_SHADES = [
		'#3aa890',
		'#4a7a9a',
		'#8a6a4a',
		'#6a5a8a',
		'#5a8a6a',
		'#8a5a6a',
		'#4a8a8a',
		'#7a7a4a',
	] as const;
	function settingsHex(value: string | undefined, fallback: string) {
		const v = (value || '').trim();
		return /^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$/.test(v) ? v : fallback;
	}
	/** Solid #RRGGBB for paints that ignore alpha (car bodies, trails). */
	function hexRgb(value: string) {
		const m = value.trim().match(/^#([0-9a-fA-F]{6})/);
		return m ? `#${m[1]}` : value;
	}
	function hexAlpha(value: string, fallback = 1) {
		const m = value.trim().match(/^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})$/);
		if (!m) return fallback;
		return parseInt(m[1], 16) / 255;
	}
	/** Paint colour with alpha wired through (settings hex may be #RRGGBBAA). */
	function paintOf(value: string, fallbackRgb: string): { rgb: string; a: number } {
		const hex = settingsHex(value, fallbackRgb);
		return { rgb: hexRgb(hex), a: hexAlpha(hex, 1) };
	}
	function placePaint(place: number, field: string): { rgb: string; a: number } {
		if (place >= 1 && place <= 3) return { rgb: PLACE_COLOURS[place - 1], a: 1 };
		return paintOf(field, '#45d4ac');
	}
	function trailShadeForSlot(slot: number, place: number, field: string): { rgb: string; a: number } {
		if (place >= 1 && place <= 3) return { rgb: PLACE_COLOURS[place - 1], a: 1 };
		const fieldPaint = paintOf(field, '#45d4ac');
		// Stable shade keeps field alpha so opacity slider applies to P4+ trails.
		const shade = FIELD_TRAIL_SHADES[slot % FIELD_TRAIL_SHADES.length];
		return shade ? { rgb: shade, a: fieldPaint.a } : fieldPaint;
	}
	function clearLearnPaint(learnLayer: SVGGElement) {
		learnLayer.querySelector('[data-road=bake]')?.remove();
		learnLayer.querySelector('[data-road=fill]')?.remove();
		learnLayer.querySelector('[data-road=edge]')?.remove();
		learnLayer.querySelector('defs[data-road=bake-defs]')?.remove();
	}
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
	let driverUp = false; // north-up default; settings.mapDriverUp may override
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
	/** Last real telemetry pose per slot — current sample only; dropped pose clears (no freeze). */
	const lastRealPose = new Map<number, { x: number; z: number; heading: number }>();
	const carHeadings = new Map<number, number>(),
		lapState = new Map<number, { lap: number }>(),
		lapTrace = new Map<number, Point[]>(),
		/** Rolling last ~30s of race-time poses for between-race replay. */
		racePoseBuffer = new Map<number, PoseBufferSample[]>();
	let lastPoseBufferPush = 0;
	/** Last live cars — hold on pause / brief feed gaps so the map doesn’t blank. */
	let heldMapCars: RecoveryCar[] = [];
	/** Latch: stay out of slides until we leave pause (race blob may age out). */
	let pauseHold = false;
	/** Frozen between-race pack; drives slideshow map paint until next race. */
	let betweenRacePack: BetweenRacePack | null = null;
	let betweenRaceSlide: BetweenRaceSlide | null = null;
	let replayRaf: number | null = null;
	let replayStartedAt = 0;
	/** When true, mapDraw paints supplied cars/trails without mutating live sample history. */
	let replayPaint = false;
	let replayTrailsSeeded = false;
	/** Sector / finish marks from driven closedLap only (ribbons = road). */
	let sectorMarks: SectorMark[] = [];
	let sectorPathKey = '';
	/** True lap-count / timing line from lap++ (not race grid). */
	let finishAnchor: FinishAnchor | null = null;
	/** Race start = front-row grid cars (not slow-cluster). */
	let raceStartAnchor: FinishAnchor | null = null;
	let raceStartArmed = false;
	/**
	 * Old stable: freeze driven closedLap after first good lap++.
	 * Refresh Pino fracs only — never rebind onto learn ribbons.
	 */
	let closedLap: SectorPath | null = null;
	let zoom = 1,
		viewCenter: Point | null = null,
		mapProjection: Projection | null = null;
	const mapSurface = element<HTMLElement>('mapSurface'),
		mapSVG = element<SVGSVGElement>('map');
	/**
	 * Map markers: live pose + ParticipantStatus racing/finished/DNF (2–8).
	 * Health 0 stays when status still says racing (dead/disabled). Dropped pose = off map.
	 * Settings hideWreckedCars / hideFinishedRacers (default show).
	 */
	function mapCars(cars: RecoveryCar[]) {
		const hideWrecked = !!latest?.settings.hideWreckedCars;
		const hideFinished = !!latest?.settings.hideFinishedRacers;
		return cars.filter((c) => {
			if (!Number.isFinite(c.x) || !Number.isFinite(c.z)) return false;
			const s = c.status;
			if (s === 2) {
				if (c.health === 0) return !hideWrecked;
				return true;
			}
			if (s === 3) return !hideFinished;
			if (s >= 4 && s <= 8) return !hideWrecked;
			// Pre-green / lobby / pose: keep markers so the map isn’t blank on the grid.
			if (s === 1 || s === 9) return true;
			return false;
		});
	}
	/** Race-start / lap helpers — racing + health only (track-learn exclusions unchanged). */
	function racingAliveCars(cars: RecoveryCar[]) {
		return cars.filter(
			(c) => c.status === 2 && c.health !== 0 && Number.isFinite(c.x) && Number.isFinite(c.z),
		);
	}
	function isLocalDriver(c: RecoveryCar) {
		return latest?.localSlot === c.slot;
	}
	/** Finished (3) vs DNF/elim/wrecked (4–8) or health-0 while still STATUS_RACING. */
	function mapOutKind(c: RecoveryCar): 'finished' | 'dnf' | null {
		if (c.status === 3) return 'finished';
		if ((c.status >= 4 && c.status <= 8) || (c.status === 2 && c.health === 0)) return 'dnf';
		return null;
	}
	function appendDnfCross(parent: SVGElement, doc: Document = document) {
		const g = doc.createElementNS('http://www.w3.org/2000/svg', 'g');
		g.setAttribute('pointer-events', 'none');
		const mk = (stroke: string, width: number) => {
			const p = doc.createElementNS('http://www.w3.org/2000/svg', 'path');
			p.setAttribute('d', 'M -5.5 -5.5 L 5.5 5.5 M 5.5 -5.5 L -5.5 5.5');
			p.setAttribute('fill', 'none');
			p.setAttribute('stroke', stroke);
			p.setAttribute('stroke-width', String(width));
			p.setAttribute('stroke-linecap', 'round');
			g.appendChild(p);
		};
		mk('#163a50', 3.4);
		mk('#ececec', 1.7);
		parent.appendChild(g);
	}
	function statusTitleBit(c: RecoveryCar, outKind: 'finished' | 'dnf' | null): string {
		if (outKind === 'finished') return ' | Finished';
		if (c.status === 8 || (c.status === 2 && c.health === 0)) return ' | Wrecked';
		if (outKind === 'dnf') return ' | DNF';
		return '';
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
	function stopReplayLoop() {
		if (replayRaf !== null) {
			cancelAnimationFrame(replayRaf);
			replayRaf = null;
		}
		replayPaint = false;
	}
	function clearBetweenRace(notify = true) {
		const had = !!betweenRacePack || !!betweenRaceSlide;
		stopReplayLoop();
		betweenRacePack = null;
		betweenRaceSlide = null;
		replayTrailsSeeded = false;
		// notify=false when dashboard is already resetting (avoids onBetweenRacePack recursion).
		if (notify && had) onBetweenRacePack?.(null);
	}
	function pushRacePoseBuffer(cars: RecoveryCar[]) {
		const now = performance.now();
		if (now - lastPoseBufferPush < 80) return;
		lastPoseBufferPush = now;
		const cutoff = now - POSE_BUFFER_MAX_MS;
		for (const c of cars) {
			if (!Number.isFinite(c.x) || !Number.isFinite(c.z)) continue;
			let arr = racePoseBuffer.get(c.slot) || [];
			arr.push({
				t: now,
				x: c.x,
				y: c.y,
				z: c.z,
				heading: carHeadings.get(c.slot) || 0,
				place: c.place || 0,
				name: c.name || `Car ${c.slot + 1}`,
				carId: c.carId,
				carName: c.carName,
				best: c.best,
			});
			while (arr.length && arr[0].t < cutoff) arr.shift();
			if (arr.length > 1800) arr = arr.slice(arr.length - 1800);
			racePoseBuffer.set(c.slot, arr);
		}
	}
	function freezeBetweenRacePack(snapshot: TelemetrySnapshot): BetweenRacePack | null {
		const standings = snapshot.standings?.length ? snapshot.standings : snapshot.cars;
		const now = performance.now();
		const windowMs = replayWindowMs(snapshot.settings);
		const windowStart = now - windowMs;
		const replay: ReplayCar[] = [];
		let replayDurationMs = 0;
		for (const [slot, buf] of racePoseBuffer) {
			const kept = buf.filter((s) => s.t >= windowStart);
			if (kept.length < 2) continue;
			// Shared timeline: t=0 is the start of the frozen window for every car.
			const samples: ReplaySample[] = kept.map((s) => ({
				t: s.t - windowStart,
				x: s.x,
				y: s.y,
				z: s.z,
				heading: s.heading,
			}));
			const last = kept[kept.length - 1];
			replayDurationMs = Math.max(replayDurationMs, samples[samples.length - 1].t);
			replay.push({
				slot,
				place: last.place,
				name: last.name,
				carId: last.carId,
				carName: last.carName,
				best: last.best,
				samples,
			});
		}
		replay.sort((a, b) => (a.place || 999) - (b.place || 999) || a.slot - b.slot);
		const top3 = top3FromStandings(standings);
		const fieldRest = fieldRestFromStandings(standings);
		const fastest = fastestFromStandings(standings);
		const pack: BetweenRacePack = {
			raceEpoch: snapshot.raceEpoch,
			track: snapshot.race?.track || snapshot.trackLearn?.trackName,
			trackId: snapshot.race?.trackId || snapshot.trackLearn?.trackId,
			replay,
			replayDurationMs: Math.min(windowMs, Math.max(replayDurationMs, 1)),
			top3,
			fieldRest,
			fastest:
				fastest != null && fastest.best != null && fastest.best > 0 ? fastest : null,
			standings: standings.map((s) => ({ ...s })),
			race: snapshot.race ? { ...snapshot.race } : null,
		};
		// Always freeze a pack shell so cycle slides (screenshots/collage/game art)
		// can still run when replay/results have no data.
		return pack;
	}
	function enterBetweenRace(snapshot: TelemetrySnapshot) {
		if (!isBetweenRaceMoment(snapshot)) return;
		const pack = freezeBetweenRacePack(snapshot);
		if (!pack) return;
		betweenRacePack = pack;
		// Dashboard picks first non-empty slide (skip empty replay/results).
		betweenRaceSlide = null;
		stopReplayLoop();
		onBetweenRacePack?.(pack);
	}
	function startReplayLoop() {
		stopReplayLoop();
		if (!betweenRacePack) return;
		replayStartedAt = performance.now();
		const tick = () => {
			if (!betweenRacePack || !betweenRaceSlide) return;
			redrawMap();
			replayRaf = requestAnimationFrame(tick);
		};
		replayRaf = requestAnimationFrame(tick);
	}
	function setBetweenRaceSlide(slide: BetweenRaceSlide | null) {
		betweenRaceSlide = slide;
		replayTrailsSeeded = false;
		if (!betweenRacePack || !slide) {
			stopReplayLoop();
			redrawMap();
			return;
		}
		if (slide === 'replay') {
			replayStartedAt = performance.now();
			if (replayRaf === null) startReplayLoop();
			else redrawMap();
			return;
		}
		// Podium: one static map frame under the HTML card.
		stopReplayLoop();
		redrawMap();
	}
	function resetMapHistory() {
		trackSamples.clear();
		// Keep learned ribbons + closedLap/finish across race epoch (LearnStoreID).
		carHeadings.clear();
		lapState.clear();
		lapTrace.clear();
		racePoseBuffer.clear();
		lastPoseBufferPush = 0;
		heldMapCars = [];
		pauseHold = false;
		clearBetweenRace();
		// New race → re-arm front-row grid capture (finish/closedLap stay).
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
		// Re-paint marks with same closedLap (Pino fracs may change next race).
		refreshSectorMarks(true);
	}
	function resetSectorState() {
		sectorMarks = [];
		sectorPathKey = '';
		finishAnchor = null;
		raceStartAnchor = null;
		raceStartArmed = false;
		closedLap = null;
	}
	function raceFracKey(race?: RaceDetails | null): string {
		if (!race) return '';
		return [race.sectorCount ?? 0, race.sectorFract1 ?? '', race.sectorFract2 ?? ''].join(':');
	}
	/**
	 * Finish pose only from learn — never hydrate ribbon sectorPath for paint.
	 * ClosedLap must come from a driven lapTrace this session (or later persist).
	 */
	function hydrateSectorsFromLearn(learn: TelemetrySnapshot['trackLearn']) {
		if (!learn?.trackId) return;
		if (finishAnchor || closedLap) return;
		if (
			!learn.sectorHasFinish ||
			!Number.isFinite(learn.sectorFinishX) ||
			!Number.isFinite(learn.sectorFinishZ) ||
			!Number.isFinite(learn.sectorFinishHeading)
		) {
			return;
		}
		finishAnchor = {
			x: learn.sectorFinishX as number,
			z: learn.sectorFinishZ as number,
			heading: learn.sectorFinishHeading as number,
		};
		// No marks until closedLap exists — finish alone is not enough for fracs.
		refreshSectorMarks(true);
	}
	function refreshSectorMarks(force = false) {
		const trackId = latest?.trackLearn?.trackId || heldTrackLearn?.trackId || '';
		const fracs = raceFracKey(latest?.race);
		const key = [
			'closedLap',
			trackId,
			fracs,
			closedLap
				? `${closedLap.length.toFixed(1)}:${closedLap.points.length}`
				: '',
			finishAnchor
				? [
						finishAnchor.x.toFixed(1),
						finishAnchor.z.toFixed(1),
						(finishAnchor.heading as number)?.toFixed?.(3) ?? '',
					].join(':')
				: '',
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
		// START can paint before closedLap; finish/sectors need the driven lap.
		if (!closedLap || !finishAnchor) {
			sectorMarks = raceStartAnchor
				? buildSectorMarks(trackId, null, latest?.race, null, raceStartAnchor)
				: [];
			return;
		}
		sectorMarks = buildSectorMarks(
			trackId,
			closedLap,
			latest?.race,
			finishAnchor,
			raceStartAnchor,
		);
	}
	/**
	 * True finish + closedLap from driven lapTrace on lap++ (old stable).
	 * First good capture wins — never upgrade onto ribbons.
	 */
	function captureClosedLap(c: RecoveryCar, pos: Point, trace: Point[]) {
		if (closedLap && finishAnchor) return;
		if (trace.length <= 35) return;
		const distances = [0];
		for (let i = 1; i < trace.length; i++) {
			distances.push(
				distances[i - 1] +
					Math.hypot(trace[i].x - trace[i - 1].x, trace[i].z - trace[i - 1].z),
			);
		}
		const length = distances.at(-1) ?? 0;
		if (
			!(length > 100) ||
			Math.hypot(trace[0].x - pos.x, trace[0].z - pos.z) >= Math.min(60, length * 0.05)
		) {
			return;
		}
		const prev = trace.length >= 2 ? trace[trace.length - 1] : trace[0];
		let heading: number | undefined;
		if (prev && Math.hypot(pos.x - prev.x, pos.z - prev.z) > 0.5) {
			heading = Math.atan2(pos.x - prev.x, pos.z - prev.z);
		} else {
			const deg = carHeadings.get(c.slot);
			if (Number.isFinite(deg)) heading = ((deg as number) * Math.PI) / 180;
		}
		if (!Number.isFinite(heading)) return;
		const path = pathFromPoints(trace.slice(), CLOSED_LAP_TICK_HALF * 2, true, 0);
		if (!path || path.points.length < 16) return;
		finishAnchor = { x: pos.x, z: pos.z, heading };
		closedLap = path;
		refreshSectorMarks(true);
	}
	/** Countdown / pre-race / racing — learn the start grid before green. */
	function canCaptureRaceStart(): boolean {
		if (latest?.sessionRacing) return true;
		if (isSessionCountdown(latest?.race) || isSessionPreRace(latest?.race)) return true;
		if (latest?.race && (latest.cars?.length ?? 0) > 0 && !isBetweenRaceMoment(latest))
			return true;
		return false;
	}
	/**
	 * Race start = front-row grid (place 1–2), nearly stopped (pre-green or green).
	 * Hide as soon as the lead completes the first lap (Pino lap 1→2).
	 */
	function maybeCaptureRaceStart(cars: RecoveryCar[]) {
		if (raceStartAnchor || !raceStartArmed || !canCaptureRaceStart()) return;
		const gridCars = cars.filter(
			(c) =>
				Number.isFinite(c.x) &&
				Number.isFinite(c.z) &&
				Number.isFinite(c.place) &&
				c.health !== 0 &&
				(c.status === 2 || c.status === 1 || c.status === 9),
		);
		const live = gridCars.length ? gridCars : racingAliveCars(cars).filter((c) => Number.isFinite(c.place));
		// Already past first lap — never show START late.
		if (live.some((c) => (c.lap ?? 0) >= 2)) {
			raceStartArmed = false;
			return;
		}
		// Front row: race places 1 and 2 (or sole P1).
		const front = live
			.filter((c) => c.place >= 1 && c.place <= 2)
			.sort((a, b) => a.place - b.place);
		if (!front.length) return;
		// Still on grid — not rolling race pace.
		if (front.some((c) => (c.speed ?? 0) >= 18)) return;
		let sx = 0,
			sz = 0;
		for (const c of front) {
			sx += c.x;
			sz += c.z;
		}
		sx /= front.length;
		sz /= front.length;
		// Front row should sit together (reject mid-race place noise).
		let spread = 0;
		for (const c of front) spread = Math.max(spread, Math.hypot(c.x - sx, c.z - sz));
		if (spread > 22) return;
		let heading = 0;
		let nH = 0;
		for (const c of front) {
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
	/** Clear RACE START once lead (or field) completes first lap — must hide. */
	function maybeClearRaceStart(cars: RecoveryCar[]) {
		if (!raceStartAnchor) return;
		const live = racingAliveCars(cars).filter((c) => Number.isFinite(c.lap));
		if (!live.length) return;
		const lead = live.find((c) => c.place === 1);
		// Pino lap≥2 ⇒ completed ≥1 (first lap done).
		if ((lead && lead.lap >= 2) || live.some((c) => c.lap >= 2)) {
			raceStartAnchor = null;
			raceStartArmed = false;
			refreshSectorMarks(true);
		}
	}
	/** Bottom → top: road/bake → features → trails → cars (pass 2: trails above sectors, under cars). */
	function ensureMapPaintOrder() {
		const learn = element<SVGGElement>('trackLearnLayer');
		const trails = element<SVGGElement>('pathLayer');
		const features = element<SVGGElement>('trackFeatureLayer');
		const cars = element<SVGGElement>('carLayer');
		mapSVG.append(learn, features, trails, cars);
	}
	function ensureRoadPaths(learnLayer: SVGGElement, colour: string, fillOpacity: number, withEdge: boolean) {
		let fillEl = learnLayer.querySelector('[data-road=fill]') as SVGPathElement | null;
		let edgeEl = learnLayer.querySelector('[data-road=edge]') as SVGPathElement | null;
		if (!fillEl) {
			fillEl = node('path', {
				'data-road': 'fill',
				fill: colour,
				// Map cleanup pass 1: soft fill; alpha from track colour when set.
				'fill-opacity': String(fillOpacity),
				'fill-rule': 'nonzero',
				stroke: 'none',
			}) as SVGPathElement;
			learnLayer.append(fillEl);
		} else if (fillEl.parentNode !== learnLayer) {
			learnLayer.append(fillEl);
		}
		fillEl.setAttribute('fill-opacity', String(fillOpacity));
		if (!withEdge) {
			edgeEl?.remove();
			edgeEl = null;
		} else if (!edgeEl) {
			edgeEl = node('path', {
				'data-road': 'edge',
				fill: 'none',
				stroke: 'var(--map-canvas)',
				'stroke-opacity': '0.45',
				'stroke-width': '0.7',
				'stroke-linejoin': 'miter',
				'stroke-miterlimit': '2',
				'stroke-linecap': 'butt',
				'vector-effect': 'non-scaling-stroke',
			}) as SVGPathElement;
			learnLayer.append(edgeEl);
		} else {
			edgeEl.setAttribute('stroke-opacity', '0.45');
			edgeEl.setAttribute('stroke-width', '0.7');
			if (edgeEl.parentNode !== learnLayer) {
				learnLayer.append(edgeEl);
			}
		}
		// smoke15: never hide SVG for bake — always keep fill/edge paintable.
		fillEl.removeAttribute('display');
		edgeEl?.removeAttribute('display');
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
		if (!raceStartArmed && canCaptureRaceStart() && !raceStartAnchor) raceStartArmed = true;
		if (!Number.isFinite(c.x) || !Number.isFinite(c.z) || !Number.isFinite(c.lap) || c.lap < 1)
			return;
		const old = lapState.get(c.slot);
		const pos = { x: c.x, y: c.y, z: c.z };
		const trace = lapTrace.get(c.slot) || [];
		// Lap++ → freeze driven closedLap + finish (old stable; ribbons unused).
		if (old && c.lap === old.lap + 1) {
			captureClosedLap(c, pos, trace);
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

	function boundsFromHeldBake(): Bounds | null {
		if (
			!heldBake ||
			!Number.isFinite(heldBake.minX) ||
			!Number.isFinite(heldBake.maxX) ||
			!Number.isFinite(heldBake.minZ) ||
			!Number.isFinite(heldBake.maxZ)
		) {
			return null;
		}
		return {
			minX: heldBake.minX,
			maxX: heldBake.maxX,
			minZ: heldBake.minZ,
			maxZ: heldBake.maxZ,
		};
	}
	/** Pre-green / empty field: keep asphalt + start mark; don’t wipe the map. */
	function paintTrackOnlyFrame(): boolean {
		const bakeBounds = boundsFromHeldBake();
		if (!trackBounds && bakeBounds) trackBounds = bakeBounds;
		if (!trackBounds || (!cachedRoadSilhouette && !heldBake)) return false;
		const { minX, maxX, minZ, maxZ } = trackBounds;
		const width = mapSVG.clientWidth || 900,
			height = mapSVG.clientHeight || 560;
		mapSVG.setAttribute('viewBox', `0 0 ${width} ${height}`);
		const cx = viewCenter?.x ?? (minX + maxX) / 2;
		const cz = viewCenter?.z ?? (minZ + maxZ) / 2;
		const diagonal = Math.hypot(maxX - minX, maxZ - minZ);
		const edgeRoom = Math.min(88, Math.max(48, Math.min(width, height) * 0.13));
		const fitScale = Math.min(
			Math.max(1, width - 2 * edgeRoom) / Math.max(diagonal || maxX - minX, 80),
			Math.max(1, height - 2 * edgeRoom) / Math.max(diagonal || maxZ - minZ, 80),
		);
		const scale = fitScale * zoom;
		mapProjection = { cx, cz, scale, fitScale, width, height, angle: cameraAngle };
		const layerXF = `translate(${width / 2} ${height / 2}) rotate(${(cameraAngle * 180) / Math.PI}) scale(${scale}) translate(${-cx} ${-cz})`;
		const learnLayer = element<SVGGElement>('trackLearnLayer');
		const path = element<SVGGElement>('pathLayer');
		const features = element<SVGGElement>('trackFeatureLayer');
		learnLayer.setAttribute('transform', layerXF);
		path.setAttribute('transform', layerXF);
		path.replaceChildren();
		features.replaceChildren();
		const wantDraw = !!latest?.settings.drawTrackOutline;
		const learningOutline = wantDraw && !latest?.settings.hideLearningOutline;
		const trackRaw = settingsHex(latest?.settings.trackColour, '#9aa8b0e0');
		const colour = trackRaw ? hexRgb(trackRaw) : 'var(--map-label)';
		const roadOpacity = trackRaw ? hexAlpha(trackRaw, 0.88) : 0.88;
		if (wantDraw && cachedRoadSilhouette) {
			const { fillEl, edgeEl } = ensureRoadPaths(
				learnLayer,
				colour,
				1,
				learningOutline,
			);
			fillEl.setAttribute('fill', colour);
			fillEl.setAttribute('fill-opacity', '1');
			if (fillEl.getAttribute('d') !== cachedRoadSilhouette.fill)
				fillEl.setAttribute('d', cachedRoadSilhouette.fill);
			if (
				learningOutline &&
				edgeEl &&
				cachedRoadSilhouette.edge &&
				edgeEl.getAttribute('d') !== cachedRoadSilhouette.edge
			)
				edgeEl.setAttribute('d', cachedRoadSilhouette.edge);
			learnLayer.setAttribute('opacity', String(roadOpacity));
		} else if (!wantDraw) {
			clearLearnPaint(learnLayer);
			learnLayer.removeAttribute('opacity');
		} else {
			learnLayer.setAttribute('opacity', String(roadOpacity));
		}
		if (wantDraw && !elevated && heldBake && bakeOverlayReady(heldBake, { bakeReady: true })) {
			ensureBakeOverlay(learnLayer, colour, heldBake);
		}
		maybeCaptureRaceStart(presentedCars(latest?.cars || []));
		refreshSectorMarks();
		const point = (c: Point): [number, number] => {
			const [sx, sy] = rotate(c.x - cx, depth(c) - cz, cameraAngle);
			return [width / 2 + sx * scale, height / 2 + sy * scale];
		};
		const startColour = settingsHex(latest?.settings.startColour, '#5ec8ffe6');
		const finishColour = settingsHex(latest?.settings.finishColour, '#ff6268e6');
		const sectorColour = settingsHex(latest?.settings.sectorColour, '#9ca6adb3');
		for (const mark of sectorMarks) {
			const half = Math.max(3, mark.halfWidth || CLOSED_LAP_TICK_HALF);
			const tx = Math.sin(mark.heading);
			const tz = Math.cos(mark.heading);
			const px = -tz;
			const pz = tx;
			const [x1, y1] = point({ x: mark.x - px * half, z: mark.z - pz * half });
			const [x2, y2] = point({ x: mark.x + px * half, z: mark.z + pz * half });
			const [fx, fy] = point({ x: mark.x, z: mark.z });
			const markColour =
				mark.kind === 'sector'
					? sectorColour
					: mark.kind === 'start'
						? startColour
						: finishColour;
			const markRgb = hexRgb(markColour);
			const markOp = hexAlpha(markColour, 1);
			const group = node('g', {
				opacity: markOp,
				'data-sector-kind': mark.kind,
			});
			group.append(
				node('line', {
					x1,
					y1,
					x2,
					y2,
					stroke: 'var(--map-canvas)',
					'stroke-width': 5,
					'stroke-linecap': 'round',
				}),
			);
			group.append(
				node('line', {
					x1,
					y1,
					x2,
					y2,
					stroke: markRgb,
					'stroke-width': 2.5,
					'stroke-linecap': 'round',
				}),
			);
			group.append(
				node(
					'text',
					{
						x: fx + 12,
						y: fy - 8,
						fill: markRgb,
						'font-size': 11,
						'font-weight': 'bold',
						stroke: 'var(--map-canvas)',
						'stroke-width': 3,
						'paint-order': 'stroke',
					},
					mark.label,
				),
			);
			features.append(group);
		}
		ensureMapPaintOrder();
		return true;
	}
	function mapDraw(cars: RecoveryCar[]) {
		const path = element<SVGGElement>('pathLayer'),
			markers = element<SVGGElement>('carLayer');
		markers.replaceChildren();
		if (!cars.length) {
			path.replaceChildren();
			if (paintTrackOnlyFrame()) return;
			element<SVGGElement>('trackFeatureLayer').replaceChildren();
			mapProjection = null;
			lastTrackRender = 0;
			return;
		}
		const now = performance.now();
		// Pass 2i: trail retention from settings (metres → sample cap at ~1.8 m spacing).
		const trailLenRaw = Number(latest?.settings.trailLengthM);
		const trailLengthM =
			Number.isFinite(trailLenRaw) && trailLenRaw >= 200 && trailLenRaw <= 4000
				? trailLenRaw
				: 500;
		const trailSampleCap = Math.max(80, Math.min(2500, Math.round(trailLengthM / 1.8)));
		if (!replayPaint) {
			for (const c of cars) {
				if (!Number.isFinite(c.x) || !Number.isFinite(c.z)) continue;
				let h = trackSamples.get(c.slot) || [];
				const last = h[h.length - 1];
				if (last) {
					const dx = c.x - last.x,
						dz = c.z - last.z;
					if (Math.hypot(dx, dz) > 0.7)
						carHeadings.set(c.slot, (Math.atan2(dx, dz) * 180) / Math.PI);
				}
				if (!last || Math.hypot(c.x - last.x, c.z - last.z) > 1.8) {
					h.push({ x: c.x, y: c.y, z: c.z });
				}
				if (h.length > trailSampleCap) h = h.slice(h.length - trailSampleCap);
				trackSamples.set(c.slot, h);
				if (c.orientation) {
					const [qx, qy, qz, qw] = c.orientation;
					const forwardX = 2 * (qx * qz + qw * qy);
					const forwardZ = 1 - 2 * (qx * qx + qy * qy);
					const forwardY = 2 * (qy * qz - qw * qx);
					if (Math.hypot(forwardX, forwardZ) > 0.1)
						carHeadings.set(
							c.slot,
							(Math.atan2(forwardX, -depth({ x: forwardX, y: forwardY, z: forwardZ })) *
								180) /
								Math.PI,
						);
				}
				updateTrackLearning(c);
			}
			if (latest?.sessionRacing || canCaptureRaceStart()) pushRacePoseBuffer(cars);
			maybeCaptureRaceStart(cars);
			maybeClearRaceStart(cars);
		}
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
		// Master draw flag from settings only — ribbons may be omitted after ack while
		// cachedRoadSilhouette / heldTrackLearn still hold last-good asphalt.
		const wantDraw = !!latest?.settings.drawTrackOutline;
		const wantTrails = !latest?.settings.hideTrails;
		const learningOutline = wantDraw && !latest?.settings.hideLearningOutline;
		const medicPaint = paintOf(
			latest?.settings.medicColour || '',
			MEDIC_MARKER_COLOUR,
		);
		const urgentPaint = paintOf(latest?.settings.urgentColour || '', '#f85e63');
		const warningPaint = paintOf(latest?.settings.warningColour || '', '#ffc66e');
		const sectorColour = settingsHex(latest?.settings.sectorColour, '#9ca6adb3');
		const finishColour = settingsHex(latest?.settings.finishColour, '#ff6268e6');
		const startColour = settingsHex(latest?.settings.startColour, '#5ec8ffe6');
		// Pass 2i: trail opacity from settings. Apply on strokes (not only the layer)
		// so the % control always matches what you see.
		const trailPctRaw = Number(latest?.settings.trailOpacityPct);
		const trailPct =
			Number.isFinite(trailPctRaw) && trailPctRaw >= 1 && trailPctRaw <= 100
				? trailPctRaw / 100
				: 0.7;
		const trailLayerOp = hasAlert ? 0.55 : 1;
		path.setAttribute('opacity', String(trailLayerOp));
		const placeBySlot = new Map<number, number>();
		for (const c of cars) {
			if (Number.isFinite(c.place) && c.place > 0) placeBySlot.set(c.slot, c.place);
		}
		// Pipeline C: paint last-good only on rAF — never Moore/learn here.
		// Phase E: bake under solid SVG fill. Track alpha goes on the whole learn
		// layer so fill + bake fade together — never translucent fill over bake
		// (that made stamp/bake edges look brushy/frayed).
		const trackRaw = settingsHex(latest?.settings.trackColour, '#9aa8b0e0');
		const colour = trackRaw ? hexRgb(trackRaw) : 'var(--map-label)';
		const roadOpacity = trackRaw ? hexAlpha(trackRaw, 0.88) : 0.88;
		if (wantDraw && cachedRoadSilhouette) {
			const { fillEl, edgeEl } = ensureRoadPaths(
				learnLayer,
				colour,
				1, // solid fill; opacity on learnLayer
				learningOutline,
			);
			fillEl.setAttribute('fill', colour);
			fillEl.setAttribute('fill-opacity', '1');
			if (fillEl.getAttribute('d') !== cachedRoadSilhouette.fill)
				fillEl.setAttribute('d', cachedRoadSilhouette.fill);
			if (
				learningOutline &&
				edgeEl &&
				cachedRoadSilhouette.edge &&
				edgeEl.getAttribute('d') !== cachedRoadSilhouette.edge
			)
				edgeEl.setAttribute('d', cachedRoadSilhouette.edge);
			learnLayer.setAttribute('opacity', String(roadOpacity));
		} else if (!wantDraw) {
			// Master Draw track off: must clear learning paint (trails stay).
			clearLearnPaint(learnLayer);
			learnLayer.removeAttribute('opacity');
		} else {
			learnLayer.setAttribute('opacity', String(roadOpacity));
		}
		// wantDraw but no silhouette yet: leave layer alone (do not clear last-good).
		if (wantDraw && !elevated && heldBake && bakeOverlayReady(heldBake, { bakeReady: true })) {
			ensureBakeOverlay(learnLayer, colour, heldBake);
		} else if (!wantDraw) {
			// already cleared above
		} else {
			learnLayer.querySelector('[data-road=bake]')?.remove();
			learnLayer.querySelector('defs[data-road=bake-defs]')?.remove();
		}
		ensureMapPaintOrder();
		if (now - lastTrackRender > 250 || lastTrackRender === 0) {
			path.replaceChildren();
			if (wantTrails) {
				for (const [slot, h] of trackSamples) {
					if (h.length < 2) continue;
					const place = placeBySlot.get(slot) || 0;
					const trail = trailShadeForSlot(slot, place, latest?.settings.fieldColour || '');
					// Trail opacity % × colour alpha (no extra asphalt dim).
					const trailOp = Math.max(0, Math.min(1, trail.a * trailPct));
					const d = h
						.map((v, i) => `${i ? 'L' : 'M'}${v.x.toFixed(1)},${depth(v).toFixed(1)}`)
						.join(' ');
					path.append(
						node('path', {
							d,
							fill: 'none',
							// P1–3 match car place colours; P4+ stable field-tinted shades.
							stroke: trail.rgb,
							// Keep readable over asphalt (was 0.45 — nearly invisible).
							'stroke-width': wantDraw ? 1.05 : 1.35,
							'stroke-opacity': String(trailOp),
							'vector-effect': 'non-scaling-stroke',
						}),
					);
				}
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
		const learnHud = learningOutline ? latest?.trackLearn : null;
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
			// Modest closedLap tick (world m) — not full dual-arm asphalt span.
			const half = Math.max(3, mark.halfWidth || CLOSED_LAP_TICK_HALF);
			const tx = Math.sin(mark.heading);
			const tz = Math.cos(mark.heading);
			const px = -tz;
			const pz = tx;
			const [x1, y1] = point({ x: mark.x - px * half, z: mark.z - pz * half });
			const [x2, y2] = point({ x: mark.x + px * half, z: mark.z + pz * half });
			const [fx, fy] = point({ x: mark.x, z: mark.z });
			const markColour =
				mark.kind === 'sector'
					? sectorColour
					: mark.kind === 'start'
						? startColour
						: finishColour;
			const markRgb = hexRgb(markColour);
			const markOp = hexAlpha(markColour, 1);
			const group = node('g', {
				opacity: markOp,
				'data-sector-track': mark.trackId,
				'data-sector-index': String(mark.sectorIndex),
				'data-sector-kind': mark.kind,
			});
			const tick = (stroke: string, strokeWidth: number) =>
				node('line', {
					x1,
					y1,
					x2,
					y2,
					stroke,
					'stroke-width': strokeWidth,
					'stroke-linecap': 'round',
				});
			group.append(tick('var(--map-canvas)', 5));
			group.append(tick(markRgb, 2.5));
			group.append(
				node(
					'text',
					{
						x: fx + 12,
						y: fy - 8,
						fill: markRgb,
						'font-size': 11,
						'font-weight': 'bold',
						stroke: 'var(--map-canvas)',
						'stroke-width': 3,
						'paint-order': 'stroke',
					},
					mark.label,
				),
			);
			features.append(group);
		}
		refreshSectorMarks();
		for (const mark of sectorMarks) featureMark(mark);
		// Markers: current pose only. Dropped sample → off map (no stale freeze).
		const liveSlots = new Set<number>();
		for (const c of cars) {
			if (!Number.isFinite(c.x) || !Number.isFinite(c.z)) {
				lastRealPose.delete(c.slot);
				continue;
			}
			liveSlots.add(c.slot);
			lastRealPose.set(c.slot, {
				x: c.x,
				z: c.z,
				heading: carHeadings.get(c.slot) || 0,
			});
		}
		for (const slot of [...lastRealPose.keys()]) {
			if (!liveSlots.has(slot)) lastRealPose.delete(slot);
		}
		// SVG later siblings paint on top: DNF/dead → finished → racing; place within layer; self always top.
		const markerLayer = (c: RecoveryCar) => {
			const kind = mapOutKind(c);
			if (kind === 'dnf') return 0;
			if (kind === 'finished') return 1;
			return 2;
		};
		const markerDrawOrder = [...cars].sort((a, b) => {
			const aSelf = isLocalDriver(a) ? 1 : 0;
			const bSelf = isLocalDriver(b) ? 1 : 0;
			if (aSelf !== bSelf) return aSelf - bSelf;
			const al = markerLayer(a),
				bl = markerLayer(b);
			if (al !== bl) return al - bl;
			const ap = a.place > 0 ? a.place : 9999;
			const bp = b.place > 0 ? b.place : 9999;
			if (ap !== bp) return bp - ap;
			return a.slot - b.slot;
		});
		for (const c of markerDrawOrder) {
			if (!Number.isFinite(c.x) || !Number.isFinite(c.z)) continue;
			const pose = lastRealPose.get(c.slot);
			if (!pose) continue;
			const [x, y] = point({ x: pose.x, y: c.y, z: pose.z });
			const heading = pose.heading;
			const outKind = mapOutKind(c);
			const local = isLocalDriver(c),
				isMedic = medicSlots.has(c.slot),
				selfMedic = local && isMedic,
				otherMedic = !local && isMedic,
				special = local || otherMedic || selfMedic;
			const racerStyle = normalizeMarkerStyle(latest?.settings.racerMarkerStyle, 'sedan', 'racer');
			const medicStyle = normalizeMarkerStyle(
				latest?.settings.medicMarkerStyle,
				'wrecker',
				'medic',
			);
			const racerSize =
				normalizeMarkerSizePct(latest?.settings.racerMarkerSizePct, 100, MARKER_BODY_SIZE) /
				100;
			const medicSize =
				normalizeMarkerSizePct(latest?.settings.medicMarkerSizePct, 100, MARKER_BODY_SIZE) /
				100;
			const racerOpPct =
				normalizeMarkerOpacityPct(latest?.settings.racerMarkerOpacityPct, 100) / 100;
			const medicOpPct =
				normalizeMarkerOpacityPct(latest?.settings.medicMarkerOpacityPct, 100) / 100;
			const racerOverlaySize =
				normalizeMarkerSizePct(
					latest?.settings.racerOverlaySizePct,
					100,
					MARKER_OVERLAY_SIZE,
				) / 100;
			const medicOverlaySize =
				normalizeMarkerSizePct(
					latest?.settings.medicOverlaySizePct,
					100,
					MARKER_OVERLAY_SIZE,
				) / 100;
			const racerOverlayE = normalizeMarkerOverlayOffset(latest?.settings.racerOverlayOffsetE, 0);
			const racerOverlayN = normalizeMarkerOverlayOffset(latest?.settings.racerOverlayOffsetN, 0);
			const medicOverlayE = normalizeMarkerOverlayOffset(latest?.settings.medicOverlayOffsetE, 0);
			const medicOverlayN = normalizeMarkerOverlayOffset(latest?.settings.medicOverlayOffsetN, 0);
			const racerBodyOutline = !latest?.settings.racerMarkerHideOutline;
			const medicBodyOutline = !latest?.settings.medicMarkerHideOutline;
			const racerOutline = !latest?.settings.racerOverlayHideOutline;
			const medicOutline = !latest?.settings.medicOverlayHideOutline;
			const showRacerNumber = !latest?.settings.racerOverlayHide;
			const showMedicCross = !latest?.settings.medicOverlayHide;
			let paint: { rgb: string; a: number };
			// All medics (including self) use Settings Medic colour — unless DNF/dead (muted).
			if (outKind === 'dnf') paint = { rgb: '#606769', a: 0.9 };
			else if (selfMedic || otherMedic) paint = medicPaint;
			else if (local) paint = { rgb: '#59b7ff', a: 1 };
			else if (c.state === 'alert') paint = urgentPaint;
			else if (c.state === 'caution') paint = warningPaint;
			else if (c.state === 'out') paint = { rgb: '#606769', a: 1 };
			else paint = placePaint(c.place || 0, latest?.settings.fieldColour || '');
			const color = paint.rgb;
			// Self: no halo. Alert others keep soft glow (not for finished/DNF).
			if (!local && !outKind && c.state === 'alert') {
				markers.append(
					node('circle', {
						cx: x,
						cy: y,
						r: 21,
						fill: color,
						opacity: 0.2 * paint.a,
					}),
				);
			}
			if (c.slot === followedSlot) {
				markers.append(
					node('circle', { cx: x, cy: y, r: 25, fill: 'none', class: 'followed-driver-ring' }),
				);
			}
			const dim =
				hasAlert &&
				!special &&
				!outKind &&
				c.state !== 'alert' &&
				c.slot !== selectedSlot &&
				c.slot !== followedSlot
					? 0.28
					: 1;
			const statusDim = outKind === 'finished' ? 0.48 : outKind === 'dnf' ? 0.58 : 1;
			const markScale = isMedic ? medicSize : racerSize;
			const markOpPct = isMedic ? medicOpPct : racerOpPct;
			const opacity = dim * paint.a * markOpPct * statusDim;
			const headingDeg = heading + (cameraAngle * 180) / Math.PI;
			const markXF =
				'translate(' +
				x +
				' ' +
				y +
				') rotate(' +
				headingDeg +
				') scale(' +
				markScale +
				')';
			const markXFFlat =
				'translate(' + x + ' ' + y + ') scale(' + markScale + ')';
			let marker: SVGElement;
			if (elevated && !isMedic) {
				marker = node('path', {
					d: wireframe(c, x, y),
					fill: 'none',
					stroke: color,
					'stroke-width':
						local || c.slot === selectedSlot || c.slot === followedSlot ? 2.3 : 1,
					'stroke-linejoin': 'round',
					opacity,
				});
				markers.append(marker);
				markers.append(
					node('path', {
						d: wireframe(c, x, y, true),
						fill: '#fff',
						stroke: '#163a50',
						'stroke-width': 1,
						'pointer-events': 'none',
						opacity,
					}),
				);
				if (outKind === 'dnf') {
					const xMark = node('g', {
						transform: 'translate(' + x + ' ' + y + ') scale(' + markScale + ')',
						opacity,
						'pointer-events': 'none',
					});
					appendDnfCross(xMark);
					markers.append(xMark);
				}
			} else if (isMedic) {
				// Medic SVG body + overlay cross; size/opacity from settings.
				marker = node('circle', {
					cx: x,
					cy: y,
					r: 11 * markScale,
					fill: 'transparent',
					stroke: 'none',
					opacity,
				});
				markers.append(marker);
				const g = node('g', {
					transform: elevated ? markXFFlat : markXF,
					'pointer-events': 'none',
					opacity,
				});
				const medicEntry = getMarkerEntry('medic', medicStyle);
				if (medicEntry) {
					appendMarkerBody(g, medicEntry, {
						fill: color,
						stroke: '#fff',
						strokeWidth: 1.6,
						outline: medicBodyOutline,
					});
				}
				const cross = showMedicCross && outKind !== 'dnf' ? medicCrossPath(medicStyle) : null;
				if (cross) {
					const crossG = node('g', {
						transform:
							'translate(' +
							medicOverlayE +
							' ' +
							-medicOverlayN +
							') scale(' +
							medicOverlaySize +
							')',
					});
					const baseCrossW = medicCrossStrokeWidth(medicStyle);
					if (medicOutline) {
						crossG.append(
							node('path', {
								d: cross,
								fill: 'none',
								stroke: '#163a50',
								'stroke-width': baseCrossW + 2.2,
								'stroke-linecap': 'round',
							}),
						);
					}
					crossG.append(
						node('path', {
							d: cross,
							fill: 'none',
							stroke: '#fff',
							'stroke-width': baseCrossW,
							'stroke-linecap': 'round',
						}),
					);
					g.append(crossG);
				}
				if (outKind === 'dnf') appendDnfCross(g);
				markers.append(g);
			} else {
				// Racer SVG body + place # (self non-medic included). Size/opacity from settings.
				marker = node('g', {
					transform: markXF,
					opacity,
				});
				const racerEntry = getMarkerEntry('racer', racerStyle);
				if (racerEntry) {
					appendMarkerBody(marker, racerEntry, {
						fill: color,
						stroke: '#fff',
						strokeWidth:
							local || c.slot === selectedSlot || c.slot === followedSlot ? 2.3 : 1.4,
						outline: racerBodyOutline,
					});
				}
				if (outKind === 'dnf') {
					appendDnfCross(marker);
				} else if (showRacerNumber && c.place >= 1) {
					const numAttrs: Record<string, string | number> = {
						x: racerOverlayE,
						y: racerPlaceDy(racerStyle) - racerOverlayN,
						'text-anchor': 'middle',
						'dominant-baseline': 'middle',
						fill: '#fff',
						'font-size': 9 * racerOverlaySize,
						'font-weight': 'bold',
						'font-family': 'Segoe UI,Arial',
						'pointer-events': 'none',
					};
					if (racerOutline) {
						numAttrs['paint-order'] = 'stroke';
						numAttrs.stroke = '#163a50';
						numAttrs['stroke-width'] = 2.2 * racerOverlaySize;
					}
					marker.append(node('text', numAttrs, String(c.place)));
				}
				markers.append(marker);
			}
			// Self: never nameplate. Others: priority labels only.
			const showLabel =
				!local &&
				(otherMedic ||
					c.slot === followedSlot ||
					c.slot === selectedSlot ||
					c.state === 'alert');
			if (showLabel) {
				const nearRight = x > width - 110;
				const label = node(
					'text',
					{
						x: x + (nearRight ? (special ? -20 : -10) : special ? 20 : 10),
						y: y + 4,
						'text-anchor': nearRight ? 'end' : 'start',
						fill: otherMedic ? medicLabel : 'var(--map-label)',
						'font-size': special ? 12 : 11,
						'font-weight': special ? 'bold' : 'normal',
						'paint-order': 'stroke',
						stroke: 'var(--map-canvas)',
						'stroke-width': 3,
						'font-family': 'Segoe UI,Arial',
						opacity,
					},
					`${c.name}${otherMedic ? ' (Medic)' : ''}`,
				);
				markers.append(label);
			}
			marker.append(
				node(
					'title',
					{},
					`P${c.place || '-'} ${c.name} | ${displaySpeed(c.speed, speedUnit)} ${speedUnit} | ${c.health}% health | ${c.state}${statusTitleBit(c, outKind)}${isMedic ? ' | Medic' : ''}`,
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

	function slideshowCars(playheadMs: number): RecoveryCar[] {
		const pack = betweenRacePack;
		if (!pack?.replay.length) return [];
		const t =
			betweenRaceSlide === 'podium' || betweenRaceSlide === 'medic'
				? pack.replayDurationMs
				: Math.min(playheadMs, pack.replayDurationMs);
		const cars: RecoveryCar[] = [];
		for (const car of pack.replay) {
			if (car.samples.length < 1) continue;
			const pose = sampleAtTime(car.samples, t);
			if (!pose) continue;
			carHeadings.set(car.slot, pose.heading);
			lastRealPose.set(car.slot, { x: pose.x, z: pose.z, heading: pose.heading });
			cars.push({
				slot: car.slot,
				name: car.name,
				carId: car.carId,
				carName: car.carName,
				place: car.place,
				status: 2,
				health: 100,
				lap: 1,
				x: pose.x,
				y: pose.y,
				z: pose.z,
				speed: 0,
				tilt: 0,
				state: 'moving',
				reason: '',
				stopped: 0,
				updated: '',
				best: car.best ?? undefined,
			});
		}
		return cars;
	}
	/** Trails grow with the playhead during replay; full window on podium. */
	function seedReplayTrails(playheadMs: number, force = false) {
		const pack = betweenRacePack;
		if (!pack) return;
		const t =
			betweenRaceSlide === 'podium' || betweenRaceSlide === 'medic'
				? pack.replayDurationMs
				: Math.min(playheadMs, pack.replayDurationMs);
		// Rebuild each frame during replay so the trail follows the playhead.
		if (betweenRaceSlide === 'replay' || force || !replayTrailsSeeded) {
			trackSamples.clear();
			for (const car of pack.replay) {
				const pts: Point[] = [];
				for (const s of car.samples) {
					if (s.t > t) break;
					pts.push({ x: s.x, y: s.y, z: s.z });
				}
				if (pts.length >= 2) trackSamples.set(car.slot, pts);
			}
			lastTrackRender = 0;
			replayTrailsSeeded = betweenRaceSlide !== 'replay';
		}
	}
	function redrawMap() {
		if (betweenRacePack && betweenRaceSlide) {
			const elapsed = performance.now() - replayStartedAt;
			const playheadMs =
				betweenRaceSlide === 'replay'
					? elapsed % Math.max(betweenRacePack.replayDurationMs, 1)
					: betweenRacePack.replayDurationMs;
			seedReplayTrails(playheadMs);
			replayPaint = true;
			try {
				mapDraw(slideshowCars(playheadMs));
			} finally {
				replayPaint = false;
			}
			return;
		}
		replayTrailsSeeded = false;
		const live = presentedCars(latest?.cars || []);
		if (live.length) heldMapCars = live.map((c) => ({ ...c }));
		const hold =
			!live.length &&
			heldMapCars.length > 0 &&
			(isGamePaused(latest?.race) || isLiveMapHoldMoment(latest || {}));
		mapDraw(hold ? heldMapCars : live);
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
				Boolean(latest?.settings.hideLearningOutline) !==
					Boolean(snapshot.settings.hideLearningOutline) ||
				Boolean(latest?.settings.hideTrails) !== Boolean(snapshot.settings.hideTrails) ||
				Boolean(latest?.settings.hideWreckedCars) !==
					Boolean(snapshot.settings.hideWreckedCars) ||
				Boolean(latest?.settings.hideFinishedRacers) !==
					Boolean(snapshot.settings.hideFinishedRacers) ||
				Number(latest?.settings.trailOpacityPct ?? 70) !==
					Number(snapshot.settings.trailOpacityPct ?? 70) ||
				Number(latest?.settings.trailLengthM ?? 500) !==
					Number(snapshot.settings.trailLengthM ?? 500) ||
				(latest?.settings.trackColour || '') !== (snapshot.settings.trackColour || '') ||
				(latest?.settings.fieldColour || '') !== (snapshot.settings.fieldColour || '') ||
				(latest?.settings.medicColour || '') !== (snapshot.settings.medicColour || '') ||
				(latest?.settings.urgentColour || '') !== (snapshot.settings.urgentColour || '') ||
				(latest?.settings.warningColour || '') !== (snapshot.settings.warningColour || '') ||
				(latest?.settings.sectorColour || '') !== (snapshot.settings.sectorColour || '') ||
				(latest?.settings.finishColour || '') !== (snapshot.settings.finishColour || '') ||
				(latest?.settings.startColour || '') !== (snapshot.settings.startColour || '') ||
				(latest?.settings.racerMarkerStyle || '') !==
					(snapshot.settings.racerMarkerStyle || '') ||
				(latest?.settings.medicMarkerStyle || '') !==
					(snapshot.settings.medicMarkerStyle || '') ||
				Number(latest?.settings.racerMarkerOpacityPct ?? 100) !==
					Number(snapshot.settings.racerMarkerOpacityPct ?? 100) ||
				Number(latest?.settings.racerMarkerSizePct ?? 100) !==
					Number(snapshot.settings.racerMarkerSizePct ?? 100) ||
				Number(latest?.settings.medicMarkerOpacityPct ?? 100) !==
					Number(snapshot.settings.medicMarkerOpacityPct ?? 100) ||
				Number(latest?.settings.medicMarkerSizePct ?? 100) !==
					Number(snapshot.settings.medicMarkerSizePct ?? 100) ||
				Number(latest?.settings.racerOverlaySizePct ?? 100) !==
					Number(snapshot.settings.racerOverlaySizePct ?? 100) ||
				Number(latest?.settings.racerOverlayOffsetE ?? 0) !==
					Number(snapshot.settings.racerOverlayOffsetE ?? 0) ||
				Number(latest?.settings.racerOverlayOffsetN ?? 0) !==
					Number(snapshot.settings.racerOverlayOffsetN ?? 0) ||
				Boolean(latest?.settings.racerOverlayHideOutline) !==
					Boolean(snapshot.settings.racerOverlayHideOutline) ||
				Boolean(latest?.settings.racerOverlayHide) !==
					Boolean(snapshot.settings.racerOverlayHide) ||
				Boolean(latest?.settings.racerMarkerHideOutline) !==
					Boolean(snapshot.settings.racerMarkerHideOutline) ||
				Number(latest?.settings.medicOverlaySizePct ?? 100) !==
					Number(snapshot.settings.medicOverlaySizePct ?? 100) ||
				Number(latest?.settings.medicOverlayOffsetE ?? 0) !==
					Number(snapshot.settings.medicOverlayOffsetE ?? 0) ||
				Number(latest?.settings.medicOverlayOffsetN ?? 0) !==
					Number(snapshot.settings.medicOverlayOffsetN ?? 0) ||
				Boolean(latest?.settings.medicOverlayHideOutline) !==
					Boolean(snapshot.settings.medicOverlayHideOutline) ||
				Boolean(latest?.settings.medicOverlayHide) !==
					Boolean(snapshot.settings.medicOverlayHide) ||
				Boolean(latest?.settings.medicMarkerHideOutline) !==
					Boolean(snapshot.settings.medicMarkerHideOutline)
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
			medicSlots = effectiveMedicSlots(
				snapshot.medics,
				snapshot.localSlot,
				snapshot.settings?.view,
			);
			hydrateSectorsFromLearn(learn);
			refreshSectorMarks();
			const nowRacing = !!snapshot.sessionRacing;
			if (isGamePaused(snapshot.race)) pauseHold = true;
			else if (
				nowRacing ||
				isSessionCountdown(snapshot.race) ||
				isSessionPreRace(snapshot.race) ||
				isSessionPostRace(snapshot.race)
			) {
				pauseHold = false;
			}
			const allowSlides = !pauseHold && isBetweenRaceMoment(snapshot);
			if (betweenRacePack && !allowSlides) {
				// Pause / countdown / pre-green field / green — never keep slides up.
				clearBetweenRace();
			} else if (nowRacing && betweenRacePack && !isSessionPostRace(snapshot.race)) {
				clearBetweenRace();
			} else if (
				allowSlides &&
				!betweenRacePack &&
				(snapshot.connection === 'live' ||
					snapshot.connection === 'stale' ||
					snapshot.mode === 'demo')
			) {
				// Idle / main menu / post-race — enter even with no just-finished pack;
				// dashboard cycles savegame loading screens when replay/results are empty.
				enterBetweenRace(snapshot);
			}
			// Live snapshots keep driving paint; slideshow uses its own rAF.
			if (!betweenRacePack || !betweenRaceSlide) redrawMap();
		},
		setBetweenRaceSlide,
		clearBetweenRace,
		getBetweenRacePack() {
			return betweenRacePack;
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
			stopReplayLoop();
			if (cameraFrame !== null) cancelAnimationFrame(cameraFrame);
			listeners.abort();
			observer.disconnect();
			document.body.classList.remove('map-open');
		},
	};
}
