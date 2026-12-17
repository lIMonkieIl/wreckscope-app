import type {
	DashboardView,
	DetectionSettings,
	RaceDetails,
	Standing,
	TelemetrySnapshot,
} from './telemetry';
import { packHasMedicCard, type MedicRaceStats } from './medicRaceStats';

/** One timed pose sample for between-race replay (race-time ring buffer). */
export type ReplaySample = {
	/** ms from the start of the frozen window. */
	t: number;
	x: number;
	y?: number;
	z: number;
	heading: number;
};

/** One car’s last N seconds of race-time motion for between-race replay. */
export type ReplayCar = {
	slot: number;
	place: number;
	name: string;
	carId?: string;
	carName?: string;
	best?: number | null;
	samples: ReplaySample[];
};

export type BetweenRacePack = {
	raceEpoch?: number;
	track?: string;
	trackId?: string;
	/** Last N seconds of race-time motion (1:1 playback). */
	replay: ReplayCar[];
	/** Wall-clock span of `replay`. */
	replayDurationMs: number;
	top3: Standing[];
	/** Places 4–10 for the results card (may be shorter). */
	fieldRest: Standing[];
	/** Fastest best-lap among the held board (may also be in top3/field). */
	fastest?: Standing | null;
	standings: Standing[];
	race?: RaceDetails | null;
	/** Medic-view once-slide stats (frozen at between-race). */
	medicStats?: MedicRaceStats | null;
};

/** Loading-screen image from Go (data URL). */
export type BetweenRaceImage = {
	kind: string;
	name: string;
	dataURL: string;
};

/** Cycle-slide assets (savegame + optional fresh game-art cache). */
export type BetweenRaceAssets = {
	savegameRoot?: string;
	profileId?: string;
	screenshots: BetweenRaceImage[];
	/** Garage wall — car_icons only. */
	collage: BetweenRaceImage[];
	/** Art wall — decal_groups only. */
	artWall: BetweenRaceImage[];
	gameArt: BetweenRaceImage[];
	gameArtRoot?: string;
};

export type BetweenRaceSlide =
	| 'replay'
	| 'podium'
	| 'medic'
	| 'screenshots'
	| 'collage'
	| 'artwall'
	| 'gameart';

/** Once-only after finish, then cycle forever (skip empty). Race view uses podium; medic view uses medic. */
export const BETWEEN_RACE_ONCE_SLIDES: BetweenRaceSlide[] = ['replay', 'podium'];
export const BETWEEN_RACE_MEDIC_ONCE_SLIDES: BetweenRaceSlide[] = ['replay', 'medic'];
export const BETWEEN_RACE_CYCLE_SLIDES: BetweenRaceSlide[] = [
	'screenshots',
	'collage',
	'artwall',
	'gameart',
];

export function isMedicDashboardView(view?: DashboardView | string | null): boolean {
	return view === 'recovery';
}

/** Max pose buffer so settings up to 60s still have samples. */
export const POSE_BUFFER_MAX_MS = 60_000;

/** Defaults when settings omit timings. */
export const DEFAULT_REPLAY_SECONDS = 30;
export const DEFAULT_RESULTS_SECONDS = 20;
export const DEFAULT_SLIDESHOW_SECONDS = 20;

/** @deprecated Prefer replayWindowMs(settings). */
export const REPLAY_WINDOW_MS = DEFAULT_REPLAY_SECONDS * 1000;
/** @deprecated Prefer slideDurationMs(slide, settings). */
export const REPLAY_SLIDE_MS = REPLAY_WINDOW_MS;
export const PODIUM_SLIDE_MS = DEFAULT_RESULTS_SECONDS * 1000;
/** @deprecated Use REPLAY_SLIDE_MS — kept for call sites during rename. */
export const LAST_LAP_SLIDE_MS = REPLAY_SLIDE_MS;

/** layout.json SessionStatus */
export const SESSION_NONE = 0;
export const SESSION_PRE_RACE = 1;
export const SESSION_COUNTDOWN = 2;
export const SESSION_RACING = 3;
export const SESSION_ABANDONED = 4;
export const SESSION_POST_RACE = 5;

/** layout.json GameStatusFlags */
export const GAME_PAUSED = 1;
export const GAME_REPLAY = 2;
export const GAME_IN_RACE = 32;

/** Marshal countdown bits (COUNTDOWN1 | COUNTDOWN2). */
export const MARSHAL_COUNTDOWN = 49152;
/** Marshal finish flag. */
export const MARSHAL_FINISH = 4;

export function clampInt(n: number, min: number, max: number, fallback: number): number {
	const v = Math.round(Number(n));
	if (Number.isFinite(v) && v >= min && v <= max) return v;
	return fallback;
}

export function replaySeconds(settings?: DetectionSettings | null): number {
	return clampInt(settings?.betweenRaceReplaySeconds ?? 0, 10, 60, DEFAULT_REPLAY_SECONDS);
}

export function resultsSeconds(settings?: DetectionSettings | null): number {
	return clampInt(settings?.betweenRaceResultsSeconds ?? 0, 10, 40, DEFAULT_RESULTS_SECONDS);
}

export function slideshowSeconds(settings?: DetectionSettings | null): number {
	return clampInt(settings?.betweenRaceSlideshowSeconds ?? 0, 10, 60, DEFAULT_SLIDESHOW_SECONDS);
}

export function replayWindowMs(settings?: DetectionSettings | null): number {
	return replaySeconds(settings) * 1000;
}

export function slideDurationMs(
	slide: BetweenRaceSlide,
	settings?: DetectionSettings | null,
): number {
	switch (slide) {
		case 'replay':
			return replayWindowMs(settings);
		case 'podium':
		case 'medic':
			return resultsSeconds(settings) * 1000;
		default:
			return slideshowSeconds(settings) * 1000;
	}
}

export function sessionStatusOf(race?: RaceDetails | null): number {
	return race?.sessionStatus ?? race?.status ?? SESSION_NONE;
}

export function isGamePaused(race?: RaceDetails | null): boolean {
	return ((race?.gameStatus ?? 0) & GAME_PAUSED) !== 0;
}

export function isGameReplay(race?: RaceDetails | null): boolean {
	return ((race?.gameStatus ?? 0) & GAME_REPLAY) !== 0;
}

export function isSessionCountdown(race?: RaceDetails | null): boolean {
	const st = sessionStatusOf(race);
	if (st === SESSION_COUNTDOWN) return true;
	return ((race?.flags ?? 0) & MARSHAL_COUNTDOWN) !== 0;
}

export function isSessionPreRace(race?: RaceDetails | null): boolean {
	return sessionStatusOf(race) === SESSION_PRE_RACE;
}

export function isSessionPostRace(race?: RaceDetails | null): boolean {
	if (sessionStatusOf(race) === SESSION_POST_RACE) return true;
	return ((race?.flags ?? 0) & MARSHAL_FINISH) !== 0;
}

function fieldPresent(snapshot: {
	cars?: { length: number } | null;
	standings?: { length: number } | null;
}): boolean {
	return (snapshot.cars?.length ?? 0) > 0 || (snapshot.standings?.length ?? 0) > 0;
}

/**
 * True when loading slides may run: post-race, lobby wait, main menu / idle.
 * Never PAUSED or COUNTDOWN. PRE_RACE only when a field is present (pre-green grid);
 * empty PRE_RACE / main menu → slides (not a blank map).
 * POST_RACE / finish marshal wins even if status still lags on RACING.
 */
export function isBetweenRaceMoment(snapshot: {
	sessionRacing?: boolean;
	race?: RaceDetails | null;
	cars?: { length: number } | null;
	standings?: { length: number } | null;
}): boolean {
	const race = snapshot.race;
	if (isGamePaused(race)) return false;
	if (isSessionCountdown(race)) return false;

	// Finish / post-race first — status often lags behind the marshal finish bit.
	if (isSessionPostRace(race)) return true;
	if (sessionStatusOf(race) === SESSION_ABANDONED) return true;

	if (snapshot.sessionRacing) return false;
	const st = sessionStatusOf(race);
	if (st === SESSION_RACING) return false;

	// Pre-green with cars/standings → live map. Main menu / empty session → slides.
	if (isSessionPreRace(race)) return !fieldPresent(snapshot);

	// Lobby wait, main menu, or race details dropped.
	if (!race || st === SESSION_NONE) return true;
	return false;
}

/** Pre-green (with field) / countdown / pause — live map stays up (no slideshow). */
export function isLiveMapHoldMoment(snapshot: {
	sessionRacing?: boolean;
	race?: RaceDetails | null;
	cars?: { length: number } | null;
	standings?: { length: number } | null;
}): boolean {
	const race = snapshot.race;
	if (isGamePaused(race)) return true;
	if (snapshot.sessionRacing) return false;
	if (isSessionCountdown(race)) return true;
	return isSessionPreRace(race) && fieldPresent(snapshot);
}

export function emptyBetweenRaceAssets(): BetweenRaceAssets {
	return { screenshots: [], collage: [], artWall: [], gameArt: [] };
}

export function packHasReplay(pack: BetweenRacePack | null | undefined): boolean {
	return !!pack?.replay.some((c) => c.samples.length >= 2);
}

/**
 * Once slides with data. Medic/recovery view: replay → medic (no podium).
 * Race view: replay → podium.
 */
export function onceSlidesForPack(
	pack: BetweenRacePack | null | undefined,
	view?: DashboardView | string | null,
): BetweenRaceSlide[] {
	if (!pack) return [];
	const slides: BetweenRaceSlide[] = [];
	if (packHasReplay(pack)) slides.push('replay');
	if (isMedicDashboardView(view)) {
		if (packHasMedicCard(pack.medicStats)) slides.push('medic');
	} else if (packHasResultsCard(pack)) {
		slides.push('podium');
	}
	return slides;
}

export function cycleSlidesForAssets(
	assets: BetweenRaceAssets | null | undefined,
): BetweenRaceSlide[] {
	if (!assets) return [];
	const slides: BetweenRaceSlide[] = [];
	if (assets.screenshots.length) slides.push('screenshots');
	if (assets.collage.length) slides.push('collage');
	if (assets.artWall.length) slides.push('artwall');
	if (assets.gameArt.length) slides.push('gameart');
	return slides;
}

/**
 * Full ordered playlist helper for first slide pick.
 * Playback itself is once → then cycle (see RecoveryDashboard sequencer).
 */
export function slidesForPack(
	pack: BetweenRacePack | null | undefined,
	assets?: BetweenRaceAssets | null,
	view?: DashboardView | string | null,
): BetweenRaceSlide[] {
	const once = onceSlidesForPack(pack, view);
	const cycle = cycleSlidesForAssets(assets);
	return [...once, ...cycle];
}

export type BetweenRaceAdvance = {
	slide: BetweenRaceSlide;
	inCycle: boolean;
	/** True when once playlist finished and there is nothing left to show yet. */
	hold?: boolean;
};

/**
 * Pure once→cycle advance. Never re-loops the once playlist.
 * When once is done and cycle is empty, returns hold (caller keeps last slide).
 */
export function advanceBetweenRacePlayback(
	current: BetweenRaceSlide,
	inCycle: boolean,
	pack: BetweenRacePack | null | undefined,
	assets: BetweenRaceAssets | null | undefined,
	view?: DashboardView | string | null,
): BetweenRaceAdvance {
	const once = onceSlidesForPack(pack, view);
	const cycle = cycleSlidesForAssets(assets);
	if (!inCycle) {
		const idx = once.indexOf(current);
		if (idx >= 0 && idx + 1 < once.length) {
			return { slide: once[idx + 1], inCycle: false };
		}
		if (cycle.length) return { slide: cycle[0], inCycle: true };
		return { slide: current, inCycle: false, hold: true };
	}
	if (!cycle.length) return { slide: current, inCycle: true, hold: true };
	const idx = cycle.indexOf(current);
	const next = cycle[(idx >= 0 ? idx + 1 : 0) % cycle.length] ?? cycle[0];
	return { slide: next, inCycle: true };
}

function hasRealLapTime(s: Standing | null | undefined): boolean {
	if (!s) return false;
	if (s.best != null && Number.isFinite(s.best) && s.best > 0) return true;
	if (s.last != null && Number.isFinite(s.last) && s.last > 0) return true;
	return false;
}

/**
 * Results card only when someone has a real lap time (best or last).
 * Places alone with Best — must never open the card.
 */
export function packHasResultsCard(pack: BetweenRacePack | null | undefined): boolean {
	if (!pack) return false;
	if (hasRealLapTime(pack.fastest)) return true;
	if (pack.top3.some(hasRealLapTime)) return true;
	if (pack.fieldRest.some(hasRealLapTime)) return true;
	return false;
}

export function top3FromStandings(standings: Standing[]): Standing[] {
	return standings
		.filter((s) => Number.isFinite(s.place) && s.place >= 1 && s.place <= 3)
		.sort((a, b) => a.place - b.place)
		.slice(0, 3);
}

/** Places 4–10, sorted; fewer than 7 when the field is short. */
export function fieldRestFromStandings(standings: Standing[]): Standing[] {
	return standings
		.filter((s) => Number.isFinite(s.place) && s.place >= 4 && s.place <= 10)
		.sort((a, b) => a.place - b.place)
		.slice(0, 7);
}

/** Driver with the fastest best lap (lowest positive best ms). */
export function fastestFromStandings(standings: Standing[]): Standing | null {
	let best: Standing | null = null;
	for (const s of standings) {
		if (s.best == null || !(s.best > 0)) continue;
		if (!best || best.best == null || s.best < best.best) best = s;
	}
	return best;
}

export function slideTitle(slide: BetweenRaceSlide, replaySec = DEFAULT_REPLAY_SECONDS): string {
	switch (slide) {
		case 'replay':
			return `Last ${replaySec} seconds`;
		case 'podium':
			return 'Results';
		case 'medic':
			return 'Medic results';
		case 'screenshots':
			return 'Screenshots';
		case 'collage':
			return 'Garage wall';
		case 'artwall':
			return 'Art wall';
		case 'gameart':
			return 'Wreckfest 2';
		default:
			return 'Loading';
	}
}

/** True when we should run the between-race slideshow instead of live map / empty prompt. */
export function shouldShowBetweenRaceSlideshow(
	sessionRacing: boolean | undefined,
	connection: string | undefined,
	mode: string | undefined,
	pack: BetweenRacePack | null | undefined,
	race?: RaceDetails | null,
	assets?: BetweenRaceAssets | null,
	field?: { cars?: { length: number } | null; standings?: { length: number } | null },
	view?: DashboardView | string | null,
): boolean {
	if (!slidesForPack(pack, assets, view).length) return false;
	if (
		!isBetweenRaceMoment({
			sessionRacing,
			race: race ?? pack?.race,
			cars: field?.cars,
			standings: field?.standings,
		})
	) {
		return false;
	}
	if (mode === 'demo') return true;
	return connection === 'live' || connection === 'stale';
}

/** Interpolate a car’s timed samples at playhead ms within the frozen window. */
export function sampleAtTime(
	samples: ReplaySample[],
	playheadMs: number,
): { x: number; y?: number; z: number; heading: number } | null {
	if (!samples.length) return null;
	if (samples.length === 1 || playheadMs <= samples[0].t) {
		const s = samples[0];
		return { x: s.x, y: s.y, z: s.z, heading: s.heading };
	}
	const last = samples[samples.length - 1];
	if (playheadMs >= last.t) return { x: last.x, y: last.y, z: last.z, heading: last.heading };
	let i = 1;
	while (i < samples.length && samples[i].t < playheadMs) i++;
	const a = samples[i - 1];
	const b = samples[i];
	const span = b.t - a.t || 1;
	const u = (playheadMs - a.t) / span;
	return {
		x: a.x + (b.x - a.x) * u,
		y: a.y != null && b.y != null ? a.y + (b.y - a.y) * u : a.y,
		z: a.z + (b.z - a.z) * u,
		heading: a.heading + shortestAngleDeg(a.heading, b.heading) * u,
	};
}

function shortestAngleDeg(from: number, to: number): number {
	let d = to - from;
	while (d > 180) d -= 360;
	while (d < -180) d += 360;
	return d;
}

/** Narrow helper for call sites that already have a snapshot. */
export function snapshotAllowsBetweenRaceSlides(snapshot: TelemetrySnapshot): boolean {
	return isBetweenRaceMoment(snapshot);
}
