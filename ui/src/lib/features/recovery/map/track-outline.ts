type Pt = { x: number; z: number };
type WorldPt = { x: number; y?: number; z: number };

/** Chaikin on an open polyline (keeps endpoints). */
function chaikinOpen(points: Pt[], rounds = 4): Pt[] {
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
function chaikinClosed(points: Pt[], rounds = 4): Pt[] {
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

function decimate(pts: Pt[], minDist: number): Pt[] {
	if (pts.length < 3) return pts;
	const out: Pt[] = [pts[0]];
	for (let i = 1; i < pts.length - 1; i++) {
		const prev = out[out.length - 1];
		const p = pts[i];
		if (Math.hypot(p.x - prev.x, p.z - prev.z) >= minDist) out.push(p);
	}
	out.push(pts[pts.length - 1]);
	return out;
}

/** Ramer–Douglas–Peucker — kills residual high-frequency wobble before Chaikin. */
function rdp(pts: Pt[], epsilon: number): Pt[] {
	if (pts.length < 3) return pts;
	const first = pts[0];
	const last = pts[pts.length - 1];
	let maxD = 0;
	let maxI = 0;
	const dx = last.x - first.x;
	const dz = last.z - first.z;
	const len2 = dx * dx + dz * dz;
	for (let i = 1; i < pts.length - 1; i++) {
		const p = pts[i];
		let d: number;
		if (len2 < 1e-9) {
			d = Math.hypot(p.x - first.x, p.z - first.z);
		} else {
			const t = Math.max(0, Math.min(1, ((p.x - first.x) * dx + (p.z - first.z) * dz) / len2));
			d = Math.hypot(p.x - (first.x + t * dx), p.z - (first.z + t * dz));
		}
		if (d > maxD) {
			maxD = d;
			maxI = i;
		}
	}
	if (maxD <= epsilon) return [first, last];
	const left = rdp(pts.slice(0, maxI + 1), epsilon);
	const right = rdp(pts.slice(maxI), epsilon);
	return left.slice(0, -1).concat(right);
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

function prepareCenter(pts: Pt[], closed: boolean, minStep = 6.5): Pt[] {
	if (pts.length < 2) return pts;
	if (closed && pts.length > 2) {
		const a = pts[0];
		const b = pts[pts.length - 1];
		if (Math.hypot(a.x - b.x, a.z - b.z) < 0.05) pts = pts.slice(0, -1);
	}
	// Dense verts before offset — sparse spacing scallops into stamp blobs.
	pts = decimate(pts, minStep);
	pts = rdp(pts, Math.min(1.6, minStep * 0.28));
	if (pts.length < 2) return pts;
	return closed ? chaikinClosed(pts, 8) : chaikinOpen(pts, 8);
}

function segNormal(ax: number, az: number, bx: number, bz: number, halfW: number): Pt {
	const dx = bx - ax;
	const dz = bz - az;
	const len = Math.hypot(dx, dz) || 1;
	return { x: (-dz / len) * halfW, z: (dx / len) * halfW };
}

/**
 * Offset left/right with mitered normals — full halfW at every vertex.
 * Soften sharp corners with a short bevel so joins don't fan into wedges.
 */
function ribbonOffsets(pts: Pt[], halfW: number, closed: boolean): { left: Pt[]; right: Pt[] } {
	const n = pts.length;
	const left: Pt[] = [];
	const right: Pt[] = [];
	for (let i = 0; i < n; i++) {
		const prev = pts[(i - 1 + n) % n];
		const cur = pts[i];
		const next = pts[(i + 1) % n];
		let nIn: Pt;
		let nOut: Pt;
		if (!closed && i === 0) {
			nOut = segNormal(cur.x, cur.z, next.x, next.z, halfW);
			left.push({ x: cur.x + nOut.x, z: cur.z + nOut.z });
			right.push({ x: cur.x - nOut.x, z: cur.z - nOut.z });
			continue;
		}
		if (!closed && i === n - 1) {
			nIn = segNormal(prev.x, prev.z, cur.x, cur.z, halfW);
			left.push({ x: cur.x + nIn.x, z: cur.z + nIn.z });
			right.push({ x: cur.x - nIn.x, z: cur.z - nIn.z });
			continue;
		}
		nIn = segNormal(prev.x, prev.z, cur.x, cur.z, halfW);
		nOut = segNormal(cur.x, cur.z, next.x, next.z, halfW);
		const nx = nIn.x + nOut.x;
		const nz = nIn.z + nOut.z;
		const nLen = Math.hypot(nx, nz) || 1;
		const sx = (nx / nLen) * halfW;
		const sz = (nz / nLen) * halfW;
		// Sharp kink: bevel instead of one spiked miter (looks like a lump).
		const inLen = Math.hypot(nIn.x, nIn.z) || 1;
		const outLen = Math.hypot(nOut.x, nOut.z) || 1;
		const dot = (nIn.x * nOut.x + nIn.z * nOut.z) / (inLen * outLen);
		if (dot < 0.25) {
			left.push(
				{ x: cur.x + nIn.x, z: cur.z + nIn.z },
				{ x: cur.x + nOut.x, z: cur.z + nOut.z },
			);
			right.push(
				{ x: cur.x - nIn.x, z: cur.z - nIn.z },
				{ x: cur.x - nOut.x, z: cur.z - nOut.z },
			);
			continue;
		}
		left.push({ x: cur.x + sx, z: cur.z + sz });
		right.push({ x: cur.x - sx, z: cur.z - sz });
	}
	return { left, right };
}

/** Near-closed open ribbons → treat as closed so S/F ends don't leave twin blunt lumps. */
function shouldCloseForDisplay(pts: Pt[], halfW: number, closed: boolean): boolean {
	if (closed || pts.length < 4) return closed;
	const a = pts[0];
	const b = pts[pts.length - 1];
	return Math.hypot(a.x - b.x, a.z - b.z) <= Math.max(halfW * 2.2, 8);
}

function polygonPath(left: Pt[], right: Pt[]): string {
	if (left.length < 2 || right.length < 2) return '';
	let d = 'M' + left[0].x.toFixed(2) + ',' + left[0].z.toFixed(2);
	for (let i = 1; i < left.length; i++) {
		d += 'L' + left[i].x.toFixed(2) + ',' + left[i].z.toFixed(2);
	}
	for (let i = right.length - 1; i >= 0; i--) {
		d += 'L' + right[i].x.toFixed(2) + ',' + right[i].z.toFixed(2);
	}
	d += 'Z';
	return d;
}

/**
 * Good centerline → one unified filled offset polygon (minimap road).
 * Smooths offset edges so paint doesn't read as stacked round-cap strokes.
 */
export function ribbonFilledPath(
	points: ReadonlyArray<WorldPt>,
	projectDepth: (point: WorldPt) => number,
	halfWidth: number,
	closed = false,
): string {
	const built = ribbonPolygons(points, projectDepth, halfWidth, closed);
	return built?.fill ?? '';
}

function ribbonPolygons(
	points: ReadonlyArray<WorldPt>,
	projectDepth: (point: WorldPt) => number,
	halfWidth: number,
	closed: boolean,
): { fill: string; edge: string } | null {
	if (points.length < 2 || halfWidth < 0.4) return null;
	// Dense centreline — step well under halfW so offset edges stay continuous.
	const minStep = Math.max(1.2, Math.min(2.8, halfWidth * 0.22));
	const raw = toPts(points, projectDepth);
	const close = shouldCloseForDisplay(raw, halfWidth, closed);
	const pts = prepareCenter(raw, close, minStep);
	if (pts.length < 2) return null;
	let { left, right } = ribbonOffsets(pts, halfWidth, close);
	// Smooth the road boundary itself (not just the centreline) — kills scallop stamps.
	left = close ? chaikinClosed(left, 3) : chaikinOpen(left, 3);
	right = close ? chaikinClosed(right, 3) : chaikinOpen(right, 3);
	left = decimate(left, Math.max(0.7, halfWidth * 0.08));
	right = decimate(right, Math.max(0.7, halfWidth * 0.08));
	const fill = polygonPath(left, right);
	if (!fill) return null;
	return { fill, edge: '' };
}

/** Compound fill path only (cheap) — Moore edge is separate / deferrable. */
export function ribbonUnionFill(pieces: ReadonlyArray<{ d: string; half: number }>): string {
	if (!pieces.length) return '';
	return pieces.map((p) => p.d).join('');
}

/**
 * Blend ribbon piece fills into one silhouette (smoke10).
 * Opaque nonzero compound fill hides joins; exterior outline is traced from the
 * rasterized union so internal seams are never stroked.
 */
export function ribbonUnionSilhouette(
	pieces: ReadonlyArray<{ d: string; half: number }>,
): { fill: string; edge: string } | null {
	const fill = ribbonUnionFill(pieces);
	if (!fill) return null;
	const edge = exteriorOutlineFromFills(pieces.map((p) => p.d));
	return { fill, edge };
}

/** Parse bbox from SVG path number pairs. */
function pathBounds(ds: string[]): { minX: number; minZ: number; maxX: number; maxZ: number } | null {
	let minX = Infinity,
		minZ = Infinity,
		maxX = -Infinity,
		maxZ = -Infinity;
	let any = false;
	for (const d of ds) {
		const nums = d.match(/-?\d+\.?\d*/g);
		if (!nums || nums.length < 2) continue;
		for (let i = 0; i + 1 < nums.length; i += 2) {
			const x = Number(nums[i]);
			const z = Number(nums[i + 1]);
			if (!Number.isFinite(x) || !Number.isFinite(z)) continue;
			any = true;
			if (x < minX) minX = x;
			if (x > maxX) maxX = x;
			if (z < minZ) minZ = z;
			if (z > maxZ) maxZ = z;
		}
	}
	return any ? { minX, minZ, maxX, maxZ } : null;
}

/**
 * Rasterize fills → Moore outline of the union → SVG path in world coords.
 * Only the outer perimeter (no internal join edges).
 * Caps max canvas side (~900px) so Bonebreaker doesn't hitch the UI thread.
 */
export function exteriorOutlineFromFills(ds: string[]): string {
	if (typeof document === 'undefined' || typeof Path2D === 'undefined') return '';
	const b = pathBounds(ds);
	if (!b) return '';
	const pad = 4;
	const spanX = b.maxX - b.minX + pad * 2;
	const spanZ = b.maxZ - b.minZ + pad * 2;
	const maxSide = 900;
	// Prefer sharp (up to 3×) but never blow past maxSide on either axis.
	const scale = Math.min(3, maxSide / Math.max(spanX, spanZ, 1));
	const w = Math.max(4, Math.ceil(spanX * scale));
	const h = Math.max(4, Math.ceil(spanZ * scale));
	if (w * h > 4_000_000) return '';
	const canvas = document.createElement('canvas');
	canvas.width = w;
	canvas.height = h;
	const ctx = canvas.getContext('2d', { willReadFrequently: true });
	if (!ctx) return '';
	ctx.clearRect(0, 0, w, h);
	ctx.fillStyle = '#ffffff';
	ctx.setTransform(scale, 0, 0, scale, (pad - b.minX) * scale, (pad - b.minZ) * scale);
	for (const d of ds) {
		try {
			ctx.fill(new Path2D(d), 'nonzero');
		} catch {
			/* ignore bad subpath */
		}
	}
	ctx.setTransform(1, 0, 0, 1, 0, 0);
	const img = ctx.getImageData(0, 0, w, h).data;
	const solid = (x: number, y: number) => {
		if (x < 0 || y < 0 || x >= w || y >= h) return false;
		return img[(y * w + x) * 4 + 3] > 128;
	};
	// Find a boundary seed: solid pixel with an empty neighbour (scan top→bottom).
	let sx = -1,
		sy = -1;
	outer: for (let y = 0; y < h; y++) {
		for (let x = 0; x < w; x++) {
			if (!solid(x, y)) continue;
			if (!solid(x - 1, y) || !solid(x + 1, y) || !solid(x, y - 1) || !solid(x, y + 1)) {
				sx = x;
				sy = y;
				break outer;
			}
		}
	}
	if (sx < 0) return '';
	// Moore neighbourhood clockwise from west.
	const dx = [-1, -1, 0, 1, 1, 1, 0, -1];
	const dy = [0, -1, -1, -1, 0, 1, 1, 1];
	const ring: Pt[] = [];
	let x = sx,
		y = sy;
	let dir = 0; // came from west → start looking from north-west of entry
	const startX = sx,
		startY = sy;
	for (let step = 0; step < w * h; step++) {
		ring.push({ x, z: y });
		// Backtrack: start search from dir+6 (left turn bias) for outer contour.
		let found = false;
		for (let k = 0; k < 8; k++) {
			const nd = (dir + 6 + k) % 8;
			const nx = x + dx[nd];
			const ny = y + dy[nd];
			if (!solid(nx, ny)) continue;
			x = nx;
			y = ny;
			dir = nd;
			found = true;
			break;
		}
		if (!found) break;
		if (x === startX && y === startY && ring.length > 8) break;
	}
	if (ring.length < 8) return '';
	// Pixel → world; keep verts dense so the exterior stroke stays crisp.
	const world: Pt[] = ring.map((p) => ({
		x: p.x / scale + b.minX - pad,
		z: p.z / scale + b.minZ - pad,
	}));
	const slim = decimate(world, 0.85);
	if (slim.length < 4) return '';
	return linePath(slim, true);
}

/** Stroke fallback / edge. */
export function ribbonRoadPath(
	points: ReadonlyArray<WorldPt>,
	projectDepth: (point: WorldPt) => number,
	closed = false,
): string {
	if (points.length < 2) return '';
	return linePath(prepareCenter(toPts(points, projectDepth), closed), closed);
}

export function ribbonCenterlinePath(
	points: ReadonlyArray<WorldPt>,
	projectDepth: (point: WorldPt) => number,
	closed = false,
): string {
	return ribbonRoadPath(points, projectDepth, closed);
}
