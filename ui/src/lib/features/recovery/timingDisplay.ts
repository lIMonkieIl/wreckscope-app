/** Lap/gap clock helpers shared by standings panels. */

export function clock(ms?: number | null): string {
	if (ms == null || ms < 0) return '—';
	const minutes = Math.floor(ms / 60000);
	return (
		String(minutes).padStart(2, '0') + ':' + ((ms % 60000) / 1000).toFixed(3).padStart(6, '0')
	);
}

export function gap(ms?: number): string {
	return ms == null ? '—' : '+' + (ms / 1000).toFixed(3) + 's';
}
