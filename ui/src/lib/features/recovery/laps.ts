/**
 * Pino / WF2 lapCurrent is the racing lap index (1 on the grid / first lap).
 * Product HUD wants completed laps: 0 at race start, raceLaps after the last crossing.
 */
export function completedLaps(pinoLap: number | null | undefined): number {
	if (pinoLap == null || !Number.isFinite(pinoLap) || pinoLap < 1) return 0;
	return Math.max(0, Math.floor(pinoLap) - 1);
}

/** Field progress: most completed laps among standings. */
export function fieldCompletedLaps(
	cars: { lap?: number | null }[] | null | undefined,
): number {
	let best = 0;
	for (const c of cars || []) {
		const n = completedLaps(c.lap);
		if (n > best) best = n;
	}
	return best;
}
