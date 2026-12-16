import type { RaceDetails, Standing, TelemetrySnapshot } from './telemetry';

/** One timed pose sample for between-race replay (race-time ring buffer). */
export type ReplaySample = {
	/** ms from the start of the frozen 30s window. */
	t: number;
	x: number;
	y?: number;
	z: number;
	heading: number;
};

/** One car’s last ~30s of race-time motion for between-race replay. */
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
	/** Last ~30s of race-time motion (1:1 playback). */
	replay: ReplayCar[];
	/** Wall-clock span of `replay` (≤ REPLAY_WINDOW_MS). */
	replayDurationMs: number;
	top3: Standing[];
	/** Places 4–10 for the results card (may be shorter). */
	fieldRest: Standing[];
	/** Fastest best-lap among the held board (may also be in top3/field). */
	fastest?: Standing | null;
	standings: Standing[];
	race?: RaceDetails | null;
};

export type BetweenRaceSlide = 'replay' | 'podium';

/** STEP 1 cycle only — collage comes later. */
export const BETWEEN_RACE_SLIDES: BetweenRaceSlide[] = ['replay', 'podium'];

/** Capture + playback window: last 30 seconds of race time. */
export const REPLAY_WINDOW_MS = 30_000;
export const REPLAY_SLIDE_MS = REPLAY_WINDOW_MS;
export const PODIUM_SLIDE_MS = 20_000;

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

export function slideDurationMs(slide: BetweenRaceSlide): number {
	return slide === 'replay' ? REPLAY_SLIDE_MS : PODIUM_SLIDE_MS;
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

/**
 * True only for real between-race / post-race waits.
 * Never PAUSED, COUNTDOWN, or PRE_RACE.
 * POST_RACE / finish marshal wins even if status still lags on RACING.
 * Post-race game REPLAY cinematic is allowed (not the same as pause).
 */
export function isBetweenRaceMoment(snapshot: {
	sessionRacing?: boolean;
	race?: RaceDetails | null;
}): boolean {
	const race = snapshot.race;
	if (isGamePaused(race)) return false;
	if (isSessionCountdown(race) || isSessionPreRace(race)) return false;

	// Finish / post-race first — status often lags behind the marshal finish bit.
	if (isSessionPostRace(race)) return true;
	if (sessionStatusOf(race) === SESSION_ABANDONED) return true;

	if (snapshot.sessionRacing) return false;
	const st = sessionStatusOf(race);
	if (st === SESSION_RACING) return false;

	// Lobby wait after a race (details dropped or session cleared).
	if (!race || st === SESSION_NONE) return true;
	return false;
}

/** Pre-green / countdown / pause — live map stays up (no slideshow). */
export function isLiveMapHoldMoment(snapshot: {
	sessionRacing?: boolean;
	race?: RaceDetails | null;
}): boolean {
	const race = snapshot.race;
	if (isGamePaused(race)) return true;
	if (snapshot.sessionRacing) return false;
	return isSessionPreRace(race) || isSessionCountdown(race);
}

/** Skip replay when no motion was captured; Results only with real data. */
export function slidesForPack(pack: BetweenRacePack | null | undefined): BetweenRaceSlide[] {
	if (!pack) return [];
	const slides: BetweenRaceSlide[] = [];
	if (pack.replay.some((c) => c.samples.length >= 2)) slides.push('replay');
	if (packHasResultsCard(pack)) slides.push('podium');
	return slides;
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

/** True when we should run the between-race slideshow instead of live map / empty prompt. */
export function shouldShowBetweenRaceSlideshow(
	sessionRacing: boolean | undefined,
	connection: string | undefined,
	mode: string | undefined,
	pack: BetweenRacePack | null | undefined,
	race?: RaceDetails | null,
): boolean {
	const hasReplay = !!pack?.replay.some((c) => c.samples.length >= 2);
	if (!hasReplay && !packHasResultsCard(pack)) return false;
	if (
		!isBetweenRaceMoment({
			sessionRacing,
			race: race ?? pack?.race,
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
