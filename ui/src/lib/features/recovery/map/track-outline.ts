type Pt = { x: number; z: number };
type WorldPt = { x: number; y?: number; z: number };

function densifyOpen(points: Pt[]): Pt[] {
	if (points.length < 2) return points;
	const out: Pt[] = [];
	for (let i = 0; i < points.length - 1; i++) {
		const a = points[i];
		const b = points[i + 1];
		out.push(a, { x: (a.x + b.x) / 2, z: (a.z + b.z) / 2 });
	}
	out.push(points[points.length - 1]);
	return out;
}

function densifyClosed(points: Pt[]): Pt[] {
	if (points.length < 3) return points;
	const out: Pt[] = [];
	for (let i = 0; i < points.length; i++) {
		const a = points[i];
		const b = points[(i + 1) % points.length];
		out.push(a, { x: (a.x + b.x) / 2, z: (a.z + b.z) / 2 });
	}
	return out;
}

/** Chaikin on an open polyline (keeps endpoints). */
function chaikinOpen(points: Pt[], rounds = 3): Pt[] {
	let pts = points;
	for (let r = 0; r < rounds; r++) {
		if (pts.length < 3) return pts;
		const next: Pt[] = [pts[0]];
		for (let i = 0; i < pts.length - 1; i++) {
			const a = pts[i];
			const b = pts[i + 1];
			next.push(
				{ x: 0.75 * a.x + 0.25 * b.x, z: 0.75 * a.z + 0.25 * b.z },
				{ x: 0.25 * a.x + 0.75 * b.x, z: 0.25 * a.z + 0.75 * b.z },
			);
		}
		next.push(pts[pts.length - 1]);
		pts = next;
	}
	return pts;
}

/** Chaikin on a closed ring. */
function chaikinClosed(points: Pt[], rounds = 3): Pt[] {
	let pts = points;
	for (let r = 0; r < rounds; r++) {
		if (pts.length < 3) return pts;
		const next: Pt[] = [];
		const n = pts.length;
		for (let i = 0; i < n; i++) {
			const a = pts[i];
			const b = pts[(i + 1) % n];
			next.push(
				{ x: 0.75 * a.x + 0.25 * b.x, z: 0.75 * a.z + 0.25 * b.z },
				{ x: 0.25 * a.x + 0.75 * b.x, z: 0.25 * a.z + 0.75 * b.z },
			);
		}
		pts = next;
	}
	return pts;
}

function toPts(ring: ReadonlyArray<WorldPt>, projectDepth: (p: WorldPt) => number): Pt[] {
	return ring.map((p) => ({ x: p.x, z: projectDepth(p) }));
}

function linePath(pts: Pt[], closed: boolean): string {
	if (pts.length < 2) return '';
	let d = 'M' + pts[0].x.toFixed(2) + ',' + pts[0].z.toFixed(2);
	for (let i = 1; i < pts.length; i++) {
		d += 'L' + pts[i].x.toFixed(2) + ',' + pts[i].z.toFixed(2);
	}
	if (closed) d += 'Z';
	return d;
}

/** Smooth centerline → SVG path for a solid round-join stroke ribbon. */
export function ribbonCenterlinePath(
	points: ReadonlyArray<WorldPt>,
	projectDepth: (point: WorldPt) => number,
	closed = false,
): string {
	if (points.length < 2) return '';
	let pts = toPts(points, projectDepth);
	// Drop duplicate close point before closed Chaikin (stitch already appended).
	if (closed && pts.length > 2) {
		const a = pts[0];
		const b = pts[pts.length - 1];
		if (Math.hypot(a.x - b.x, a.z - b.z) < 0.05) pts = pts.slice(0, -1);
		pts = chaikinClosed(densifyClosed(pts), 3);
	} else {
		pts = chaikinOpen(densifyOpen(pts), 3);
	}
	return linePath(pts, closed);
}
