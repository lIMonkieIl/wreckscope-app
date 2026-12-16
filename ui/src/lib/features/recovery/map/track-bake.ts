/**
 * Baked track image helpers (progressive confidence bake).
 * Phase E: overlay + colour tint only. Never hide live SVG until bake proven.
 */

export type TrackBakeMeta = {
	trackId?: string;
	revision?: number;
	confidence: number;
	sessions?: number;
	minX: number;
	maxX: number;
	minZ: number;
	maxZ: number;
	src: string;
};

/** Normalize settings colour for SVG/CSS fill / mask tint (#RRGGBB or #RRGGBBAA). */
export function bakeTintColour(trackColour: string | undefined | null): string {
	const c = (trackColour || '').trim();
	const m = c.match(/^#([0-9a-fA-F]{6})([0-9a-fA-F]{2})?$/);
	if (m) return `#${m[1]}`;
	return 'var(--map-label)';
}

/** Host marked a bake overlay ready (additive — does not authorize hiding SVG). */
export function bakeOverlayReady(
	meta: TrackBakeMeta | null | undefined,
	opts: { bakeReady?: boolean; minConfidence?: number } = {},
): boolean {
	if (!meta?.src) return false;
	if (!(Number.isFinite(meta.minX) && Number.isFinite(meta.maxX) && Number.isFinite(meta.minZ) && Number.isFinite(meta.maxZ)))
		return false;
	if (meta.maxX <= meta.minX || meta.maxZ <= meta.minZ) return false;
	if (opts.bakeReady) return true;
	const min = opts.minConfidence ?? 0.7;
	return (meta.confidence ?? 0) >= min;
}

/** @deprecated Prefer bakeOverlayReady — bake must not replace SVG until proven. */
export function preferBakedRoad(
	meta: TrackBakeMeta | null | undefined,
	opts: { bakeReady?: boolean; minConfidence?: number } = {},
): boolean {
	return bakeOverlayReady(meta, opts);
}
