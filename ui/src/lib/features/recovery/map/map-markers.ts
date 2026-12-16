/**
 * Map markers: SVG bodies from ui/static/markers/{racer,medic}/ (Vite catalog).
 * Place # and medic cross are drawn by the map, not baked into SVG files.
 */
import { MEDIC_MARKERS, RACER_MARKERS } from 'virtual:markers-catalog';

export type MarkerStyleId = string;

export type MarkerEntry = {
	id: string;
	label: string;
	svg: string;
};

/** Fixed map colours for race places 1–3 (gold / silver / bronze). P4+ use Field. */
export const PLACE_MARKER_COLOURS = ['#f5c542', '#c0c8d0', '#cd7f32'] as const;

/** Medic preview / other-medic map fill. */
export const MEDIC_MARKER_COLOUR = '#4fd1c5';
/** Self-medic map fill (brighter). */
export const SELF_MEDIC_MARKER_COLOUR = '#2eb8c9';

export const RACER_MARKER_OPTIONS: MarkerEntry[] = RACER_MARKERS;
export const MEDIC_MARKER_OPTIONS: MarkerEntry[] = MEDIC_MARKERS;

/** Legacy G–L (sheet) → A–F after classic row removed. */
const LEGACY_SHEET: Record<string, string> = {
	g: 'a',
	h: 'b',
	i: 'c',
	j: 'd',
	k: 'e',
	l: 'f',
};

const STYLE_ID_RE = /^[a-z][a-z0-9_-]{0,31}$/;

function markerIndex(kind: 'racer' | 'medic'): Map<string, MarkerEntry> {
	const list = kind === 'medic' ? MEDIC_MARKER_OPTIONS : RACER_MARKER_OPTIONS;
	return new Map(list.map((m) => [m.id, m]));
}

const racerById = markerIndex('racer');
const medicById = markerIndex('medic');

export function listMarkerOptions(kind: 'racer' | 'medic'): MarkerEntry[] {
	return kind === 'medic' ? MEDIC_MARKER_OPTIONS : RACER_MARKER_OPTIONS;
}

export function getMarkerEntry(kind: 'racer' | 'medic', id: string): MarkerEntry | undefined {
	return (kind === 'medic' ? medicById : racerById).get(id);
}

export function normalizeMarkerStyle(
	value: string | undefined,
	fallback: MarkerStyleId,
	kind: 'racer' | 'medic' = 'racer',
): MarkerStyleId {
	const raw = (value || '').toLowerCase().trim();
	const mapped = LEGACY_SHEET[raw] || raw;
	const catalog = kind === 'medic' ? medicById : racerById;
	if (mapped && catalog.has(mapped)) return mapped;
	if (mapped && STYLE_ID_RE.test(mapped)) {
		// Unknown slug still accepted (settings persist); map falls back visually.
		return mapped;
	}
	const fb = (fallback || '').toLowerCase().trim();
	const fbMapped = LEGACY_SHEET[fb] || fb;
	if (fbMapped && catalog.has(fbMapped)) return fbMapped;
	const first = catalog.keys().next().value;
	return first || (kind === 'medic' ? 'a' : 'b');
}

const CROSS_PATHS: Record<string, string> = {
	inner: 'M-3.6 0 H3.6 M0 -3.6 V3.6',
	mid: 'M-3.4 0 H3.4 M0 -3.4 V3.4',
	roof: 'M-3 -7.5 H3 M0 -10.2 V-4.8',
	wide: 'M-8.8 0 H8.8 M0 -8.8 V8.8',
};

type ParsedMarker = {
	root: SVGSVGElement;
	placeDy: number;
	crossKind: string;
};

const parsedCache = new Map<string, ParsedMarker | null>();

function parseMarkerSvg(svgText: string): ParsedMarker | null {
	const hit = parsedCache.get(svgText);
	if (hit !== undefined) return hit;
	const doc = new DOMParser().parseFromString(svgText, 'image/svg+xml');
	const root = doc.documentElement;
	if (!root || root.tagName.toLowerCase() !== 'svg' || doc.querySelector('parsererror')) {
		parsedCache.set(svgText, null);
		return null;
	}
	const svg = root as unknown as SVGSVGElement;
	const dyRaw = svg.getAttribute('data-place-dy');
	const dy = dyRaw != null ? Number(dyRaw) : NaN;
	const parsed: ParsedMarker = {
		root: svg,
		placeDy: Number.isFinite(dy) ? dy : 1,
		crossKind: (svg.getAttribute('data-cross') || 'mid').toLowerCase(),
	};
	parsedCache.set(svgText, parsed);
	return parsed;
}

/** Place-number baseline offset from SVG data-place-dy (default 1). */
export function racerPlaceDy(style: MarkerStyleId): number {
	const entry = racerById.get(style);
	if (!entry) return 1;
	return parseMarkerSvg(entry.svg)?.placeDy ?? 1;
}

/** Medic overlay cross path from SVG data-cross (default mid). */
export function medicCrossPath(style: MarkerStyleId): string | null {
	const entry = medicById.get(style);
	const kind = entry ? parseMarkerSvg(entry.svg)?.crossKind || 'mid' : 'mid';
	if (kind === 'none') return null;
	return CROSS_PATHS[kind] || CROSS_PATHS.mid;
}

export function medicCrossStrokeWidth(style: MarkerStyleId): number {
	const entry = medicById.get(style);
	const kind = entry ? parseMarkerSvg(entry.svg)?.crossKind || 'mid' : 'mid';
	return kind === 'wide' ? 1.8 : 2.2;
}

export type MarkerTintOpts = {
	fill: string;
	stroke: string;
	strokeWidth: number;
	/** When false, body has no stroke (fill only). Default true. */
	outline?: boolean;
};

/**
 * Append tinted marker body shapes from an SVG file into a parent <g>.
 * Recolours fill="currentColor" (and bare fills) to opts.fill; applies stroke when outline.
 */
export function appendTintedMarkerBody(
	parent: SVGElement,
	svgText: string,
	opts: MarkerTintOpts,
	doc: Document = document,
): void {
	const parsed = parseMarkerSvg(svgText);
	if (!parsed) return;
	for (const child of Array.from(parsed.root.childNodes)) {
		if (child.nodeType !== 1) continue;
		const node = doc.importNode(child, true) as Element;
		if (
			node instanceof SVGElement &&
			/^(path|circle|rect|polygon|ellipse)$/i.test(node.tagName)
		) {
			tintShape(node, opts);
		} else {
			for (const el of Array.from(
				node.querySelectorAll('path, circle, rect, polygon, ellipse'),
			)) {
				tintShape(el as Element, opts);
			}
		}
		parent.appendChild(node);
	}
}

function tintShape(el: Element, opts: MarkerTintOpts): void {
	const fill = (el.getAttribute('fill') || '').trim().toLowerCase();
	if (!fill || fill === 'currentcolor' || fill === '#000' || fill === 'black') {
		el.setAttribute('fill', opts.fill);
	}
	if (opts.outline === false) {
		el.setAttribute('stroke', 'none');
		el.setAttribute('stroke-width', '0');
		return;
	}
	el.setAttribute('stroke', opts.stroke);
	el.setAttribute('stroke-width', String(opts.strokeWidth));
	el.setAttribute('stroke-linejoin', 'round');
}

/** Solid #RRGGBB for settings previews (strips alpha / rejects junk). */
export function previewPaintColour(value: string | undefined, fallback: string): string {
	const raw = (value || '').trim();
	const m = raw.match(/^#([0-9a-fA-F]{6})([0-9a-fA-F]{2})?$/);
	if (m) return `#${m[1].toLowerCase()}`;
	return fallback;
}

/**
 * Inner markup for settings preview with an explicit body fill
 * (not CSS currentColor — avoids shared/inherited tint between side-by-side pickers).
 */
export function markerPreviewInnerHtml(svgText: string, fill: string): string {
	const parsed = parseMarkerSvg(svgText);
	if (!parsed) return '';
	const root = parsed.root.cloneNode(true) as SVGSVGElement;
	const paint = previewPaintColour(fill, fill);
	for (const el of Array.from(root.querySelectorAll('path, circle, rect, polygon, ellipse'))) {
		const f = (el.getAttribute('fill') || '').trim().toLowerCase();
		if (!f || f === 'currentcolor' || f === '#000' || f === 'black') {
			el.setAttribute('fill', paint);
		}
	}
	return root.innerHTML;
}

export function markerViewBox(svgText: string): string {
	return parseMarkerSvg(svgText)?.root.getAttribute('viewBox') || '-14 -14 28 28';
}

export function normalizeMarkerSizePct(value: number | undefined, fallback = 100): number {
	const n = Math.round(Number(value));
	if (Number.isFinite(n) && n >= 50 && n <= 160) return n;
	const f = Math.round(Number(fallback));
	if (Number.isFinite(f) && f >= 50 && f <= 160) return f;
	return 100;
}

export function normalizeMarkerOpacityPct(value: number | undefined, fallback = 100): number {
	const n = Math.round(Number(value));
	if (Number.isFinite(n) && n >= 5 && n <= 100) return n;
	const f = Math.round(Number(fallback));
	if (Number.isFinite(f) && f >= 5 && f <= 100) return f;
	return 100;
}

/** Overlay nudge (−20…20). +E = right, +N = up (negated to SVG y). */
export function normalizeMarkerOverlayOffset(value: number | undefined, fallback = 0): number {
	const n = Math.round(Number(value));
	if (Number.isFinite(n) && n >= -20 && n <= 20) return n;
	const f = Math.round(Number(fallback));
	if (Number.isFinite(f) && f >= -20 && f <= 20) return f;
	return 0;
}

/** Settings preview fill for racers — pack/rest Field colour (not P1–3). */
export function racerPreviewColour(fieldColour?: string, fallback = '#45d4ac'): string {
	return previewPaintColour(fieldColour, fallback);
}

/** Settings preview fill for medics — live Medic colour. */
export function medicPreviewColour(medicColour?: string, fallback = MEDIC_MARKER_COLOUR): string {
	return previewPaintColour(medicColour, fallback);
}
