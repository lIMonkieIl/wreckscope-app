import type { SettingMaturity, SettingMaturityPublic } from '#lib/components/settingMaturity';

/**
 * One source of truth for Settings “try feature” maturity.
 * Cog badge counts each entry once (new/beta/wip only — never `dev`).
 * Nested UI that shares a feature (learning outline, trail opacity/length)
 * reuses that feature’s maturity for display; it does not add a second count.
 */
export const settingsTryFeatures = {
	/** Map section header tag + Draw track (+ learning outline dots). */
	drawTrack: 'wip',
	/** Nested under Draw track; differs from drawTrack → own cog count. */
	trackColour: 'new',
	/** Show trails (+ opacity/length dots). */
	showTrails: 'new',
	/** Show wrecked / DNF markers on the map. */
	showWreckedCars: 'new',
	/** Show finished racers on the map. */
	showFinishedRacers: 'new',
	/** Colours section header (nested rows inherit; no dots). */
	colours: 'new',
	/** Markers section header (nested controls inherit; no dots). */
	markers: 'beta',
	/** General — desktop bridge only. */
	hideToTray: 'new',
} as const satisfies Record<string, SettingMaturityPublic>;

export type SettingsTryFeatureId = keyof typeof settingsTryFeatures;

export function settingsTryFeatureMaturity(
	id: SettingsTryFeatureId,
): SettingMaturityPublic {
	return settingsTryFeatures[id];
}

/** Public try-feature count for the Settings cog (never includes `dev`). */
export function countSettingsTryFeatures(opts: {
	desktopBridge: boolean;
}): number {
	let n = 0;
	for (const id of Object.keys(settingsTryFeatures) as SettingsTryFeatureId[]) {
		const maturity: SettingMaturity = settingsTryFeatures[id];
		if (maturity === 'dev') continue;
		if (id === 'hideToTray' && !opts.desktopBridge) continue;
		n += 1;
	}
	return n;
}
