/**
 * Baked track image helpers (progressive confidence bake).
 * Map prefers bake when ready; colour changes tint instantly (no geom rebuild).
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

/** Normalize settings colour for SVG/CSS fill / mask tint. */
export function bakeTintColour(trackColour: string | undefined | null): string {
	const c = (trackColour || '').trim();
	if (/^#[0-9a-fA-F]{6}$/.test(c)) return c;
	return 'var(--map-label)';
}

/** Prefer baked image over live SVG ribbons when host marked bake ready. */
export function preferBakedRoad(
	meta: TrackBakeMeta | null | undefined,
	opts: { bakeReady?: boolean; minConfidence?: number } = {},
): boolean {
	if (!meta?.src) return false;
	if (opts.bakeReady) return true;
	const min = opts.minConfidence ?? 0.7;
	return (meta.confidence ?? 0) >= min;
}
