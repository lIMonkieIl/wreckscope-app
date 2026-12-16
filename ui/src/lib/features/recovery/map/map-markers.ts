/**
 * Map markers: catalog from ui/static/markers/{racer,medic}/ (Vite virtual module).
 * Lanes: svg (currentColor), png-tint (mask), png-fixed (no Field/Medic tint).
 * Place # and medic cross are drawn by the map, not baked into assets.
 */
import { MEDIC_MARKERS, RACER_MARKERS } from 'virtual:markers-catalog';
import type { MarkerCatalogEntry, MarkerLane } from 'virtual:markers-catalog';

export type MarkerStyleId = string;
export type { MarkerLane };

export type MarkerEntry = MarkerCatalogEntry;

/** Fixed map colours for race places 1–3 (gold / silver / bronze). P4+ use Field. */
export const PLACE_MARKER_COLOURS = ['#f5c542', '#c0c8d0', '#cd7f32'] as const;

/** Medic preview / other-medic map fill. */
export const MEDIC_MARKER_COLOUR = '#55c3feff';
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

/** Field / Medic colour applies only to svg + png-tint lanes. */
export function markerIsTintable(entry: MarkerEntry | undefined): boolean {
	return !!entry?.tintable;
}

export function markerLane(entry: MarkerEntry | undefined): MarkerLane {
	return entry?.lane || 'svg';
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
	return first || (kind === 'medic' ? 'wrecker' : 'sedan');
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

function entryPlaceDy(entry: MarkerEntry | undefined): number {
	if (!entry) return 1;
	if (typeof entry.placeDy === 'number' && Number.isFinite(entry.placeDy)) return entry.placeDy;
	if (entry.svg) return parseMarkerSvg(entry.svg)?.placeDy ?? 1;
	return 1;
}

function entryCrossKind(entry: MarkerEntry | undefined): string {
	if (!entry) return 'mid';
	if (entry.cross) return entry.cross;
	if (entry.svg) return parseMarkerSvg(entry.svg)?.crossKind || 'mid';
	return 'mid';
}

/** Place-number baseline offset from SVG data-place-dy / meta (default 1). */
export function racerPlaceDy(style: MarkerStyleId): number {
	return entryPlaceDy(racerById.get(style));
}

/** Medic overlay cross path from SVG data-cross / meta (default mid). */
export function medicCrossPath(style: MarkerStyleId): string | null {
	const kind = entryCrossKind(medicById.get(style));
	if (kind === 'none') return null;
	return CROSS_PATHS[kind] || CROSS_PATHS.mid;
}

export function medicCrossStrokeWidth(style: MarkerStyleId): number {
	const kind = entryCrossKind(medicById.get(style));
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
 * Marker icon budget in carLayer user units (screen-constant; matches a–f).
 * Art sits in CONTENT_* so a silhouette outline (~strokeWidth) has room and never
 * clips into a square frame. Do not reference removed PNG_HALF — use these names.
 */
const MARKER_HALF = 14;
const MARKER_SIZE = 28;
/** Optical content box (±10) — same visual weight target as a–f path extents. */
const CONTENT_HALF = 10;
const CONTENT_ORIGIN = -CONTENT_HALF;
const CONTENT_SIZE = CONTENT_HALF * 2;

export type MarkerPreviewOutline = {
	outline?: boolean;
	stroke?: string;
	strokeWidth?: number;
	/**
	 * Stable unique suffix for filter/mask ids within one SVG document.
	 * Required when the same style is previewed more than once (composite strip).
	 * Do not use a global counter — that thrash-rebuilds {@html} and can kill Zag popovers.
	 */
	uid?: string;
};

/**
 * Nested svg host locks icon size in parent user units (carLayer is screen-space).
 * overflow=visible so silhouette outlines can extend past the 28×28 box slightly.
 */
function markerIconHost(doc: Document, viewBox = '-14 -14 28 28'): SVGSVGElement {
	const host = doc.createElementNS('http://www.w3.org/2000/svg', 'svg');
	host.setAttribute('x', String(-MARKER_HALF));
	host.setAttribute('y', String(-MARKER_HALF));
	host.setAttribute('width', String(MARKER_SIZE));
	host.setAttribute('height', String(MARKER_SIZE));
	host.setAttribute('viewBox', viewBox);
	host.setAttribute('overflow', 'visible');
	return host;
}

function setImageHref(img: SVGImageElement, url: string): void {
	img.setAttribute('href', url);
	img.setAttributeNS('http://www.w3.org/1999/xlink', 'href', url);
}

let filterSeq = 0;

/** Silhouette outline (feMorphology) — even on every lane; no square/circle frame mismatch. */
function appendOutlineFilter(
	defs: SVGDefsElement,
	doc: Document,
	stroke: string,
	strokeWidth: number,
): string {
	const id = `wf2-mk-outline-${++filterSeq}`;
	const radius = Math.max(0.55, strokeWidth * 0.55);
	const filter = doc.createElementNS('http://www.w3.org/2000/svg', 'filter');
	filter.setAttribute('id', id);
	filter.setAttribute('x', '-40%');
	filter.setAttribute('y', '-40%');
	filter.setAttribute('width', '180%');
	filter.setAttribute('height', '180%');
	filter.setAttribute('color-interpolation-filters', 'sRGB');

	const morph = doc.createElementNS('http://www.w3.org/2000/svg', 'feMorphology');
	morph.setAttribute('in', 'SourceAlpha');
	morph.setAttribute('operator', 'dilate');
	morph.setAttribute('radius', String(radius));
	morph.setAttribute('result', 'dilated');

	const flood = doc.createElementNS('http://www.w3.org/2000/svg', 'feFlood');
	flood.setAttribute('flood-color', stroke);
	flood.setAttribute('result', 'flood');

	const comp = doc.createElementNS('http://www.w3.org/2000/svg', 'feComposite');
	comp.setAttribute('in', 'flood');
	comp.setAttribute('in2', 'dilated');
	comp.setAttribute('operator', 'in');
	comp.setAttribute('result', 'outline');

	const merge = doc.createElementNS('http://www.w3.org/2000/svg', 'feMerge');
	const n1 = doc.createElementNS('http://www.w3.org/2000/svg', 'feMergeNode');
	n1.setAttribute('in', 'outline');
	const n2 = doc.createElementNS('http://www.w3.org/2000/svg', 'feMergeNode');
	n2.setAttribute('in', 'SourceGraphic');
	merge.append(n1, n2);

	filter.append(morph, flood, comp, merge);
	defs.appendChild(filter);
	return id;
}

function outlineFilterMarkup(id: string, stroke: string, strokeWidth: number): string {
	const radius = Math.max(0.55, strokeWidth * 0.55);
	return `<filter id="${id}" x="-40%" y="-40%" width="180%" height="180%" color-interpolation-filters="sRGB"><feMorphology in="SourceAlpha" operator="dilate" radius="${radius}" result="dilated"/><feFlood flood-color="${stroke}" result="flood"/><feComposite in="flood" in2="dilated" operator="in" result="outline"/><feMerge><feMergeNode in="outline"/><feMergeNode in="SourceGraphic"/></feMerge></filter>`;
}

function wrapWithOutline(
	host: SVGSVGElement,
	art: SVGGElement,
	opts: MarkerTintOpts,
	doc: Document,
): void {
	const defs = doc.createElementNS('http://www.w3.org/2000/svg', 'defs');
	host.appendChild(defs);
	if (opts.outline !== false) {
		const fid = appendOutlineFilter(defs, doc, opts.stroke, opts.strokeWidth);
		art.setAttribute('filter', `url(#${fid})`);
	}
	host.appendChild(art);
}

function appendPngFixed(
	parent: SVGElement,
	url: string,
	opts: MarkerTintOpts,
	doc: Document,
): void {
	const host = markerIconHost(doc);
	const art = doc.createElementNS('http://www.w3.org/2000/svg', 'g');
	const img = doc.createElementNS('http://www.w3.org/2000/svg', 'image');
	setImageHref(img, url);
	img.setAttribute('x', String(CONTENT_ORIGIN));
	img.setAttribute('y', String(CONTENT_ORIGIN));
	img.setAttribute('width', String(CONTENT_SIZE));
	img.setAttribute('height', String(CONTENT_SIZE));
	img.setAttribute('preserveAspectRatio', 'xMidYMid meet');
	art.appendChild(img);
	wrapWithOutline(host, art, opts, doc);
	parent.appendChild(host);
}

function appendPngTint(
	parent: SVGElement,
	url: string,
	opts: MarkerTintOpts,
	doc: Document,
): void {
	const host = markerIconHost(doc);
	const art = doc.createElementNS('http://www.w3.org/2000/svg', 'g');
	const defs = doc.createElementNS('http://www.w3.org/2000/svg', 'defs');
	const maskId = `wf2-mk-mask-${++filterSeq}`;
	const mask = doc.createElementNS('http://www.w3.org/2000/svg', 'mask');
	mask.setAttribute('id', maskId);
	mask.setAttribute('maskUnits', 'objectBoundingBox');
	mask.setAttribute('maskContentUnits', 'objectBoundingBox');
	mask.setAttribute('x', '0');
	mask.setAttribute('y', '0');
	mask.setAttribute('width', '1');
	mask.setAttribute('height', '1');
	const maskImg = doc.createElementNS('http://www.w3.org/2000/svg', 'image');
	setImageHref(maskImg, url);
	maskImg.setAttribute('x', '0');
	maskImg.setAttribute('y', '0');
	maskImg.setAttribute('width', '1');
	maskImg.setAttribute('height', '1');
	maskImg.setAttribute('preserveAspectRatio', 'xMidYMid meet');
	mask.appendChild(maskImg);
	defs.appendChild(mask);
	host.appendChild(defs);

	const body = doc.createElementNS('http://www.w3.org/2000/svg', 'rect');
	body.setAttribute('x', String(CONTENT_ORIGIN));
	body.setAttribute('y', String(CONTENT_ORIGIN));
	body.setAttribute('width', String(CONTENT_SIZE));
	body.setAttribute('height', String(CONTENT_SIZE));
	body.setAttribute('fill', opts.fill);
	body.setAttribute('mask', `url(#${maskId})`);
	art.appendChild(body);
	wrapWithOutline(host, art, opts, doc);
	parent.appendChild(host);
}

/**
 * Append tinted marker body shapes from an SVG file into a parent <g>.
 * Fill-only shapes + shared silhouette outline filter (same as PNG lanes).
 */
export function appendTintedMarkerBody(
	parent: SVGElement,
	svgText: string,
	opts: MarkerTintOpts,
	doc: Document = document,
): void {
	const parsed = parseMarkerSvg(svgText);
	if (!parsed) return;
	const vb = parsed.root.getAttribute('viewBox') || '-14 -14 28 28';
	const host = markerIconHost(doc, vb);
	const art = doc.createElementNS('http://www.w3.org/2000/svg', 'g');
	for (const child of Array.from(parsed.root.childNodes)) {
		if (child.nodeType !== 1) continue;
		const node = doc.importNode(child, true) as Element;
		if (
			node instanceof SVGElement &&
			/^(path|circle|rect|polygon|ellipse)$/i.test(node.tagName)
		) {
			tintFillOnly(node, opts.fill);
		} else {
			for (const el of Array.from(
				node.querySelectorAll('path, circle, rect, polygon, ellipse'),
			)) {
				tintFillOnly(el as Element, opts.fill);
			}
		}
		art.appendChild(node);
	}
	wrapWithOutline(host, art, opts, doc);
	parent.appendChild(host);
}

/** Append marker body for any catalog lane (svg / png-tint / png-fixed). */
export function appendMarkerBody(
	parent: SVGElement,
	entry: MarkerEntry,
	opts: MarkerTintOpts,
	doc: Document = document,
): void {
	if (entry.lane === 'png-fixed' && entry.url) {
		appendPngFixed(parent, entry.url, opts, doc);
		return;
	}
	if (entry.lane === 'png-tint' && entry.url) {
		appendPngTint(parent, entry.url, opts, doc);
		return;
	}
	if (entry.svg) {
		appendTintedMarkerBody(parent, entry.svg, opts, doc);
	}
}

/**
 * Recolour tintable fills. Outline is the shared feMorphology filter — clear
 * unset/body strokes so shapes don't double-outline, but keep authored detail
 * strokes (classic medic axles, pack windows, etc.).
 */
function tintFillOnly(el: Element, fill: string): void {
	const f = (el.getAttribute('fill') || '').trim().toLowerCase();
	if (!f || f === 'currentcolor' || f === '#000' || f === 'black') {
		el.setAttribute('fill', fill);
	}
	const s = (el.getAttribute('stroke') || '').trim().toLowerCase();
	if (!s || s === 'currentcolor' || s === '#000' || s === 'black') {
		el.setAttribute('stroke', 'none');
		el.setAttribute('stroke-width', '0');
	}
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
		const s = (el.getAttribute('stroke') || '').trim().toLowerCase();
		if (!s || s === 'currentcolor' || s === '#000' || s === 'black') {
			el.setAttribute('stroke', 'none');
			el.setAttribute('stroke-width', '0');
		}
	}
	return root.innerHTML;
}

function previewIdToken(raw: string): string {
	const t = raw.replace(/[^a-zA-Z0-9_-]+/g, '').slice(0, 48);
	return t || 'x';
}

/**
 * Full preview inner HTML for any lane (settings pickers / composite).
 * Outline is baked via the same silhouette filter as the map — no CSS square strokes.
 * Filter/mask ids are stable for a given uid so {@html} does not churn every flush.
 */
export function markerPreviewMarkup(
	entry: MarkerEntry,
	fill: string,
	preview: MarkerPreviewOutline = {},
): string {
	const outline = preview.outline !== false;
	const stroke = preview.stroke || '#ffffff';
	const strokeWidth = preview.strokeWidth ?? 1.4;
	const uid = previewIdToken(preview.uid || entry.id);
	const oid = `wf2-prev-out-${uid}`;
	const outlineDef = outline ? outlineFilterMarkup(oid, stroke, strokeWidth) : '';
	const filterAttr = outline ? ` filter="url(#${oid})"` : '';

	if (entry.lane === 'png-fixed' && entry.url) {
		const img = `<image href="${entry.url}" xlink:href="${entry.url}" x="${CONTENT_ORIGIN}" y="${CONTENT_ORIGIN}" width="${CONTENT_SIZE}" height="${CONTENT_SIZE}" preserveAspectRatio="xMidYMid meet" />`;
		return `<defs>${outlineDef}</defs><g${filterAttr}>${img}</g>`;
	}
	if (entry.lane === 'png-tint' && entry.url) {
		const paint = previewPaintColour(fill, fill);
		const mid = `wf2-prev-mask-${uid}`;
		return `<defs>${outlineDef}<mask id="${mid}" maskUnits="objectBoundingBox" maskContentUnits="objectBoundingBox" x="0" y="0" width="1" height="1"><image href="${entry.url}" xlink:href="${entry.url}" x="0" y="0" width="1" height="1" preserveAspectRatio="xMidYMid meet" /></mask></defs><g${filterAttr}><rect x="${CONTENT_ORIGIN}" y="${CONTENT_ORIGIN}" width="${CONTENT_SIZE}" height="${CONTENT_SIZE}" fill="${paint}" mask="url(#${mid})" /></g>`;
	}
	if (entry.svg) {
		const inner = markerPreviewInnerHtml(entry.svg, fill);
		return `<defs>${outlineDef}</defs><g${filterAttr}>${inner}</g>`;
	}
	return '';
}

export function markerViewBox(entry: MarkerEntry | string): string {
	if (typeof entry === 'string') {
		return parseMarkerSvg(entry)?.root.getAttribute('viewBox') || '-14 -14 28 28';
	}
	if (entry.lane === 'png-tint' || entry.lane === 'png-fixed') return '-14 -14 28 28';
	if (entry.svg) return parseMarkerSvg(entry.svg)?.root.getAttribute('viewBox') || '-14 -14 28 28';
	return '-14 -14 28 28';
}

/** Body icon scale in Settings / map (wide usable range across svg + png lanes). */
export const MARKER_BODY_SIZE = { min: 25, max: 300 } as const;
/** Place # / medic-cross overlay scale (still relative to body). */
export const MARKER_OVERLAY_SIZE = { min: 40, max: 200 } as const;

export function normalizeMarkerSizePct(
	value: number | undefined,
	fallback = 100,
	bounds: { min: number; max: number } = MARKER_BODY_SIZE,
): number {
	const lo = bounds.min;
	const hi = bounds.max;
	const n = Math.round(Number(value));
	if (Number.isFinite(n) && n >= lo && n <= hi) return n;
	const f = Math.round(Number(fallback));
	if (Number.isFinite(f) && f >= lo && f <= hi) return f;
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
