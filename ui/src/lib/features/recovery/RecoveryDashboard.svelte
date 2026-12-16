<script lang="ts">
	import { onMount } from 'svelte';
	import {
		fetchDataDirBytes,
		openDataDir,
		getPhoneAccess,
		saveDetectionSettings,
		setLanEnabled,
		setMode,
		setUrgentBadge,
		subscribeTelemetry,
		toggleMedic,
		unmarkMedic,
	} from './client';
	import type { PhoneAccess } from './telemetry';
	import {
		browseTelemetryConfig,
		completeSetup,
		enableTelemetryAt,
		findTelemetryConfig,
		hasDesktopBridge,
		onOpenSettingsRequest,
		probeTelemetry,
		probeTelemetryAt,
		restoreTelemetryBackup,
	} from './telemetrySetup';
	import { onDesktopBridgeChange } from './desktopBridge';
	import {
		applyUpdate,
		checkForUpdates,
		getAppVersion,
		lastUpdateStatus,
		onUpdateChecking,
		onUpdateStatus,
		releaseNotes,
		type UpdateStatus,
	} from './updates/updates';
	import UpdateAvailableBanner from './updates/UpdateAvailableBanner.svelte';
	import UpdateDownloadSheet from './updates/UpdateDownloadSheet.svelte';
	import WhatsNewSheet from './updates/WhatsNewSheet.svelte';
	import { dismissUpdateVersion, dismissedUpdateVersion } from './updates/updateBannerDismiss';
	import { markWhatsNewSeen, seenWhatsNewVersion } from './updates/whatsNewDismiss';
	import { setCommittedDocumentTheme } from '#lib/features/appearance/themeHover';
	import carPreviewIDs from './map/carPreviewIDs.json';
	import trackPreviews from './map/trackPreviewManifest.json';
	import DashSmoke from '#lib/components/DashSmoke.svelte';
	import BrandMark from '#lib/components/BrandMark.svelte';
	import BrandWordmark from '#lib/components/BrandWordmark.svelte';
	import TitleBar from '#lib/components/TitleBar.svelte';
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import { mountRescueMap } from './map/rescue-map';
	import type { UpdateHeaderPhase } from './updates/UpdateHeaderControls.svelte';
	import SettingsDialog from './SettingsDialog.svelte';
	import MedicRosterSheet from './MedicRosterSheet.svelte';
	import DeviceViewPopover from './DeviceViewPopover.svelte';
	import TrackMapPanel from './map/TrackMapPanel.svelte';
	import DashboardAside from './DashboardAside.svelte';
	import RaceViewPanels from './RaceViewPanels.svelte';
	import { clock } from './timingDisplay';
	import { fieldCompletedLaps } from './laps';
	import {
		advanceBetweenRacePlayback,
		cycleSlidesForAssets,
		emptyBetweenRaceAssets,
		isBetweenRaceMoment,
		isGamePaused,
		isSessionCountdown,
		isSessionPostRace,
		isSessionPreRace,
		onceSlidesForPack,
		replaySeconds,
		shouldShowBetweenRaceSlideshow,
		slideDurationMs,
		slidesForPack,
		type BetweenRaceAssets,
		type BetweenRacePack,
		type BetweenRaceSlide,
	} from './betweenRace';
	import { fetchBetweenRaceLoadingAssets } from './client';
	import {
		effectiveMedicSlots,
		type DashboardView,
		type DetectionSettings,
		type DisplayMode,
		type RaceDetails,
		type RecoveryCar,
		type Standing,
		type TelemetrySnapshot,
	} from './telemetry';

	type DockDrag = { id: number; start: number; size: number; span: number };
	const defaults: DetectionSettings = {
		cautionSeconds: 1,
		alertSeconds: 3.5,
		speedThreshold: 3,
		hideBots: false,
		speedUnit: 'km/h',
		muteAlertSound: false,
		drawTrackOutline: false,
		hideLearningOutline: false,
		hideTrails: false,
		hideWreckedCars: false,
		hideFinishedRacers: false,
		mapDriverUp: false,
		trailOpacityPct: 70,
		trailLengthM: 500,
		trackColour: '#9aa8b0e0',
		fieldColour: '#45d4ac',
		medicColour: '#55c3feff',
		urgentColour: '#f85e63',
		warningColour: '#ffc66e',
		sectorColour: '#9ca6adb3',
		finishColour: '#ff6268e6',
		startColour: '#5ec8ffe6',
		racerMarkerStyle: 'sedan',
		medicMarkerStyle: 'wrecker',
		racerMarkerOpacityPct: 100,
		racerMarkerSizePct: 100,
		medicMarkerOpacityPct: 100,
		medicMarkerSizePct: 100,
		racerMarkerHideOutline: false,
		medicMarkerHideOutline: false,
		racerOverlaySizePct: 100,
		racerOverlayOffsetE: 0,
		racerOverlayOffsetN: 0,
		racerOverlayHideOutline: false,
		racerOverlayHide: false,
		medicOverlaySizePct: 100,
		medicOverlayOffsetE: 0,
		medicOverlayOffsetN: 0,
		medicOverlayHideOutline: true,
		medicOverlayHide: true,
		theme: 'wreckscope',
		mode: 'system',
		view: 'recovery',
		lanEnabled: false,
		hideToTray: false,
		betweenRaceReplaySeconds: 30,
		betweenRaceResultsSeconds: 20,
		betweenRaceSlideshowSeconds: 20,
	};

	type DeviceListenState = 'off' | 'online' | 'error';

	function normalizeView(value?: string): DashboardView {
		return value === 'race' ? 'race' : 'recovery';
	}

	/** Canonical colour compare (#RGB / #RGBA; trailing ff alpha ignored). */
	function colourKey(value: string | undefined, fallback = ''): string {
		const raw = (value || fallback || '').trim().toLowerCase();
		const m = raw.match(/^#([0-9a-f]{6})([0-9a-f]{2})?$/);
		if (!m) return raw;
		const rgb = `#${m[1]}`;
		if (!m[2] || m[2] === 'ff') return rgb;
		return `${rgb}${m[2]}`;
	}

	function sameColour(a: string | undefined, b: string | undefined, fallback: string): boolean {
		return colourKey(a, fallback) === colourKey(b, fallback);
	}

	function withNormalizedSettings(settings: DetectionSettings): DetectionSettings {
		return {
			...settings,
			view: normalizeView(settings.view),
			theme: settings.theme || defaults.theme,
			mode: (settings.mode || defaults.mode) as DisplayMode,
			// Always persist explicit colour fields so stream round-trips cannot drop them.
			fieldColour: settings.fieldColour || defaults.fieldColour,
			medicColour: settings.medicColour || defaults.medicColour,
			urgentColour: settings.urgentColour || defaults.urgentColour,
			warningColour: settings.warningColour || defaults.warningColour,
			sectorColour: settings.sectorColour || defaults.sectorColour,
			finishColour: settings.finishColour || defaults.finishColour,
			startColour: settings.startColour || defaults.startColour,
			trackColour: settings.trackColour || defaults.trackColour,
			racerMarkerStyle: settings.racerMarkerStyle || defaults.racerMarkerStyle,
			medicMarkerStyle: settings.medicMarkerStyle || defaults.medicMarkerStyle,
			racerMarkerOpacityPct: normalizeMarkerOpacityPct(
				settings.racerMarkerOpacityPct,
				defaults.racerMarkerOpacityPct,
			),
			racerMarkerSizePct: normalizeMarkerSizePct(
				settings.racerMarkerSizePct,
				defaults.racerMarkerSizePct,
				MARKER_BODY_SIZE,
			),
			medicMarkerOpacityPct: normalizeMarkerOpacityPct(
				settings.medicMarkerOpacityPct,
				defaults.medicMarkerOpacityPct,
			),
			medicMarkerSizePct: normalizeMarkerSizePct(
				settings.medicMarkerSizePct,
				defaults.medicMarkerSizePct,
				MARKER_BODY_SIZE,
			),
			racerOverlaySizePct: normalizeMarkerSizePct(
				settings.racerOverlaySizePct,
				defaults.racerOverlaySizePct,
				MARKER_OVERLAY_SIZE,
			),
			medicOverlaySizePct: normalizeMarkerSizePct(
				settings.medicOverlaySizePct,
				defaults.medicOverlaySizePct,
				MARKER_OVERLAY_SIZE,
			),
			racerOverlayOffsetE: normalizeMarkerOverlayOffset(
				settings.racerOverlayOffsetE,
				defaults.racerOverlayOffsetE,
			),
			racerOverlayOffsetN: normalizeMarkerOverlayOffset(
				settings.racerOverlayOffsetN,
				defaults.racerOverlayOffsetN,
			),
			medicOverlayOffsetE: normalizeMarkerOverlayOffset(
				settings.medicOverlayOffsetE,
				defaults.medicOverlayOffsetE,
			),
			medicOverlayOffsetN: normalizeMarkerOverlayOffset(
				settings.medicOverlayOffsetN,
				defaults.medicOverlayOffsetN,
			),
			racerMarkerHideOutline: !!settings.racerMarkerHideOutline,
			medicMarkerHideOutline: !!settings.medicMarkerHideOutline,
			racerOverlayHideOutline: !!settings.racerOverlayHideOutline,
			medicOverlayHideOutline: !!settings.medicOverlayHideOutline,
			racerOverlayHide: !!settings.racerOverlayHide,
			medicOverlayHide: !!settings.medicOverlayHide,
			hideLearningOutline: !!settings.hideLearningOutline,
			hideTrails: !!settings.hideTrails,
			hideWreckedCars: !!settings.hideWreckedCars,
			hideFinishedRacers: !!settings.hideFinishedRacers,
			mapDriverUp: !!settings.mapDriverUp,
			trailOpacityPct: normalizeTrailOpacityPct(settings.trailOpacityPct, defaults.trailOpacityPct),
			trailLengthM: normalizeTrailLengthM(settings.trailLengthM, defaults.trailLengthM),
			betweenRaceReplaySeconds: clampInt(
				settings.betweenRaceReplaySeconds,
				10,
				60,
				defaults.betweenRaceReplaySeconds ?? 30,
			),
			betweenRaceResultsSeconds: clampInt(
				settings.betweenRaceResultsSeconds,
				10,
				40,
				defaults.betweenRaceResultsSeconds ?? 20,
			),
			betweenRaceSlideshowSeconds: clampInt(
				settings.betweenRaceSlideshowSeconds,
				10,
				60,
				defaults.betweenRaceSlideshowSeconds ?? 20,
			),
		};
	}

	function clampInt(n: number | undefined, min: number, max: number, fallback: number) {
		const v = Math.round(Number(n));
		if (Number.isFinite(v) && v >= min && v <= max) return v;
		return fallback;
	}

	function normalizeTrailOpacityPct(value: number | undefined, fallback = 70) {
		const n = Math.round(Number(value));
		if (Number.isFinite(n) && n >= 1 && n <= 100) return n;
		const f = Math.round(Number(fallback));
		if (Number.isFinite(f) && f >= 1 && f <= 100) return f;
		return 70;
	}

	function normalizeTrailLengthM(value: number | undefined, fallback = 500) {
		const n = Math.round(Number(value));
		if (Number.isFinite(n) && n >= 200 && n <= 4000) return n;
		const f = Math.round(Number(fallback));
		if (Number.isFinite(f) && f >= 200 && f <= 4000) return f;
		return 500;
	}

	function normalizeMarkerOpacityPct(value: number | undefined, fallback = 100) {
		const n = Math.round(Number(value));
		if (Number.isFinite(n) && n >= 5 && n <= 100) return n;
		const f = Math.round(Number(fallback));
		if (Number.isFinite(f) && f >= 5 && f <= 100) return f;
		return 100;
	}

	const MARKER_BODY_SIZE = { min: 25, max: 300 };
	const MARKER_OVERLAY_SIZE = { min: 40, max: 200 };

	function normalizeMarkerSizePct(
		value: number | undefined,
		fallback = 100,
		bounds: { min: number; max: number } = MARKER_BODY_SIZE,
	) {
		const n = Math.round(Number(value));
		if (Number.isFinite(n) && n >= bounds.min && n <= bounds.max) return n;
		const f = Math.round(Number(fallback));
		if (Number.isFinite(f) && f >= bounds.min && f <= bounds.max) return f;
		return 100;
	}

	function normalizeMarkerOverlayOffset(value: number | undefined, fallback = 0) {
		const n = Math.round(Number(value));
		if (Number.isFinite(n) && n >= -20 && n <= 20) return n;
		const f = Math.round(Number(fallback));
		if (Number.isFinite(f) && f >= -20 && f <= 20) return f;
		return 0;
	}

	function settingsFormEqual(a: DetectionSettings, b: DetectionSettings) {
		return (
			a.cautionSeconds === b.cautionSeconds &&
			a.alertSeconds === b.alertSeconds &&
			a.speedThreshold === b.speedThreshold &&
			a.hideBots === b.hideBots &&
			a.speedUnit === b.speedUnit &&
			a.muteAlertSound === b.muteAlertSound &&
			Boolean(a.drawTrackOutline) === Boolean(b.drawTrackOutline) &&
			Boolean(a.hideLearningOutline) === Boolean(b.hideLearningOutline) &&
			Boolean(a.hideTrails) === Boolean(b.hideTrails) &&
			Boolean(a.hideWreckedCars) === Boolean(b.hideWreckedCars) &&
			Boolean(a.hideFinishedRacers) === Boolean(b.hideFinishedRacers) &&
			Boolean(a.mapDriverUp) === Boolean(b.mapDriverUp) &&
			normalizeTrailOpacityPct(a.trailOpacityPct) === normalizeTrailOpacityPct(b.trailOpacityPct) &&
			normalizeTrailLengthM(a.trailLengthM) === normalizeTrailLengthM(b.trailLengthM) &&
			(a.trackColour || '') === (b.trackColour || '') &&
			sameColour(a.fieldColour, b.fieldColour, defaults.fieldColour || '') &&
			sameColour(a.medicColour, b.medicColour, defaults.medicColour || '') &&
			sameColour(a.urgentColour, b.urgentColour, defaults.urgentColour || '') &&
			sameColour(a.warningColour, b.warningColour, defaults.warningColour || '') &&
			sameColour(a.sectorColour, b.sectorColour, defaults.sectorColour || '') &&
			sameColour(a.finishColour, b.finishColour, defaults.finishColour || '') &&
			sameColour(a.startColour, b.startColour, defaults.startColour || '') &&
			(a.racerMarkerStyle || defaults.racerMarkerStyle) ===
				(b.racerMarkerStyle || defaults.racerMarkerStyle) &&
			(a.medicMarkerStyle || defaults.medicMarkerStyle) ===
				(b.medicMarkerStyle || defaults.medicMarkerStyle) &&
			normalizeMarkerOpacityPct(a.racerMarkerOpacityPct) ===
				normalizeMarkerOpacityPct(b.racerMarkerOpacityPct) &&
			normalizeMarkerSizePct(a.racerMarkerSizePct, 100, MARKER_BODY_SIZE) ===
				normalizeMarkerSizePct(b.racerMarkerSizePct, 100, MARKER_BODY_SIZE) &&
			normalizeMarkerOpacityPct(a.medicMarkerOpacityPct) ===
				normalizeMarkerOpacityPct(b.medicMarkerOpacityPct) &&
			normalizeMarkerSizePct(a.medicMarkerSizePct, 100, MARKER_BODY_SIZE) ===
				normalizeMarkerSizePct(b.medicMarkerSizePct, 100, MARKER_BODY_SIZE) &&
			normalizeMarkerSizePct(a.racerOverlaySizePct, 100, MARKER_OVERLAY_SIZE) ===
				normalizeMarkerSizePct(b.racerOverlaySizePct, 100, MARKER_OVERLAY_SIZE) &&
			normalizeMarkerSizePct(a.medicOverlaySizePct, 100, MARKER_OVERLAY_SIZE) ===
				normalizeMarkerSizePct(b.medicOverlaySizePct, 100, MARKER_OVERLAY_SIZE) &&
			normalizeMarkerOverlayOffset(a.racerOverlayOffsetE) ===
				normalizeMarkerOverlayOffset(b.racerOverlayOffsetE) &&
			normalizeMarkerOverlayOffset(a.racerOverlayOffsetN) ===
				normalizeMarkerOverlayOffset(b.racerOverlayOffsetN) &&
			normalizeMarkerOverlayOffset(a.medicOverlayOffsetE) ===
				normalizeMarkerOverlayOffset(b.medicOverlayOffsetE) &&
			normalizeMarkerOverlayOffset(a.medicOverlayOffsetN) ===
				normalizeMarkerOverlayOffset(b.medicOverlayOffsetN) &&
			Boolean(a.racerMarkerHideOutline) === Boolean(b.racerMarkerHideOutline) &&
			Boolean(a.medicMarkerHideOutline) === Boolean(b.medicMarkerHideOutline) &&
			Boolean(a.racerOverlayHideOutline) === Boolean(b.racerOverlayHideOutline) &&
			Boolean(a.medicOverlayHideOutline) === Boolean(b.medicOverlayHideOutline) &&
			Boolean(a.racerOverlayHide) === Boolean(b.racerOverlayHide) &&
			Boolean(a.medicOverlayHide) === Boolean(b.medicOverlayHide) &&
			Boolean(a.hideToTray) === Boolean(b.hideToTray) &&
			a.theme === b.theme &&
			a.mode === b.mode &&
			normalizeView(a.view) === normalizeView(b.view) &&
			clampInt(a.betweenRaceReplaySeconds, 10, 60, 30) ===
				clampInt(b.betweenRaceReplaySeconds, 10, 60, 30) &&
			clampInt(a.betweenRaceResultsSeconds, 10, 40, 20) ===
				clampInt(b.betweenRaceResultsSeconds, 10, 40, 20) &&
			clampInt(a.betweenRaceSlideshowSeconds, 10, 60, 20) ===
				clampInt(b.betweenRaceSlideshowSeconds, 10, 60, 20)
		);
	}

	let snapshot = $state<TelemetrySnapshot>({
		mode: 'live',
		connection: 'waiting',
		cars: [],
		settings: defaults,
	});
	let driverUpMap = $state(false); // north-up default; synced from settings.mapDriverUp
	let elevatedMap = $state(false);
	let dismissed = $state(new Set<string>());
	let mapRoot: HTMLDivElement;
	let map: ReturnType<typeof mountRescueMap> | undefined;
	/** Last race board held for hub panels between races (feed standings go stale ~2s). */
	let heldHub = $state<{
		standings: Standing[];
		race?: RaceDetails;
		raceEpoch?: number;
	} | null>(null);
	let betweenRacePack = $state<BetweenRacePack | null>(null);
	let betweenRaceSlide = $state<BetweenRaceSlide | null>(null);
	let betweenRaceAssets = $state<BetweenRaceAssets>(emptyBetweenRaceAssets());
	/** After once slides finish, cycle screenshots/collage/gameart. */
	let betweenRaceInCycle = $state(false);
	/** Once playlist finished; waiting for cycle assets or holding last once slide. */
	let betweenRaceOnceDone = $state(false);
	let betweenRaceAssetsGen = 0;
	let betweenRaceTimer: ReturnType<typeof setTimeout> | undefined;
	let betweenRaceTimerToken = 0;
	/** Stay out of slides through pause even if the race blob ages out. */
	let pauseHold = $state(false);
	let compactLayout = $state(false),
		leaderboardOpen = $state(false),
		raceDetailsOpen = $state(false);
	let landscape = $state(false),
		portraitDock = $state(29),
		landscapeDock = $state(30);
	let dockDrag: DockDrag | null = null;
	let dockSize = $derived(landscape ? landscapeDock : portraitDock);
	function resizeDock(value: number) {
		const size = Math.round(Math.max(18, Math.min(55, value)));
		if (landscape) landscapeDock = size;
		else portraitDock = size;
	}
	function startDockDrag(event: PointerEvent & { currentTarget: HTMLDivElement }) {
		if (event.button !== 0) return;
		const handle = event.currentTarget;
		const bounds = handle.parentElement?.getBoundingClientRect();
		if (!bounds) return;
		dockDrag = {
			id: event.pointerId,
			start: landscape ? event.clientX : event.clientY,
			size: dockSize,
			span: landscape ? bounds.width : bounds.height,
		};
		handle.setPointerCapture(event.pointerId);
	}
	function dragDock(event: PointerEvent) {
		if (dockDrag?.id !== event.pointerId) return;
		const position = landscape ? event.clientX : event.clientY;
		resizeDock(dockDrag.size + ((dockDrag.start - position) * 100) / dockDrag.span);
	}
	function resizeDockWithKey(event: KeyboardEvent) {
		const more = landscape ? 'ArrowLeft' : 'ArrowUp',
			less = landscape ? 'ArrowRight' : 'ArrowDown';
		if (![more, less, 'Home', 'End'].includes(event.key)) return;
		event.preventDefault();
		resizeDock(
			event.key === 'Home'
				? 18
				: event.key === 'End'
					? 55
					: dockSize + (event.key === more ? 3 : -3),
		);
	}
	let settingsOpen = $state(false),
		phoneOpen = $state(false);
	/** AppData size — loaded only when Settings opens (not live telemetry). */
	let dataDirBytes = $state(0);
	let streamReady = $state(false);
	/** Reactive: Windows injects `_wails` after first paint; chrome.webview is early. */
	let desktopBridge = $state(hasDesktopBridge());
	let speedUnit = $derived(snapshot.settings.speedUnit ?? 'km/h');
	// Phone: veil while desktop setup unfinished or stream down.
	let phoneVeil = $derived(
		!desktopBridge &&
			(snapshot.connection === 'offline' ||
				(streamReady && !snapshot.settings.setupCompleted)),
	);
	let veilMessage = $derived(
		snapshot.connection === 'offline' ? 'Disconnected' : 'Awaiting setup',
	);
	const previews = new Set(carPreviewIDs);
	function carPreview(id?: string) {
		const model = id?.split(':')[0];
		return model && previews.has(model) ? '/car-previews/' + model + '_default.png' : '';
	}
	let notice = $state(''),
		qrURL = $state(''),
		qrStatus = $state(''),
		deviceListenState = $state<DeviceListenState>('off'),
		deviceBusy = $state(false),
		deviceWarn = $state('');
	let configPath = $state('');
	let configNotice = $state('');
	let configHasBackup = $state(false);
	let configBusy = $state(false);
	let configReady = $state(false);
	let configValid = $state(false);
	let configReadyPath = $state('');
	let configProbed = $state(false);
	let configLooksReady = $derived(
		configReady && configValid && configPath.trim() !== '' && configPath.trim() === configReadyPath.trim(),
	);
	let configShowConfigure = $derived(configValid && !configLooksReady);
	let configPathSelected = $derived(configPath.trim() !== '');
	let configPathTone = $derived(
		(!configPathSelected ? 'none' : configValid ? 'ok' : 'bad') as 'none' | 'ok' | 'bad',
	);
	/** Show Find when empty or the pick failed validation. */
	let configShowFind = $derived(!configPathSelected || !configValid);
	let settingsPersistTimer: ReturnType<typeof setTimeout> | undefined;
	let settingsSaveGen = 0;
	/** Optimistic settings until the stream confirms. */
	let awaitedSettings: DetectionSettings | null = null;
	let appVersion = $state('');
	let updateStatus = $state<UpdateStatus | null>(null);
	let updateBusy = $state(false);
	let updateChecking = $state(false);
	let updateApplyError = $state('');
	let updateBannerDismissed = $state(dismissedUpdateVersion());
	let updateBannerSessionHide = $state(false);
	let downloadSheetOpen = $state(false);
	let downloadSheetNotes = $state('');
	let downloadSheetLatest = $state('');
	let whatsNewOpen = $state(false);
	/** True until What’s new is dismissed or skipped — keeps first-run Settings behind it. */
	let whatsNewPending = $state(hasDesktopBridge());
	/** Ensures maybeShowWhatsNew only schedules once (pending alone must not block scheduling). */
	let whatsNewScheduled = $state(false);
	let whatsNewVersion = $state('');
	let whatsNewNotes = $state('');
	let whatsNewSeen = $state(seenWhatsNewVersion());
	/** Settings was open when a higher sheet took over; reopen after that sheet closes if needed. */
	let reopenSettingsAfterSheet = $state(false);
	/** Optimistic live/demo until the stream confirms. */
	let awaitedFeedMode: 'live' | 'demo' | null = null;
	let liveSettings = $derived(withNormalizedSettings(snapshot.settings));
	/** Desktop first-run UX while setupCompleted is false (independent of stream). */
	let firstRunSetup = $derived(desktopBridge && !liveSettings.setupCompleted);
	/** Desktop first-run: keep Settings open until setupCompleted. */
	let setupIncomplete = $derived(firstRunSetup && streamReady);
	/** Desktop: bad/missing Config → open Settings and highlight. */
	let configNeedsAttention = $derived(
		desktopBridge && streamReady && configProbed && !configLooksReady,
	);
	/** First-run or broken Config: emphasize the Config section. */
	let configHighlighted = $derived(firstRunSetup || configNeedsAttention);
	/** Soften other Settings sections until telemetry Config is ready on first run. */
	let settingsSecondary = $derived(firstRunSetup && !configLooksReady);
	let settingsDialogTitle = $derived(firstRunSetup ? 'Set up WreckScope' : 'Settings');
	/** Dim dash until Config is ready; header stays usable. */
	let configSmoke = $derived(configNeedsAttention);
	let dashSmoked = $derived(phoneVeil || configSmoke);
	let configSectionEl: HTMLElement | undefined = $state();
	let raceView = $derived(normalizeView(liveSettings.view) === 'race');
	let systemDark = $state(
		typeof matchMedia === 'function' ? matchMedia('(prefers-color-scheme: dark)').matches : true,
	);
	$effect(() => {
		const theme = liveSettings.theme || defaults.theme;
		const mode = (liveSettings.mode || defaults.mode) as DisplayMode;
		const dark = mode === 'dark' || (mode === 'system' && systemDark);
		setCommittedDocumentTheme(theme);
		document.documentElement.dataset.mode = dark ? 'dark' : 'light';
		document.documentElement.classList.toggle('dark', dark);
	});
	let lastAlerts = new Set<string | number>();
	let audio: AudioContext | undefined;
	const stateLabels = {
		moving: 'Moving',
		slow: 'Stopped',
		caution: 'Possible stuck',
		alert: 'Needs help',
		out: 'Out of race',
	};
	/** Live pose + racing/finished/DNF (2–8) + lobby/pose for pre-green; matches mapCars. */
	let visibleCars = $derived(
		snapshot.cars.filter((c) => {
			if (!Number.isFinite(c.x) || !Number.isFinite(c.z)) return false;
			const s = c.status;
			if (s === 2) {
				if (c.health === 0) return !liveSettings.hideWreckedCars;
				return true;
			}
			if (s === 3) return !liveSettings.hideFinishedRacers;
			if (s >= 4 && s <= 8) return !liveSettings.hideWreckedCars;
			if (s === 1 || s === 9) return true;
			return false;
		}),
	);
	let incidents = $derived(
		visibleCars
			.filter(
				(c) =>
					c.slot !== snapshot.localSlot &&
					(!c.incidentId || !dismissed.has(c.incidentId)) &&
					['alert', 'caution'].includes(c.state),
			)
			.sort(
				(a, b) =>
					Number(b.state === 'alert') - Number(a.state === 'alert') || b.stopped - a.stopped,
			),
	);
	let alerts = $derived(incidents.filter((c) => c.state === 'alert').length);
	let cautions = $derived(incidents.filter((c) => c.state === 'caution').length);
	$effect(() => {
		if (!desktopBridge) return;
		void setUrgentBadge(alerts);
	});
	let race = $derived(snapshot.race);
	let carsBySlot = $derived(new Map(snapshot.cars.map((car) => [car.slot, car])));
	let standings = $derived<Standing[]>(snapshot.standings ?? snapshot.cars);
	/** Hub keeps last-known board between races; live race uses the feed. */
	let hubStandings = $derived<Standing[]>(
		standings.length
			? standings
			: !snapshot.sessionRacing && heldHub?.standings.length
				? heldHub.standings
				: standings,
	);
	let hubRace = $derived(
		race ?? (!snapshot.sessionRacing ? heldHub?.race : undefined),
	);
	/** Track/race present — don’t cover the map with the empty prompt pre-green. */
	let hasMapContext = $derived(
		!!(
			snapshot.race ||
			hubRace ||
			snapshot.trackLearn?.trackId ||
			(snapshot.trackLearn?.ribbons?.length ?? 0) > 0
		),
	);
	let slideshowActive = $derived(
		!pauseHold &&
			shouldShowBetweenRaceSlideshow(
				snapshot.sessionRacing,
				snapshot.connection,
				snapshot.mode,
				betweenRacePack,
				snapshot.race ?? betweenRacePack?.race,
				betweenRaceAssets,
				snapshot,
			) &&
			!!betweenRaceSlide,
	);
	let betweenRaceReplaySec = $derived(replaySeconds(liveSettings));
	let localCar = $derived(
		snapshot.localSlot != null ? carsBySlot.get(snapshot.localSlot) : undefined,
	);
	let localStanding = $derived(
		snapshot.localSlot != null
			? standings.find((s) => s.slot === snapshot.localSlot)
			: undefined,
	);
	let connectionLabel = $derived(
		snapshot.mode === 'demo'
			? 'Demo'
			: snapshot.connection === 'live'
				? 'Live'
				: snapshot.connection === 'stale'
					? 'Feed lost'
					: snapshot.connection === 'offline'
						? 'Disconnected'
						: 'Waiting',
	);
	let feedConnection = $derived(
		snapshot.mode === 'demo' ? 'demo' : snapshot.connection,
	);
	let feedCarCount = $derived(visibleCars.length);
	let followedSlot = $state<number | null>(null);
	let medicSlots = $derived(
		effectiveMedicSlots(snapshot.medics, snapshot.localSlot, liveSettings.view),
	);
	let alwaysMedics = $derived(snapshot.alwaysMedics ?? []);
	let alwaysMedicNames = $derived(new Set(alwaysMedics.map((m) => m.name)));
	function toggleFollow(slot: number) {
		followedSlot = followedSlot === slot ? null : slot;
		map?.follow(followedSlot);
	}
	async function markMedic(slot: number) {
		// Self medic is view-driven only — never click-toggle the local driver.
		if (snapshot.localSlot != null && slot === snapshot.localSlot) return;
		try {
			const medics = await toggleMedic(slot);
			snapshot = { ...snapshot, medics };
			map?.update(snapshot, dismissed, speedUnit);
		} catch (error) {
			console.warn('Medic toggle', error);
		}
	}
	async function unmarkMedicByName(name: string) {
		try {
			const medics = await unmarkMedic(name);
			snapshot = {
				...snapshot,
				medics,
				settings: withNormalizedSettings({
					...snapshot.settings,
					medics: (snapshot.settings.medics ?? []).filter((m) => m.name !== name),
				}),
			};
			map?.update(snapshot, dismissed, speedUnit);
		} catch (error) {
			notice = error instanceof Error ? error.message : String(error);
		}
	}
	/** Completed laps (0 on grid) — not Pino’s 1-based racing lap index. */
	let currentLap = $derived(fieldCompletedLaps(hubStandings));
	let fastestDriver = $derived(
		hubStandings.reduce<Standing | undefined>(
			(best, car) =>
				car.best != null && (best?.best == null || car.best < best.best) ? car : best,
			undefined,
		),
	);
	const driverStatuses = [
		'—',
		'Lobby',
		'Racing',
		'Finished',
		'Eliminated',
		'Disqualified',
		'Retired',
		'Timed out',
		'Wrecked',
	];
	const trackStatuses = ['Normal', 'Out of sectors', 'Wrong sector', 'Wrong direction'];
	let trackImage = $derived.by(() => {
		const id = snapshot.trackLearn?.previewAssetId || hubRace?.trackId || race?.trackId;
		const file = id ? id + '.png' : '';
		return file && Object.hasOwn(trackPreviews, file) ? '/track-previews/' + file : '';
	});

	function clearBetweenRaceTimer() {
		betweenRaceTimerToken++;
		if (betweenRaceTimer !== undefined) {
			clearTimeout(betweenRaceTimer);
			betweenRaceTimer = undefined;
		}
	}

	function setBetweenRaceSlideUi(next: BetweenRaceSlide | null) {
		betweenRaceSlide = next;
		map?.setBetweenRaceSlide(next);
	}

	/** Timer must not live in $effect — liveSettings/pack identity changes every feed tick and was resetting forever. */
	function scheduleBetweenRaceAdvance() {
		clearBetweenRaceTimer();
		if (pauseHold || !betweenRacePack || !betweenRaceSlide) return;
		if (
			!shouldShowBetweenRaceSlideshow(
				snapshot.sessionRacing,
				snapshot.connection,
				snapshot.mode,
				betweenRacePack,
				snapshot.race ?? betweenRacePack.race,
				betweenRaceAssets,
				snapshot,
			)
		) {
			return;
		}
		const slide = betweenRaceSlide;
		const ms = slideDurationMs(slide, snapshot.settings);
		const token = betweenRaceTimerToken;
		betweenRaceTimer = setTimeout(() => {
			if (token !== betweenRaceTimerToken) return;
			betweenRaceTimer = undefined;
			const pack = betweenRacePack;
			if (!pack || !betweenRaceSlide) return;
			const step = advanceBetweenRacePlayback(
				betweenRaceSlide,
				betweenRaceInCycle,
				pack,
				betweenRaceAssets,
			);
			if (step.hold) {
				// Once done (or cycle empty) — keep current slide; assets arrival can start cycle.
				betweenRaceOnceDone = true;
				return;
			}
			if (step.inCycle) {
				betweenRaceInCycle = true;
				betweenRaceOnceDone = true;
			}
			setBetweenRaceSlideUi(step.slide);
			scheduleBetweenRaceAdvance();
		}, ms);
	}

	function enterCycleIfReady() {
		const cycle = cycleSlidesForAssets(betweenRaceAssets);
		if (!cycle.length || !betweenRacePack) return false;
		if (!betweenRaceOnceDone && onceSlidesForPack(betweenRacePack).length) return false;
		betweenRaceInCycle = true;
		betweenRaceOnceDone = true;
		setBetweenRaceSlideUi(cycle[0]);
		scheduleBetweenRaceAdvance();
		return true;
	}
	const modes = ['Banger Race', 'Deathmatch', 'Last Man Standing'];
	const damageModes = ['Wrecker', 'Normal', 'Realistic'];
	const marshalFlags = [
		[1, 'Green'],
		[2, 'Last lap'],
		[4, 'Finish'],
		[8, 'Disqualified'],
		[16, 'Meatball'],
		[32, 'Warning'],
		[64, 'Blue'],
		[128, 'White'],
		[16384, 'Countdown'],
		[32768, 'Countdown'],
	] as const;
	let flags = $derived(
		hubRace
			? [
					...new Set(
						marshalFlags
							.filter(([bit]) => (hubRace?.flags ?? 0) & bit)
							.map(([, label]) => label),
					),
				].join(' · ') || (hubRace.flags === 0 ? 'Clear' : `0x${hubRace.flags.toString(16)}`)
			: '—',
	);
	let raceState = $derived(
		snapshot.mode === 'demo'
			? 'Demo'
			: snapshot.connection !== 'live'
				? 'Waiting'
				: isGamePaused(snapshot.race ?? hubRace)
					? 'Paused'
					: !hubRace
						? 'Waiting for race data'
						: slideshowActive
							? 'Next race loading'
							: hubRace.flags & 4
								? 'Finished'
								: isSessionCountdown(snapshot.race ?? hubRace)
									? 'Countdown'
									: snapshot.sessionRacing
										? 'Racing'
										: hubRace.clock <= 0
											? 'Lobby'
											: 'Race clock stopped',
	);
	let raceRows = $derived([
		['Track name', hubRace?.track || '—'],
		['Track ID', hubRace?.trackId || '—'],
		['Track distance', hubRace?.distance != null ? hubRace.distance.toFixed(1) + ' m' : '—'],
		['Laps', (hubRace?.laps ?? 0) > 0 ? hubRace?.laps + ' laps' : '—'],
		['Mode', modes[hubRace?.mode ?? -1] ?? '—'],
		['Damage', damageModes[hubRace?.damage ?? -1] ?? '—'],
		['Timer', hubRace ? (Math.max(0, hubRace.clock) / 1000).toFixed(3) + 's' : '—'],
		[
			'Best lap',
			fastestDriver
				? clock(fastestDriver.best) + (fastestDriver.name ? ' (' + fastestDriver.name + ')' : '')
				: '—',
		],
		['Grid', hubRace?.grid ? `${hubRace.remaining} / ${hubRace.grid} cars` : '—'],
		['Race status', raceState],
		['Flags', flags],
	]);
	let mapStatus = $derived(
		snapshot.message
			? [snapshot.message, 'Restart WreckScope after freeing the port.']
			: snapshot.connection === 'live'
				? ['Game connected', 'Waiting for live car positions. Enter a race to see cars.']
				: snapshot.connection === 'stale'
					? ['Telemetry stopped', 'Check that the game is still running.']
					: snapshot.connection === 'offline'
						? ['Dashboard disconnected', 'Waiting to reconnect to WreckScope.']
						: snapshot.mode === 'demo'
							? ['Starting demo', 'Waiting for simulated cars.']
							: ['Waiting for Wreckfest 2', 'Start the game and enter a race.'],
	);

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
	let incidentHistory = $state<IncidentRecord[]>([]);

	function recordIncidents(next: TelemetrySnapshot, sessionChanged: boolean) {
		const active = new Set<string>();
		for (const car of next.cars) {
			const id = car.incidentId;
			if (!id || car.slot === next.localSlot || (car.state !== 'caution' && car.state !== 'alert'))
				continue;
			active.add(id);
			const existing = incidentHistory.find((entry) => entry.id === id);
			if (
				existing?.state === 'alert' ||
				existing?.state === car.state ||
				existing?.outcome === 'False alarm'
			)
				continue;
			const entry: IncidentRecord = {
				id,
				driver: car.name || 'Car ' + (car.slot + 1),
				started: car.incidentSince ?? car.updated,
				state: car.state,
				score: car.score,
				factors: car.scoreFactors,
				reason: car.reason,
				outcome: existing?.outcome ?? 'Active',
			};
			if (existing) Object.assign(existing, entry);
			else incidentHistory = [entry, ...incidentHistory].slice(0, 100);
		}
		for (const entry of incidentHistory) {
			if (entry.outcome === 'Active' && !active.has(entry.id)) {
				entry.outcome = sessionChanged ? 'Session ended' : 'Cleared';
			}
		}
	}

	function markFalseAlarm(entry: IncidentRecord) {
		if (snapshot.cars.some((car) => car.incidentId === entry.id)) dismiss(entry.id);
		entry.outcome = 'False alarm';
	}

	function resetBetweenRaceUi() {
		clearBetweenRaceTimer();
		betweenRacePack = null;
		betweenRaceSlide = null;
		betweenRaceAssets = emptyBetweenRaceAssets();
		betweenRaceInCycle = false;
		betweenRaceOnceDone = false;
		betweenRaceAssetsGen++;
		map?.clearBetweenRace?.(false);
	}

	function applyBetweenRaceSlide(
		pack: BetweenRacePack,
		assets: BetweenRaceAssets,
		opts?: { finalize?: boolean },
	) {
		betweenRacePack = pack;
		betweenRaceAssets = assets;
		const once = onceSlidesForPack(pack);
		const cycle = cycleSlidesForAssets(assets);
		if (!once.length && !cycle.length) {
			if (opts?.finalize) resetBetweenRaceUi();
			return;
		}
		// Assets arrived after once finished — start the cycle immediately.
		if (betweenRaceOnceDone || (!once.length && cycle.length)) {
			if (enterCycleIfReady()) return;
		}
		// Mid-once: keep current once slide; only ensure a timer is running.
		if (betweenRaceSlide && once.includes(betweenRaceSlide) && !betweenRaceInCycle) {
			if (betweenRaceTimer === undefined) scheduleBetweenRaceAdvance();
			return;
		}
		if (betweenRaceSlide && betweenRaceInCycle && cycle.includes(betweenRaceSlide)) {
			if (betweenRaceTimer === undefined) scheduleBetweenRaceAdvance();
			return;
		}
		// Fresh start: skip empty once slides (onceSlidesForPack already omits them).
		if (once.length) {
			betweenRaceInCycle = false;
			betweenRaceOnceDone = false;
			setBetweenRaceSlideUi(once[0]);
			scheduleBetweenRaceAdvance();
			return;
		}
		enterCycleIfReady();
	}

	function onBetweenRacePack(pack: BetweenRacePack | null) {
		if (!pack) {
			resetBetweenRaceUi();
			return;
		}
		// Idle/menu shell may lack track — keep last hub label for loading chrome.
		const enriched: BetweenRacePack = {
			...pack,
			track: pack.track || heldHub?.race?.track || hubRace?.track,
			trackId: pack.trackId || heldHub?.race?.trackId || hubRace?.trackId,
			race: pack.race ?? heldHub?.race ?? hubRace ?? null,
		};
		if (enriched.standings.length) {
			heldHub = {
				standings: enriched.standings,
				race: enriched.race ?? undefined,
				raceEpoch: enriched.raceEpoch,
			};
		}
		const gen = ++betweenRaceAssetsGen;
		clearBetweenRaceTimer();
		betweenRaceInCycle = false;
		betweenRaceOnceDone = true; // idle: skip empty once; go straight to cycle when assets land
		betweenRaceSlide = null;
		if (onceSlidesForPack(enriched).length) betweenRaceOnceDone = false;
		applyBetweenRaceSlide(enriched, emptyBetweenRaceAssets());
		void fetchBetweenRaceLoadingAssets()
			.then((bundle) => {
				if (gen !== betweenRaceAssetsGen) return;
				const assets: BetweenRaceAssets = {
					savegameRoot: bundle.savegameRoot,
					profileId: bundle.profileId,
					screenshots: bundle.screenshots ?? [],
					collage: bundle.collage ?? [],
					artWall: bundle.artWall ?? [],
					gameArt: bundle.gameArt ?? [],
					gameArtRoot: bundle.gameArtRoot,
				};
				applyBetweenRaceSlide(enriched, assets, { finalize: true });
			})
			.catch(() => {
				if (gen !== betweenRaceAssetsGen) return;
				applyBetweenRaceSlide(enriched, emptyBetweenRaceAssets(), { finalize: true });
			});
	}

	function receive(next: TelemetrySnapshot) {
		streamReady = true;
		const previousMode = snapshot.mode;
		const previousEpoch = snapshot.raceEpoch;
		let feedMode = next.mode;
		if (awaitedFeedMode) {
			if (next.mode === awaitedFeedMode) awaitedFeedMode = null;
			else feedMode = awaitedFeedMode;
		}
		if (previousMode !== feedMode || snapshot.raceEpoch !== next.raceEpoch) dismissed = new Set();
		else {
			const active = new Set(next.cars.map((c) => c.incidentId));
			if ([...dismissed].some((id) => !active.has(id)))
				dismissed = new Set([...dismissed].filter((id) => active.has(id)));
		}
		recordIncidents(next, previousMode !== feedMode || next.raceEpoch !== previousEpoch);
		const incoming = withNormalizedSettings(next.settings);
		// Hold optimistic settings until the stream confirms.
		let settings = incoming;
		if (awaitedSettings) {
			if (settingsFormEqual(incoming, awaitedSettings)) awaitedSettings = null;
			else settings = awaitedSettings;
		}
		snapshot = { ...next, mode: feedMode, settings };

		const board = next.standings?.length ? next.standings : next.cars;
		if (board.length && (next.sessionRacing || !!next.race)) {
			heldHub = {
				standings: board.map((s) => ({ ...s })),
				race: next.race,
				raceEpoch: next.raceEpoch,
			};
		}
		if (isGamePaused(next.race)) pauseHold = true;
		else if (
			next.sessionRacing ||
			isSessionCountdown(next.race) ||
			isSessionPreRace(next.race) ||
			isSessionPostRace(next.race)
		) {
			pauseHold = false;
		}
		if (betweenRacePack && (pauseHold || !isBetweenRaceMoment(next))) {
			// Pause / countdown / pre-race / green — never keep slides up.
			resetBetweenRaceUi();
		}

		if (previousMode !== feedMode || next.raceEpoch !== previousEpoch) {
			followedSlot = null;
			pauseHold = false;
		}
		const nextDriverUp = !!settings.mapDriverUp;
		if (nextDriverUp !== driverUpMap) {
			driverUpMap = nextDriverUp;
			map?.setDriverUp(nextDriverUp);
		}
		map?.update({ ...next, mode: feedMode, settings }, dismissed, speedUnit);
		const ids = new Set(
			incidents.filter((c) => c.state === 'alert').map((c) => c.incidentId || c.slot),
		);
		if (
			!next.settings.muteAlertSound &&
			audio?.state === 'running' &&
			[...ids].some((id) => !lastAlerts.has(id))
		) {
			const osc = audio.createOscillator(),
				gain = audio.createGain();
			osc.frequency.value = 720;
			gain.gain.value = 0.08;
			osc.connect(gain).connect(audio.destination);
			osc.start();
			osc.stop(audio.currentTime + 0.22);
		}
		lastAlerts = ids;
	}
	onMount(() => {
		const compact = matchMedia('(max-width: 65rem)');
		const syncLayout = () => {
			compactLayout = compact.matches;
		};
		syncLayout();
		const orientation = matchMedia('(orientation: landscape)');
		const syncOrientation = () => {
			landscape = orientation.matches;
			dockDrag = null;
		};
		syncOrientation();
		orientation.addEventListener('change', syncOrientation);
		compact.addEventListener('change', syncLayout);
		const colorScheme = matchMedia('(prefers-color-scheme: dark)');
		const syncColorScheme = () => {
			systemDark = colorScheme.matches;
		};
		syncColorScheme();
		colorScheme.addEventListener('change', syncColorScheme);
		map = mountRescueMap(mapRoot, () => (followedSlot = null), onBetweenRacePack);
		driverUpMap = !!liveSettings.mapDriverUp;
		map.setDriverUp(driverUpMap);
		const unsubscribe = subscribeTelemetry(
			receive,
			() => {
				snapshot = { ...snapshot, connection: 'offline', cars: [] };
				map?.update(snapshot, dismissed, speedUnit);
			},
			() => {
				// Phone SSE: full reload on reconnect so we don't resume stale UI.
				if (desktopBridge) return;
				location.reload();
			},
		);
		function unlock() {
			try {
				const Audio =
					window.AudioContext ||
					(window as Window & { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
				if (!Audio) return;
				audio ??= new Audio();
				if (audio.state === 'suspended') audio.resume().catch(() => {});
			} catch {}
		}
		document.addEventListener('click', unlock);
		const stopOpenSettings = onOpenSettingsRequest(() => {
			void editSettings(true);
		});
		const stopUpdateNotice = onUpdateStatus((status) => {
			updateChecking = false;
			updateStatus = status;
			updateApplyError = '';
			if (status.current) appVersion = status.current;
		});
		const stopUpdateChecking = onUpdateChecking((checking) => {
			updateChecking = checking;
		});
		void getAppVersion()
			.then((v) => {
				if (v) {
					appVersion = v;
					void maybeShowWhatsNew(v);
				} else {
					whatsNewPending = false;
				}
			})
			.catch(() => {
				whatsNewPending = false;
			});
		const loadDesktopExtras = () => {
			void getAppVersion()
				.then((v) => {
					if (v) {
						appVersion = v;
						void maybeShowWhatsNew(v);
					} else {
						whatsNewPending = false;
					}
				})
				.catch(() => {
					whatsNewPending = false;
				});
			void lastUpdateStatus()
				.then((status) => {
					if (status.available || status.message) updateStatus = status;
					if (status.current) appVersion = status.current;
				})
				.catch(() => {});
		};
		const stopDesktopBridge = onDesktopBridgeChange((desktop) => {
			desktopBridge = desktop;
			if (desktop) {
				if (!whatsNewScheduled && !whatsNewOpen) whatsNewPending = true;
				loadDesktopExtras();
			} else {
				whatsNewPending = false;
			}
		});
		return () => {
			compact.removeEventListener('change', syncLayout);
			orientation.removeEventListener('change', syncOrientation);
			colorScheme.removeEventListener('change', syncColorScheme);
			stopOpenSettings();
			stopUpdateNotice();
			stopUpdateChecking();
			stopDesktopBridge();
			unsubscribe();
			map?.destroy();
			document.removeEventListener('click', unlock);
			audio?.close().catch(() => {});
			if (settingsPersistTimer) clearTimeout(settingsPersistTimer);
		};
	});
	function dismiss(id?: string) {
		if (!id) return;
		dismissed = new Set([...dismissed, id]);
		const entry = incidentHistory.find((item) => item.id === id);
		if (entry) entry.outcome = 'Unrecoverable';
		map?.update(snapshot, dismissed, speedUnit);
	}
	function undo() {
		const id = [...dismissed].at(-1);
		const entry = incidentHistory.find((item) => item.id === id);
		if (entry) entry.outcome = 'Active';
		dismissed = new Set([...dismissed].slice(0, -1));
		map?.update(snapshot, dismissed, speedUnit);
	}
	let demoPending = $state(false);
	async function toggleDemo(enabled: boolean) {
		const mode = enabled ? 'demo' : 'live';
		awaitedFeedMode = mode;
		snapshot = { ...snapshot, mode };
		demoPending = true;
		notice = '';
		try {
			await setMode(mode);
			window.setTimeout(() => {
				if (awaitedFeedMode === mode) awaitedFeedMode = null;
			}, 2500);
		} catch (error) {
			awaitedFeedMode = null;
			notice = error instanceof Error ? error.message : String(error);
		} finally {
			demoPending = false;
		}
	}
	async function markSetupComplete() {
		if (!desktopBridge || snapshot.settings.setupCompleted) return;
		try {
			await completeSetup();
			snapshot = {
				...snapshot,
				settings: withNormalizedSettings({
					...snapshot.settings,
					setupCompleted: true,
				}),
			};
		} catch (error) {
			notice = error instanceof Error ? error.message : String(error);
		}
	}

	/** Path hint text only; ok/bad shows on the input border. */
	function configInstructionNotice(message: string): string {
		const text = message.trim();
		if (!text) return '';
		const keep = [
			'no telemetry config found',
			'multiple game profiles found',
			'Could not find Wreckfest 2 telemetry config',
			'Found a file that is not a valid telemetry config',
		];
		const lower = text.toLowerCase();
		return keep.some((hint) => lower.includes(hint.toLowerCase())) ? text : '';
	}

	function applyConfigStatus(
		status: {
			path: string;
			hasBackup: boolean;
			ready: boolean;
			valid: boolean;
			error: string;
		},
		fallbackPath = '',
	) {
		configPath = status.path || fallbackPath;
		configHasBackup = !!status.hasBackup;
		configValid = !!status.valid;
		configReady = !!status.ready;
		configReadyPath = status.ready && status.valid ? configPath.trim() : '';
		configNotice = configInstructionNotice(status.error || '');
	}

	async function loadConfigSection() {
		if (!desktopBridge) return;
		try {
			const status = await probeTelemetry();
			applyConfigStatus(status, snapshot.settings.telemetryConfigPath || '');
			// Do not mark setupCompleted here — first-run UX stays until the user closes Settings.
		} catch (error) {
			configValid = false;
			configReady = false;
			configReadyPath = '';
			configNotice = configInstructionNotice(
				error instanceof Error ? error.message : String(error),
			);
		} finally {
			configProbed = true;
		}
	}

	async function refreshDataDirBytes() {
		if (!desktopBridge) {
			dataDirBytes = 0;
			return;
		}
		try {
			dataDirBytes = await fetchDataDirBytes();
		} catch {
			/* keep last known */
		}
	}

	async function editSettings(open: boolean) {
		if (!open) {
			// User finished / dismissed first-run (or normal Settings).
			if (desktopBridge && !snapshot.settings.setupCompleted) {
				await markSetupComplete();
			}
			settingsOpen = false;
			return;
		}
		settingsOpen = true;
		notice = '';
		configNotice = '';
		configPath = snapshot.settings.telemetryConfigPath || configPath;
		void loadConfigSection();
		void refreshDataDirBytes();
	}

	$effect(() => {
		if (!desktopBridge || !streamReady) return;
		// What’s new first, then first-run / config Settings.
		if (whatsNewOpen || whatsNewPending || downloadSheetOpen) return;
		const needsSettings = setupIncomplete || configNeedsAttention || reopenSettingsAfterSheet;
		if (needsSettings && !settingsOpen) {
			reopenSettingsAfterSheet = false;
			settingsOpen = true;
			queueMicrotask(() => {
				configSectionEl?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
			});
			void loadConfigSection();
			void refreshDataDirBytes();
		}
	});
	let appearanceChanged = $derived(
		(liveSettings.theme || defaults.theme) !== defaults.theme ||
			(liveSettings.mode || defaults.mode) !== defaults.mode,
	);
	let dashboardChanged = $derived(
		liveSettings.speedUnit !== defaults.speedUnit ||
			Boolean(liveSettings.drawTrackOutline) !== Boolean(defaults.drawTrackOutline) ||
			Boolean(liveSettings.hideLearningOutline) !== Boolean(defaults.hideLearningOutline) ||
			Boolean(liveSettings.hideTrails) !== Boolean(defaults.hideTrails) ||
			Boolean(liveSettings.hideWreckedCars) !== Boolean(defaults.hideWreckedCars) ||
			Boolean(liveSettings.hideFinishedRacers) !== Boolean(defaults.hideFinishedRacers) ||
			Boolean(liveSettings.mapDriverUp) !== Boolean(defaults.mapDriverUp) ||
			normalizeTrailOpacityPct(liveSettings.trailOpacityPct) !==
				normalizeTrailOpacityPct(defaults.trailOpacityPct) ||
			normalizeTrailLengthM(liveSettings.trailLengthM) !==
				normalizeTrailLengthM(defaults.trailLengthM) ||
			(liveSettings.trackColour || '') !== (defaults.trackColour || '') ||
			!sameColour(liveSettings.fieldColour, defaults.fieldColour, defaults.fieldColour || '') ||
			!sameColour(liveSettings.medicColour, defaults.medicColour, defaults.medicColour || '') ||
			!sameColour(liveSettings.urgentColour, defaults.urgentColour, defaults.urgentColour || '') ||
			!sameColour(
				liveSettings.warningColour,
				defaults.warningColour,
				defaults.warningColour || '',
			) ||
			!sameColour(liveSettings.sectorColour, defaults.sectorColour, defaults.sectorColour || '') ||
			!sameColour(liveSettings.finishColour, defaults.finishColour, defaults.finishColour || '') ||
			!sameColour(liveSettings.startColour, defaults.startColour, defaults.startColour || '') ||
			(liveSettings.racerMarkerStyle || defaults.racerMarkerStyle) !==
				defaults.racerMarkerStyle ||
			(liveSettings.medicMarkerStyle || defaults.medicMarkerStyle) !==
				defaults.medicMarkerStyle ||
			normalizeMarkerOpacityPct(liveSettings.racerMarkerOpacityPct) !==
				normalizeMarkerOpacityPct(defaults.racerMarkerOpacityPct) ||
			normalizeMarkerSizePct(liveSettings.racerMarkerSizePct, 100, MARKER_BODY_SIZE) !==
				normalizeMarkerSizePct(defaults.racerMarkerSizePct, 100, MARKER_BODY_SIZE) ||
			normalizeMarkerOpacityPct(liveSettings.medicMarkerOpacityPct) !==
				normalizeMarkerOpacityPct(defaults.medicMarkerOpacityPct) ||
			normalizeMarkerSizePct(liveSettings.medicMarkerSizePct, 100, MARKER_BODY_SIZE) !==
				normalizeMarkerSizePct(defaults.medicMarkerSizePct, 100, MARKER_BODY_SIZE) ||
			normalizeMarkerSizePct(liveSettings.racerOverlaySizePct, 100, MARKER_OVERLAY_SIZE) !==
				normalizeMarkerSizePct(defaults.racerOverlaySizePct, 100, MARKER_OVERLAY_SIZE) ||
			normalizeMarkerSizePct(liveSettings.medicOverlaySizePct, 100, MARKER_OVERLAY_SIZE) !==
				normalizeMarkerSizePct(defaults.medicOverlaySizePct, 100, MARKER_OVERLAY_SIZE) ||
			normalizeMarkerOverlayOffset(liveSettings.racerOverlayOffsetE) !==
				normalizeMarkerOverlayOffset(defaults.racerOverlayOffsetE) ||
			normalizeMarkerOverlayOffset(liveSettings.racerOverlayOffsetN) !==
				normalizeMarkerOverlayOffset(defaults.racerOverlayOffsetN) ||
			normalizeMarkerOverlayOffset(liveSettings.medicOverlayOffsetE) !==
				normalizeMarkerOverlayOffset(defaults.medicOverlayOffsetE) ||
			normalizeMarkerOverlayOffset(liveSettings.medicOverlayOffsetN) !==
				normalizeMarkerOverlayOffset(defaults.medicOverlayOffsetN) ||
			Boolean(liveSettings.racerMarkerHideOutline) !==
				Boolean(defaults.racerMarkerHideOutline) ||
			Boolean(liveSettings.medicMarkerHideOutline) !==
				Boolean(defaults.medicMarkerHideOutline) ||
			Boolean(liveSettings.racerOverlayHideOutline) !==
				Boolean(defaults.racerOverlayHideOutline) ||
			Boolean(liveSettings.medicOverlayHideOutline) !==
				Boolean(defaults.medicOverlayHideOutline) ||
			Boolean(liveSettings.racerOverlayHide) !== Boolean(defaults.racerOverlayHide) ||
			Boolean(liveSettings.medicOverlayHide) !== Boolean(defaults.medicOverlayHide) ||
			Boolean(liveSettings.hideToTray) !== Boolean(defaults.hideToTray) ||
			normalizeView(liveSettings.view) !== normalizeView(defaults.view) ||
			clampInt(liveSettings.betweenRaceReplaySeconds, 10, 60, 30) !==
				clampInt(defaults.betweenRaceReplaySeconds, 10, 60, 30) ||
			clampInt(liveSettings.betweenRaceResultsSeconds, 10, 40, 20) !==
				clampInt(defaults.betweenRaceResultsSeconds, 10, 40, 20) ||
			clampInt(liveSettings.betweenRaceSlideshowSeconds, 10, 60, 20) !==
				clampInt(defaults.betweenRaceSlideshowSeconds, 10, 60, 20),
	);
	let detectionChanged = $derived(
		liveSettings.cautionSeconds !== defaults.cautionSeconds ||
			liveSettings.alertSeconds !== defaults.alertSeconds ||
			liveSettings.speedThreshold !== defaults.speedThreshold ||
			liveSettings.hideBots !== defaults.hideBots ||
			liveSettings.muteAlertSound !== defaults.muteAlertSound,
	);

	/** Optimistic patch + SaveSettings; stream confirms. */
	function patchSettings(patch: Partial<DetectionSettings>) {
		const next = withNormalizedSettings({ ...snapshot.settings, ...patch });
		if (next.alertSeconds < next.cautionSeconds + 0.5) {
			snapshot = { ...snapshot, settings: next };
			map?.update(snapshot, dismissed, speedUnit);
			return;
		}
		const gen = ++settingsSaveGen;
		awaitedSettings = next;
		snapshot = { ...snapshot, settings: next };
		const nextDriverUp = !!next.mapDriverUp;
		if (nextDriverUp !== driverUpMap) {
			driverUpMap = nextDriverUp;
			map?.setDriverUp(nextDriverUp);
		}
		// Paint map immediately (don't wait for the next telemetry tick).
		map?.update(snapshot, dismissed, speedUnit);
		notice = '';
		if (settingsPersistTimer) clearTimeout(settingsPersistTimer);
		settingsPersistTimer = setTimeout(() => {
			settingsPersistTimer = undefined;
			const payload = withNormalizedSettings(snapshot.settings);
			void saveDetectionSettings(payload)
				.then((saved) => {
					if (gen !== settingsSaveGen) return;
					const confirmed = withNormalizedSettings({
						...payload,
						...(saved ?? {}),
						// Never let a sparse save reply drop colours the UI just set.
						fieldColour: saved?.fieldColour || payload.fieldColour,
						medicColour: saved?.medicColour || payload.medicColour,
						urgentColour: saved?.urgentColour || payload.urgentColour,
						warningColour: saved?.warningColour || payload.warningColour,
						sectorColour: saved?.sectorColour || payload.sectorColour,
						finishColour: saved?.finishColour || payload.finishColour,
						startColour: saved?.startColour || payload.startColour,
						trackColour: saved?.trackColour ?? payload.trackColour,
						// Bool omitempty: keep UI patch if reply omits the key.
						mapDriverUp: saved?.mapDriverUp ?? payload.mapDriverUp,
						hideWreckedCars: saved?.hideWreckedCars ?? payload.hideWreckedCars,
						hideFinishedRacers: saved?.hideFinishedRacers ?? payload.hideFinishedRacers,
					});
					awaitedSettings = confirmed;
					snapshot = { ...snapshot, settings: confirmed };
					map?.update(snapshot, dismissed, speedUnit);
					window.setTimeout(() => {
						if (gen === settingsSaveGen && awaitedSettings && settingsFormEqual(awaitedSettings, confirmed)) {
							awaitedSettings = null;
						}
					}, 2500);
				})
				.catch((error) => {
					if (gen !== settingsSaveGen) return;
					awaitedSettings = null;
					notice = error instanceof Error ? error.message : String(error);
				});
		}, 80);
	}

	function resetAppearanceSettings() {
		patchSettings({
			theme: defaults.theme,
			mode: defaults.mode,
		});
	}
	function resetDashboardSettings() {
		patchSettings({
			speedUnit: defaults.speedUnit,
			drawTrackOutline: false,
			hideLearningOutline: false,
			hideTrails: false,
			hideWreckedCars: false,
			hideFinishedRacers: false,
			mapDriverUp: false,
			trailOpacityPct: defaults.trailOpacityPct,
			trailLengthM: defaults.trailLengthM,
			trackColour: defaults.trackColour,
			fieldColour: defaults.fieldColour,
			medicColour: defaults.medicColour,
			urgentColour: defaults.urgentColour,
			warningColour: defaults.warningColour,
			sectorColour: defaults.sectorColour,
			finishColour: defaults.finishColour,
			startColour: defaults.startColour,
			racerMarkerStyle: defaults.racerMarkerStyle,
			medicMarkerStyle: defaults.medicMarkerStyle,
			racerMarkerOpacityPct: defaults.racerMarkerOpacityPct,
			racerMarkerSizePct: defaults.racerMarkerSizePct,
			medicMarkerOpacityPct: defaults.medicMarkerOpacityPct,
			medicMarkerSizePct: defaults.medicMarkerSizePct,
			racerMarkerHideOutline: false,
			medicMarkerHideOutline: false,
			racerOverlaySizePct: defaults.racerOverlaySizePct,
			racerOverlayOffsetE: defaults.racerOverlayOffsetE,
			racerOverlayOffsetN: defaults.racerOverlayOffsetN,
			racerOverlayHideOutline: false,
			racerOverlayHide: false,
			medicOverlaySizePct: defaults.medicOverlaySizePct,
			medicOverlayOffsetE: defaults.medicOverlayOffsetE,
			medicOverlayOffsetN: defaults.medicOverlayOffsetN,
			medicOverlayHideOutline: false,
			medicOverlayHide: false,
			hideToTray: false,
			view: defaults.view,
		});
	}
	function resetDetectionSettings() {
		patchSettings({
			cautionSeconds: defaults.cautionSeconds,
			alertSeconds: defaults.alertSeconds,
			speedThreshold: defaults.speedThreshold,
			hideBots: defaults.hideBots,
			muteAlertSound: defaults.muteAlertSound,
		});
	}
	async function browseConfigFile() {
		if (!desktopBridge || configBusy) return;
		configBusy = true;
		configNotice = '';
		try {
			const picked = await browseTelemetryConfig();
			if (!picked) return;
			const status = await probeTelemetryAt(picked);
			applyConfigStatus(status, picked);
		} catch (error) {
			configValid = false;
			configReady = false;
			configReadyPath = '';
			configNotice = configInstructionNotice(
				error instanceof Error ? error.message : String(error),
			);
		} finally {
			configBusy = false;
		}
	}

	async function findConfigFile() {
		if (!desktopBridge || configBusy) return;
		configBusy = true;
		configNotice = '';
		try {
			const status = await findTelemetryConfig();
			applyConfigStatus(status);
			if (!status.path) {
				configNotice = configInstructionNotice(
					status.error || 'Could not find Wreckfest 2 telemetry config.json',
				);
			} else if (!status.valid) {
				configNotice =
					configInstructionNotice(status.error) ||
					'Found a file that is not a valid telemetry config.';
			}
		} catch (error) {
			configValid = false;
			configReady = false;
			configReadyPath = '';
			configNotice = configInstructionNotice(
				error instanceof Error ? error.message : String(error),
			);
		} finally {
			configBusy = false;
		}
	}

	async function configureTelemetryFile() {
		if (!desktopBridge || !configValid) return;
		const path = configPath.trim();
		if (!path) return;
		configBusy = true;
		configNotice = '';
		try {
			const status = await enableTelemetryAt(path);
			applyConfigStatus(status, path);
			// Keep first-run dialog until the user closes it.
		} catch (error) {
			configValid = false;
			configReady = false;
			configReadyPath = '';
			configNotice = configInstructionNotice(
				error instanceof Error ? error.message : String(error),
			);
		} finally {
			configBusy = false;
		}
	}

	async function restoreTelemetryFromBackup() {
		if (!desktopBridge) return;
		configBusy = true;
		configNotice = '';
		try {
			const status = await restoreTelemetryBackup(configPath.trim());
			applyConfigStatus(status, configPath);
		} catch (error) {
			configValid = false;
			configReady = false;
			configReadyPath = '';
			configNotice = configInstructionNotice(
				error instanceof Error ? error.message : String(error),
			);
		} finally {
			configBusy = false;
		}
	}

	async function runUpdateCheck() {
		if (!desktopBridge || updateBusy) return;
		updateBusy = true;
		updateApplyError = '';
		try {
			updateStatus = await checkForUpdates();
			if (updateStatus.current) appVersion = updateStatus.current;
		} catch (error) {
			const message = error instanceof Error ? error.message : String(error);
			updateApplyError = message;
			updateStatus = {
				...(updateStatus ?? {
					current: appVersion,
					latest: '',
					available: false,
					mode: 'installed',
					message: '',
					notes: '',
				}),
				message,
			};
		} finally {
			updateBusy = false;
		}
	}

	async function runUpdateApply() {
		if (!desktopBridge || updateBusy || !updateStatus?.available) return;
		updateBusy = true;
		updateApplyError = '';
		try {
			updateStatus = await applyUpdate();
			if (updateStatus?.message && !updateStatus.available) {
				updateApplyError = updateStatus.message;
			}
		} catch (error) {
			const message = error instanceof Error ? error.message : String(error);
			updateApplyError = message;
			updateStatus = {
				...(updateStatus ?? {
					current: appVersion,
					latest: '',
					available: true,
					mode: 'installed',
					message: '',
					notes: '',
				}),
				message,
			};
		} finally {
			updateBusy = false;
		}
	}

	function parkSettingsForSheet() {
		if (!settingsOpen) return;
		reopenSettingsAfterSheet = setupIncomplete || configNeedsAttention || firstRunSetup;
		// Close without markSetupComplete (editSettings(false) would finish first-run).
		settingsOpen = false;
	}

	async function openDownloadSheet() {
		parkSettingsForSheet();
		if (!desktopBridge || !updateStatus?.available) return;
		downloadSheetLatest = updateStatus.latest || '';
		downloadSheetNotes = updateStatus.notes || '';
		downloadSheetOpen = true;
		if (!downloadSheetNotes && downloadSheetLatest) {
			try {
				downloadSheetNotes = await releaseNotes(downloadSheetLatest);
			} catch {
				/* keep empty — sheet still usable */
			}
		}
	}

	async function confirmDownloadSheet() {
		await runUpdateApply();
		if (!updateApplyError) downloadSheetOpen = false;
	}

	function dismissWhatsNew() {
		whatsNewOpen = false;
		whatsNewPending = false;
		if (whatsNewVersion) {
			markWhatsNewSeen(whatsNewVersion);
			whatsNewSeen = whatsNewVersion;
		}
	}

	async function maybeShowWhatsNew(version: string) {
		const ver = version.trim();
		if (whatsNewOpen || whatsNewScheduled) return;
		if (!ver) {
			whatsNewPending = false;
			return;
		}
		whatsNewScheduled = true;
		whatsNewPending = true;
		if (settingsOpen) {
			reopenSettingsAfterSheet = setupIncomplete || configNeedsAttention || firstRunSetup;
			settingsOpen = false;
		}
		const reveal = async () => {
			if (!desktopBridge || whatsNewSeen === ver) {
				whatsNewPending = false;
				return;
			}
			whatsNewVersion = ver;
			whatsNewNotes = '';
			try {
				whatsNewNotes = await releaseNotes(ver);
			} catch {
				/* still show light sheet */
			}
			whatsNewOpen = true;
		};
		// Let the boot splash finish before What’s new; Settings waits until dismiss.
		window.setTimeout(() => void reveal(), 500);
	}

	let settingsVersionLabel = $derived(`ver: ${appVersion || '…'}`);
	let settingsUpdateReady = $derived(!!desktopBridge && !!updateStatus?.available);
	let settingsUpToDate = $derived(
		!!desktopBridge &&
			!!updateStatus &&
			!updateStatus.available &&
			!!updateStatus.message &&
			!updateApplyError,
	);
	let settingsUpdatePhase = $derived.by((): UpdateHeaderPhase => {
		if (!desktopBridge) return 'idle';
		if (updateBusy && settingsUpdateReady) return 'downloading';
		if (updateBusy || updateChecking) return 'checking';
		if (updateApplyError) return 'error';
		if (settingsUpdateReady) return 'available';
		if (settingsUpToDate) return 'up-to-date';
		return 'idle';
	});
	let updateBannerLatest = $derived(updateStatus?.latest || '');
	let showUpdateBanner = $derived(
		!updateBannerSessionHide &&
			!!desktopBridge &&
			!!updateStatus?.available &&
			!!updateBannerLatest &&
			updateBannerDismissed !== updateBannerLatest,
	);
	function laterUpdateBanner() {
		updateBannerSessionHide = true;
		if (updateBannerLatest) {
			dismissUpdateVersion(updateBannerLatest);
			updateBannerDismissed = updateBannerLatest;
		}
	}
	function applyDeviceAccess(access: PhoneAccess) {
		if (!access.lan) {
			deviceListenState = 'off';
			qrURL = '';
			qrStatus = '';
			return;
		}
		if (access.listening) {
			deviceListenState = 'online';
			const address = access.urls?.[0];
			if (address) {
				qrURL = new URL(address).origin;
				qrStatus = '';
				return;
			}
			deviceListenState = 'error';
			qrURL = '';
			qrStatus = access.error || 'No primary private IPv4 address found.';
			return;
		}
		deviceListenState = 'error';
		qrURL = '';
		qrStatus = access.error || 'LAN dashboard is not listening';
	}

	async function refreshDeviceListenState() {
		if (!desktopBridge) {
			deviceListenState = 'off';
			return;
		}
		try {
			applyDeviceAccess(await getPhoneAccess());
		} catch {
			deviceListenState = liveSettings.lanEnabled ? 'error' : 'off';
		}
	}

	async function showPhone(open: boolean) {
		phoneOpen = open;
		deviceWarn = '';
		if (!open) return;
		qrURL = '';
		qrStatus = 'Loading…';
		try {
			applyDeviceAccess(await getPhoneAccess());
			if (!liveSettings.lanEnabled && deviceListenState === 'off') {
				qrStatus = '';
			}
		} catch {
			qrStatus = 'Could not load Device view.';
			deviceListenState = liveSettings.lanEnabled ? 'error' : 'off';
		}
	}

	async function enableDeviceView() {
		deviceBusy = true;
		deviceWarn = '';
		qrStatus = 'Starting…';
		try {
			applyDeviceAccess(await setLanEnabled(true));
			snapshot = {
				...snapshot,
				settings: withNormalizedSettings({ ...snapshot.settings, lanEnabled: true }),
			};
		} catch {
			qrStatus = 'Could not enable.';
			deviceListenState = 'error';
		} finally {
			deviceBusy = false;
		}
	}

	async function disableDeviceView() {
		deviceBusy = true;
		deviceWarn = 'Connected phones will drop.';
		try {
			applyDeviceAccess(await setLanEnabled(false));
			snapshot = {
				...snapshot,
				settings: withNormalizedSettings({ ...snapshot.settings, lanEnabled: false }),
			};
			deviceWarn = '';
		} catch {
			qrStatus = 'Could not disable.';
		} finally {
			deviceBusy = false;
		}
	}

	function toggleDeviceLan(enabled: boolean) {
		void (enabled ? enableDeviceView() : disableDeviceView());
	}

	$effect(() => {
		if (!desktopBridge) return;
		const enabled = !!liveSettings.lanEnabled;
		if (!enabled) {
			deviceListenState = 'off';
			return;
		}
		void refreshDeviceListenState();
	});
</script>

<svelte:head><title>WreckScope</title></svelte:head>
<div
	class="race-shell"
	class:is-smoked={dashSmoked}
	bind:this={mapRoot}
>
	{#if showUpdateBanner}
		<UpdateAvailableBanner
			latest={updateBannerLatest}
			busy={updateBusy && settingsUpdateReady}
			onDownload={() => void openDownloadSheet()}
			onLater={laterUpdateBanner}
		/>
	{/if}
	<UpdateDownloadSheet
		bind:open={downloadSheetOpen}
		latest={downloadSheetLatest}
		notes={downloadSheetNotes}
		busy={updateBusy && settingsUpdateReady}
		onConfirm={() => void confirmDownloadSheet()}
	/>
	<WhatsNewSheet
		bind:open={whatsNewOpen}
		version={whatsNewVersion}
		notes={whatsNewNotes}
		onDismiss={dismissWhatsNew}
	/>
	{#snippet mapExpandAction()}
		<button
			id="mapFull"
			type="button"
			class="title-bar-btn m-0 grid w-11 cursor-pointer place-items-center border-0 bg-transparent p-0 text-inherit [&_svg]:size-[0.7rem]"
			aria-label="Expand map"
			title="Expand map"
		>
			<svg viewBox="0 0 12 12" aria-hidden="true"
				><path
					d="M4 1.5H1.5V4m6.5-2.5h2.5V4M1.5 8v2.5H4m6.5-2.5v2.5H8"
					fill="none"
					stroke="currentColor"
					stroke-width="1.2"
				/></svg
			>
		</button>
	{/snippet}
	{#snippet mapExpandPhone()}
		<button
			id="mapFull"
			type="button"
			class="btn-icon preset-ghost"
			aria-label="Expand map"
			title="Expand map"><ControlIcon name="expand" /></button
		>
	{/snippet}
	{#snippet chromeActions()}
		<MedicRosterSheet
			roster={liveSettings.medics ?? []}
			{alwaysMedics}
			onUnmark={(name) => void unmarkMedicByName(name)}
		/>
		{#if desktopBridge}
			<DeviceViewPopover
				bind:open={phoneOpen}
				{deviceListenState}
				lanEnabled={!!liveSettings.lanEnabled}
				hideToTray={!!liveSettings.hideToTray}
				{qrURL}
				{qrStatus}
				{deviceWarn}
				{deviceBusy}
				onOpenChange={(open) => void showPhone(open)}
				onToggleLan={toggleDeviceLan}
				onToggleHideToTray={(v) => patchSettings({ hideToTray: v })}
			/>
		{/if}
		<SettingsDialog
			open={settingsOpen}
			onOpenChange={(open) => void editSettings(open)}
			title={settingsDialogTitle}
			{desktopBridge}
			{firstRunSetup}
			{settingsSecondary}
			{configHighlighted}
			{configBusy}
			{configPath}
			{configPathTone}
			{configPathSelected}
			{configLooksReady}
			{configShowConfigure}
			{configShowFind}
			{configHasBackup}
			{configNotice}
			{configNeedsAttention}
			{liveSettings}
			{defaults}
			snapshotMode={snapshot.mode}
			{demoPending}
			{appearanceChanged}
			{dashboardChanged}
			{detectionChanged}
			{notice}
			{settingsUpdatePhase}
			{settingsVersionLabel}
			updateLatest={updateStatus?.latest || ''}
			updateErrorTitle={updateApplyError}
			onCheckUpdates={() => void runUpdateCheck()}
			onDownloadUpdate={() => void openDownloadSheet()}
			onBrowseConfig={() => void browseConfigFile()}
			onFindConfig={() => void findConfigFile()}
			onConfigureTelemetry={() => void configureTelemetryFile()}
			onRestoreBackup={() => void restoreTelemetryFromBackup()}
			onPatchSettings={patchSettings}
			onResetAppearance={resetAppearanceSettings}
			onResetDashboard={resetDashboardSettings}
			onResetDetection={resetDetectionSettings}
			onToggleDemo={(enabled) => void toggleDemo(enabled)}
			onOpenDataDir={() => void openDataDir()}
			{dataDirBytes}
			bind:configSectionEl
		/>
	{/snippet}
	{#if desktopBridge}
		<TitleBar
			actions={chromeActions}
			windowLead={mapExpandAction}
			connection={feedConnection}
			connectionCount={feedCarCount}
			toTray={!!liveSettings.lanEnabled && !!liveSettings.hideToTray}
		/>
	{:else}
		<header class="race-header">
			<div class="brandline">
				<BrandMark class="brand-bull" size={36} />
				<div class="brand-copy">
					<BrandWordmark />
				</div>
				<span
					class="conn-dot"
					data-state={feedConnection}
					role="status"
					aria-label={connectionLabel}
					title={feedCarCount > 0 && (feedConnection === 'live' || feedConnection === 'demo')
						? `${connectionLabel} · ${feedCarCount} cars`
						: connectionLabel}
				>
					{#if feedCarCount > 0 && (feedConnection === 'live' || feedConnection === 'demo')}
						<span class="conn-count">{feedCarCount}</span>
					{/if}
				</span>
			</div>
			<div class="header-controls">
				{@render mapExpandPhone()}
				{@render chromeActions()}
			</div>
		</header>
	{/if}
	<main
		class="race-content relative"
		class:is-smoked={configSmoke}
		aria-hidden={configSmoke && !settingsOpen}
	>
		{#if notice && !settingsOpen}<p role="alert">{notice}</p>{/if}

		<div class="race-grid">
			<TrackMapPanel
				{raceView}
				{portraitDock}
				{landscapeDock}
				{landscape}
				{dockSize}
				bind:driverUpMap
				bind:elevatedMap
				drawTrackOutline={!!liveSettings.drawTrackOutline}
				dismissedCount={dismissed.size}
				{incidents}
				{speedUnit}
				{mapStatus}
				emptyCars={!visibleCars.length && !slideshowActive && !hasMapContext}
				betweenRacePack={slideshowActive ? betweenRacePack : null}
				betweenRaceSlide={slideshowActive ? betweenRaceSlide : null}
				betweenRaceAssets={slideshowActive ? betweenRaceAssets : null}
				betweenRaceReplaySeconds={betweenRaceReplaySec}
				{carPreview}
				onUndo={undo}
				onSetDriverUp={(value) => {
					map?.setDriverUp(value);
					patchSettings({ mapDriverUp: value });
				}}
				onSetElevated={(value) => map?.setElevated(value)}
				onToggleDrawTrack={(value) => patchSettings({ drawTrackOutline: value })}
				onFocusIncident={(slot) => map?.focusIncident(slot)}
				onDismiss={dismiss}
				onDockPointerDown={startDockDrag}
				onDockPointerMove={dragDock}
				onDockLostCapture={() => (dockDrag = null)}
				onDockKeyDown={resizeDockWithKey}
			/>
			<DashboardAside
				{raceView}
				{incidents}
				{alerts}
				{incidentHistory}
				{speedUnit}
				{currentLap}
				raceLaps={hubRace?.laps}
				raceTrack={hubRace?.track}
				standings={hubStandings}
				{followedSlot}
				localSlot={snapshot.localSlot}
				{medicSlots}
				{alwaysMedicNames}
				{carsBySlot}
				{driverStatuses}
				onFocusIncident={(slot) => map?.focusIncident(slot)}
				onDismiss={dismiss}
				onMarkFalseAlarm={markFalseAlarm}
				onToggleFollow={toggleFollow}
				onMarkMedic={(slot) => void markMedic(slot)}
			/>
			<RaceViewPanels
				{compactLayout}
				bind:leaderboardOpen
				bind:raceDetailsOpen
				standings={hubStandings}
				{carsBySlot}
				{driverStatuses}
				{trackStatuses}
				raceLaps={hubRace?.laps}
				fastestBest={fastestDriver?.best}
				{speedUnit}
				{trackImage}
				raceTrack={hubRace?.track}
				demoMode={snapshot.mode === 'demo'}
				{raceState}
				{raceRows}
				{carPreview}
			/>
		</div>
	</main>
</div>
{#if phoneVeil}
	<DashSmoke message={veilMessage} heavy />
{/if}

<style>
	/* Phone: full-shell dim (DashSmoke covers header). */
	:global(.race-shell.is-smoked:not(:has(.race-content.is-smoked))) {
		filter: brightness(0.58) saturate(0.72);
		pointer-events: none;
		user-select: none;
	}
	/* Desktop: dim content only; Settings gear stays clickable. Dialogs z-[100] above header. */
	.race-content.is-smoked :global(> :not(.dash-smoke)) {
		filter: brightness(0.58) saturate(0.72);
		pointer-events: none;
		user-select: none;
	}
	/* Phone/LAN header: same connectivity circle as TitleBar. */
	.race-header .conn-dot {
		flex: none;
		display: inline-grid;
		place-items: center;
		align-self: center;
		width: 0.85rem;
		height: 0.85rem;
		border-radius: 999px;
		background: light-dark(var(--color-surface-400), var(--color-surface-600));
		box-shadow: 0 0 0 2px
			color-mix(in oklab, light-dark(var(--color-surface-400), var(--color-surface-600)) 28%, transparent);
	}
	.race-header .conn-dot[data-state='live'],
	.race-header .conn-dot[data-state='demo'] {
		background: light-dark(var(--color-success-600), var(--color-success-400));
		box-shadow: 0 0 0 2px
			color-mix(in oklab, light-dark(var(--color-success-600), var(--color-success-400)) 30%, transparent);
	}
	.race-header .conn-dot[data-state='waiting'] {
		background: light-dark(var(--color-warning-500), var(--color-warning-400));
		box-shadow: 0 0 0 2px
			color-mix(in oklab, light-dark(var(--color-warning-500), var(--color-warning-400)) 28%, transparent);
	}
	.race-header .conn-dot[data-state='stale'] {
		background: light-dark(var(--color-warning-700), var(--color-warning-300));
		box-shadow: 0 0 0 2px
			color-mix(in oklab, light-dark(var(--color-warning-700), var(--color-warning-300)) 28%, transparent);
	}
	.race-header .conn-dot[data-state='offline'] {
		background: light-dark(var(--color-error-600), var(--color-error-400));
		box-shadow: 0 0 0 2px
			color-mix(in oklab, light-dark(var(--color-error-600), var(--color-error-400)) 30%, transparent);
	}
	.race-header .conn-dot:has(.conn-count) {
		width: 1.35rem;
		height: 1.35rem;
	}
	.race-header .conn-count {
		font-size: 0.62rem;
		font-weight: 800;
		line-height: 1;
		color: light-dark(var(--color-surface-50), var(--color-surface-950));
		font-variant-numeric: tabular-nums;
	}

	/* Popover.Trigger is a child component — badge mirrors title-bar conn-dot tokens. */
	:global(.device-listen-btn) {
		position: relative;
	}
	:global(.device-listen-dot) {
		position: absolute;
		top: 0.42rem;
		right: 0.42rem;
		width: 0.45rem;
		height: 0.45rem;
		border-radius: 999px;
		pointer-events: none;
		background: light-dark(var(--color-surface-400), var(--color-surface-600));
		box-shadow: 0 0 0 2px
			color-mix(
				in oklab,
				light-dark(var(--color-surface-400), var(--color-surface-600)) 28%,
				transparent
			);
	}
	:global(.device-listen-dot[data-state='online']) {
		background: light-dark(var(--color-success-600), var(--color-success-400));
		box-shadow: 0 0 0 2px
			color-mix(
				in oklab,
				light-dark(var(--color-success-600), var(--color-success-400)) 30%,
				transparent
			);
	}
	:global(.device-listen-dot[data-state='error']) {
		background: light-dark(var(--color-error-600), var(--color-error-400));
		box-shadow: 0 0 0 2px
			color-mix(in oklab, light-dark(var(--color-error-600), var(--color-error-400)) 30%, transparent);
	}
</style>
