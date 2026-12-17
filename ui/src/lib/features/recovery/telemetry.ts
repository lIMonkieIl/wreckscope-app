export type SpeedUnit = 'km/h' | 'mph';
export type DisplayMode = 'system' | 'light' | 'dark';
export type DashboardView = 'race' | 'recovery';
export type CarState = 'moving' | 'slow' | 'caution' | 'alert' | 'out';

/** Persisted medic mark (player name; WF2 has no Steam id in telemetry). */
export interface MedicEntry {
	name: string;
	/** RFC3339 UTC when marked. */
	markedAt: string;
	/** RFC3339 UTC last seen in a race snapshot. */
	lastSeen?: string;
}

/** Hardcoded built-in always-medic (not stored in settings). */
export interface AlwaysMedic {
	name: string;
	/** Short reason shown in the Medic dock. */
	why: string;
}

export interface DetectionSettings {
	cautionSeconds: number;
	alertSeconds: number;
	speedThreshold: number;
	hideBots: boolean;
	speedUnit: SpeedUnit;
	muteAlertSound: boolean;
	/** Master: draw track (asphalt). Off clears learn layer; trails stay. */
	drawTrackOutline: boolean;
	/** Nested under Draw track. True = hide learning outline (edge + learn HUD). */
	hideLearningOutline?: boolean;
	/** True = hide car trail polylines on the map. */
	hideTrails?: boolean;
	/** True = hide DNF/elim/wrecked/health-0 markers. Omitted/false = show. */
	hideWreckedCars?: boolean;
	/** True = hide finished (STATUS_FINISH_SUCCESS) markers. Omitted/false = show. */
	hideFinishedRacers?: boolean;
	/** True = driver-up map orientation. Omitted/false = north-up (default). */
	mapDriverUp?: boolean;
	/** Trail stroke opacity 1–100 (nested under Show trails). */
	trailOpacityPct?: number;
	/** Metres of trail retained per car (nested under Show trails). */
	trailLengthM?: number;
	/** Learned fill colour (#RRGGBB or #RRGGBBAA). Empty = map label token. */
	trackColour?: string;
	/** Map paint for race places 4+ (1–3 are fixed). */
	fieldColour?: string;
	/** Map paint for other medics (Settings Colours + previews). */
	medicColour?: string;
	/** Map alert (urgent) paint. */
	urgentColour?: string;
	/** Map caution (warning) paint. */
	warningColour?: string;
	/** Sector / finish / start marker colours (#RRGGBB or #RRGGBBAA). */
	sectorColour?: string;
	finishColour?: string;
	startColour?: string;
	/** Racer / medic marker style = SVG stem under static/markers/{racer,medic}/. */
	racerMarkerStyle?: string;
	medicMarkerStyle?: string;
	/** Marker opacity 5–100 / body size 25–300 / overlay size 40–200 (nested under each style picker). */
	racerMarkerOpacityPct?: number;
	racerMarkerSizePct?: number;
	medicMarkerOpacityPct?: number;
	medicMarkerSizePct?: number;
	/** Hide icon body stroke (omitted = outline on). */
	racerMarkerHideOutline?: boolean;
	medicMarkerHideOutline?: boolean;
	/** Place # / medic-cross overlay (size tracks icon transform; % is extra). */
	racerOverlaySizePct?: number;
	racerOverlayOffsetE?: number;
	racerOverlayOffsetN?: number;
	racerOverlayHideOutline?: boolean;
	/** Hide place number entirely. */
	racerOverlayHide?: boolean;
	medicOverlaySizePct?: number;
	medicOverlayOffsetE?: number;
	medicOverlayOffsetN?: number;
	medicOverlayHideOutline?: boolean;
	/** Hide medic cross entirely. */
	medicOverlayHide?: boolean;
	theme: string;
	mode: DisplayMode;
	/** race | recovery (PC + LAN). */
	view: DashboardView;
	setupCompleted?: boolean;
	telemetryConfigPath?: string;
	/** Device/phone companion HTTP (opt-in). */
	lanEnabled?: boolean;
	/** Minimise/close → system tray while Device LAN is on (Settings). */
	hideToTray?: boolean;
	/** Between-race replay length (seconds, 10–60). */
	betweenRaceReplaySeconds?: number;
	/** Between-race Results card length (seconds, 10–40). */
	betweenRaceResultsSeconds?: number;
	/** Between-race cycle slide length (seconds, 10–60). */
	betweenRaceSlideshowSeconds?: number;
	/** Marked medics (survive quit). */
	medics?: MedicEntry[];
}

/** Packet nests (layout.json / Wreckfest2Structs); flat fields kept for UI. */
export interface ParticipantLeaderboard {
	status: number;
	trackStatus: number;
	lapCurrent: number;
	position: number;
	health: number;
	wrecks: number;
	frags: number;
	assists: number;
	score: number;
	points: number;
	deltaLeader: number;
	lapTiming: number;
}

export interface ParticipantTiming {
	lapTimeCurrent: number;
	lapTimePenaltyCurrent: number;
	lapTimeLast: number;
	lapTimeBest: number;
	lapBest: number;
	deltaAhead: number;
	deltaBehind: number;
	lapProgress: number;
}

export interface ParticipantTimingSectors {
	sectorTimeCurrentLap1: number;
	sectorTimeCurrentLap2: number;
	sectorTimeLastLap1: number;
	sectorTimeLastLap2: number;
	sectorTimeBestLap1: number;
	sectorTimeBestLap2: number;
	sectorTimeBest1: number;
	sectorTimeBest2: number;
	sectorTimeBest3: number;
}

export interface ParticipantInfo {
	carId: string;
	carName: string;
	playerName: string;
	participantIndex: number;
	lastNormalTrackStatusTime: number;
	lastCollisionTime: number;
	lastResetTime: number;
}

export interface ParticipantDamage {
	damageStates: number[];
	parts?: number[];
}

export interface Standing {
	slot: number;
	name: string;
	carId?: string;
	carName?: string;
	status: number;
	place: number;
	lap: number;
	health: number;
	trackStatus?: number;
	frags?: number;
	wrecks?: number;
	assists?: number;
	score?: number;
	points?: number;
	progress?: number;
	bestSectors?: [number | null, number | null, number | null];
	gap?: number;
	current?: number;
	last?: number;
	best?: number;
	leaderboard?: ParticipantLeaderboard;
	timing?: ParticipantTiming;
	sectors?: ParticipantTimingSectors;
	info?: ParticipantInfo;
	damage?: ParticipantDamage;
}

export interface RecoveryCar extends Standing {
	x: number;
	y?: number;
	extents?: [number, number, number];
	orientation?: [number, number, number, number];
	z: number;
	speed: number;
	tilt: number;
	state: CarState;
	reason: string;
	stopped: number;
	updated: string;
	score?: number;
	scoreFactors?: { label: string; points: number }[];
	incidentId?: string;
	incidentSince?: string;
	/** From recovery engine; omitted when HideBots already filtered the feed. */
	isBot?: boolean;
}

export interface RaceDetails {
	trackId: string;
	track: string;
	trackName?: string;
	distance?: number;
	trackLength?: number;
	laps: number;
	eventLength?: number;
	mode: number;
	gameMode?: number;
	damage: number;
	damageMode?: number;
	grid: number;
	gridSize?: number;
	remaining: number;
	gridSizeRemaining?: number;
	sectorCount?: number;
	sectorFract1?: number;
	sectorFract2?: number;
	sessionStatus?: number;
	status?: number;
	flags: number;
	gameStatus?: number;
	sessionMs?: number;
	clock: number;
}

/** PacketMain player-side block. */
export interface PlayerTelemetry {
	marshalFlagsPlayer: number;
	participantPlayerLeaderboard: ParticipantLeaderboard;
	participantPlayerTiming: ParticipantTiming;
	participantPlayerTimingSectors: ParticipantTimingSectors;
	participantPlayerInfo: ParticipantInfo;
	participantPlayerDamage: ParticipantDamage;
	carPlayer: Record<string, unknown>;
	playerStatusFlags: number;
	inputExtended: { flags: number; ffbForce: number };
}

/** Persistent track auto-learn (WR-73); ribbons only until UI acks that revision. */
export interface TrackLearnPoint {
	x: number;
	y: number;
	z: number;
}

export interface TrackLearnRibbon {
	points: TrackLearnPoint[];
	closed?: boolean;
	width: number; // world units, full width
}

export interface TrackLearn {
	trackId?: string;
	gameTrackId?: string;
	trackName?: string;
	/** track-previews basename (layout-aware; may differ from gameTrackId). */
	previewAssetId?: string;
	revision: number;
	binCount: number;
	sessionCount?: number;
	confidence?: number;
	dataDirBytes: number;
	/** Solid centerline ribbons (grow-as-driven; close only when lap nearly complete). */
	ribbons?: TrackLearnRibbon[];
	/** High-confidence baked white-mask PNG for tinted map image. */
	bakeReady?: boolean;
	bakeDataUrl?: string;
	bakeMinX?: number;
	bakeMaxX?: number;
	bakeMinZ?: number;
	bakeMaxZ?: number;
	/** Kept bake rows for this track (show on map when > 0). */
	bakeCount?: number;
	/** Durable sectors per LearnStoreID (survive races). */
	sectorLocked?: boolean;
	sectorHasFinish?: boolean;
	sectorFinishX?: number;
	sectorFinishZ?: number;
	sectorFinishHeading?: number;
	sectorPath?: TrackLearnPoint[];
	sectorPathWidth?: number;
	sectorPathClosed?: boolean;
	sectorOriginOffset?: number;
}

export interface TelemetrySnapshot {
	mode: 'live' | 'demo';
	connection: 'waiting' | 'live' | 'stale' | 'demo' | 'offline';
	cars: RecoveryCar[];
	standings?: Standing[];
	settings: DetectionSettings;
	sessionRacing?: boolean;
	raceEpoch?: number;
	localSlot?: number;
	/** Medic slots (PC + LAN; no cap). */
	medics?: number[];
	/** Built-in always-medics (code list; remapped by name each race). */
	alwaysMedics?: AlwaysMedic[];
	race?: RaceDetails;
	player?: PlayerTelemetry;
	participantVisibility?: number;
	message?: string;
	trackLearn?: TrackLearn;
}

/**
 * Display medic slots: self is view-driven only (auto-medic in recovery, never in race).
 * Other players keep name-based / always-medic marks from the feed.
 */
export function effectiveMedicSlots(
	medics: readonly number[] | undefined,
	localSlot: number | undefined | null,
	view: string | undefined,
): Set<number> {
	const set = new Set(medics ?? []);
	if (localSlot == null || !Number.isFinite(localSlot)) return set;
	if (view === 'race') set.delete(localSlot);
	else set.add(localSlot);
	return set;
}

export interface PhoneAccess {
	lan: boolean;
	urls: string[];
	readOnly?: boolean;
	listening?: boolean;
	error?: string;
}
