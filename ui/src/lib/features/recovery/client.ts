import type {
	DetectionSettings,
	PhoneAccess,
	TelemetrySnapshot,
} from './telemetry';
import { hasDesktopBridge, whenDesktopRuntimeReady } from './desktopBridge';

type TelemetryListener = (snapshot: TelemetrySnapshot) => void;

/** Desktop WebView with native IPC ready (not LAN phone). */
async function useDesktopBridge(): Promise<boolean> {
	if (!hasDesktopBridge()) return false;
	return whenDesktopRuntimeReady();
}

async function loadApp() {
	return import('../../../../bindings/wreckscope/internal/app/app.js');
}

async function postJSON(route: 'mode' | 'settings' | 'medic', payload: unknown) {
	const response = await fetch('/api/' + route, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(payload),
	});
	if (!response.ok) throw new Error((await response.text()).trim() || response.statusText);
	if (response.status === 204) return undefined;
	return response.json();
}

export function subscribeTelemetry(
	onSnapshot: TelemetryListener,
	onDisconnect: () => void,
	onReconnect?: () => void,
) {
	let cancelled = false;
	let stream: { close: () => void } | undefined;
	let eventSource: EventSource | undefined;

	(async () => {
		try {
			if (await useDesktopBridge()) {
				if (cancelled) return;
				const { JSONStream } = await import('@wailsio/runtime');
				const s = JSONStream('telemetry');
				stream = s;
				s.onmessage = (event) => {
					if (cancelled) return;
					onSnapshot(event.data as TelemetrySnapshot);
				};
				s.onerror = () => {
					if (!cancelled) onDisconnect();
				};
				s.onclose = () => {
					if (!cancelled) onDisconnect();
				};
				return;
			}

			// Phone SSE auto-reconnects; flag drops so UI can hard-refresh instead of stale resume.
			let sawDisconnect = false;
			eventSource = new EventSource('/api/stream');
			eventSource.onopen = () => {
				if (cancelled || !sawDisconnect) return;
				sawDisconnect = false;
				onReconnect?.();
			};
			eventSource.onmessage = (event) => {
				try {
					if (cancelled) return;
					onSnapshot(JSON.parse(event.data) as TelemetrySnapshot);
				} catch (error) {
					console.warn('Telemetry snapshot', error);
				}
			};
			eventSource.onerror = () => {
				if (cancelled) return;
				sawDisconnect = true;
				onDisconnect();
			};
		} catch {
			if (!cancelled) onDisconnect();
		}
	})();

	return () => {
		cancelled = true;
		stream?.close();
		eventSource?.close();
	};
}

export async function setMode(mode: TelemetrySnapshot['mode']) {
	if (await useDesktopBridge()) {
		const app = await loadApp();
		await app.SetMode(mode);
		return;
	}
	await postJSON('mode', { mode });
}

/** Assign or clear a medic (PC + LAN; no cap). */
export async function toggleMedic(slot: number): Promise<number[]> {
	if (await useDesktopBridge()) {
		const app = await loadApp();
		return (await app.ToggleMedic(slot)) as number[];
	}
	const result = (await postJSON('medic', { slot })) as { medics?: number[] };
	return result?.medics ?? [];
}

/** Remove a medic by player name (Settings list; works offline). */
export async function unmarkMedic(name: string): Promise<number[]> {
	if (await useDesktopBridge()) {
		const app = await loadApp();
		return (await app.UnmarkMedic(name)) as number[];
	}
	const result = (await postJSON('medic', { name })) as { medics?: number[] };
	return result?.medics ?? [];
}

export async function saveDetectionSettings(settings: DetectionSettings) {
	const prefs = {
		...settings,
		setupCompleted: settings.setupCompleted ?? false,
		lanEnabled: settings.lanEnabled ?? false,
		hideToTray: settings.hideToTray ?? false,
	};
	if (await useDesktopBridge()) {
		const app = await loadApp();
		return (await app.SaveSettings(prefs)) as DetectionSettings;
	}
	return (await postJSON('settings', prefs)) as DetectionSettings;
}

export async function getPhoneAccess(): Promise<PhoneAccess> {
	if (await useDesktopBridge()) {
		const app = await loadApp();
		return (await app.PhoneAccess()) as PhoneAccess;
	}
	const response = await fetch('/api/access', { cache: 'no-store' });
	if (!response.ok) throw new Error('Could not load the phone link.');
	return (await response.json()) as PhoneAccess;
}

/** Opt in/out of Device view LAN HTTP (desktop only). */
export async function setLanEnabled(enabled: boolean): Promise<PhoneAccess> {
	if (!(await useDesktopBridge())) {
		throw new Error('Device view is controlled on the PC.');
	}
	const app = await loadApp();
	return (await app.SetLanEnabled(enabled)) as PhoneAccess;
}

/** Hide main window to tray when Device LAN + hideToTray setting are on. */
export async function hideToTray() {
	if (!(await useDesktopBridge())) return;
	const app = await loadApp();
	await app.HideToTray();
}

/** Discord-style urgent alert badge on the Windows taskbar (and tray when hidden). */
export async function setUrgentBadge(count: number) {
	if (!(await useDesktopBridge())) return;
	const app = await loadApp();
	await app.SetUrgentBadge(count);
}

/** %AppData%\\WreckScope size — Settings only (backend caches ~5 min). Never on snapshot path. */
export async function fetchDataDirBytes(): Promise<number> {
	if (!(await useDesktopBridge())) return 0;
	const app = await loadApp();
	const n = await app.DataDirBytes();
	return typeof n === 'number' && Number.isFinite(n) ? n : 0;
}

/** Open %AppData%\\WreckScope\\ in Explorer / file manager (Settings). */
export async function openDataDir(): Promise<void> {
	if (!(await useDesktopBridge())) return;
	const app = await loadApp();
	await app.OpenDataDir();
}

/** Stage 2 lite: tell Go which track-learn geometry revision the UI holds. */
export async function ackTrackLearnRevision(revision: number) {
	if (!(revision > 0) || !(await useDesktopBridge())) return;
	const app = await loadApp();
	await app.AckTrackLearnRevision(revision);
}

/** Savegame + optional fresh game-art cache for between-race cycle slides. */
export async function fetchBetweenRaceLoadingAssets(): Promise<{
	savegameRoot?: string;
	profileId?: string;
	screenshots: { kind: string; name: string; dataURL: string }[];
	collage: { kind: string; name: string; dataURL: string }[];
	artWall: { kind: string; name: string; dataURL: string }[];
	gameArt: { kind: string; name: string; dataURL: string }[];
	gameArtRoot?: string;
}> {
	const empty = { screenshots: [], collage: [], artWall: [], gameArt: [] };
	if (!(await useDesktopBridge())) return empty;
	const app = await loadApp();
	const bundle = await app.BetweenRaceLoadingAssets();
	return {
		savegameRoot: bundle?.savegameRoot,
		profileId: bundle?.profileId,
		screenshots: bundle?.screenshots ?? [],
		collage: bundle?.collage ?? [],
		artWall: bundle?.artWall ?? [],
		gameArt: bundle?.gameArt ?? [],
		gameArtRoot: bundle?.gameArtRoot,
	};
}
