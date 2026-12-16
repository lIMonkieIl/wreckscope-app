import fs from 'node:fs'
import path from 'node:path'
import type { Plugin } from 'vite'

const VIRTUAL_ID = 'virtual:markers-catalog'
const RESOLVED_ID = '\0' + VIRTUAL_ID

/** Optional labels for short ids; new files use a title-cased stem or meta.label. */
/**
 * Classic styles stay selectable alongside pack icons.
 * Medic `classic` = pre-catalog car silhouette (used for ages before style picking).
 * Racer `a` = arrow; medic `a` = ring (kept, listed after classic car).
 */
const RACER_LABELS: Record<string, string> = {
	a: 'Arrow',
	b: 'Triangle',
	c: 'Car',
	d: 'Circle',
	e: 'Pill',
	f: 'Diamond',
	sedan: 'Sedan (flat)',
}

const MEDIC_LABELS: Record<string, string> = {
	classic: 'Classic car (original)',
	a: 'Ring cross',
	b: 'Shield',
	c: 'Ambulance',
	d: 'Badge',
	e: 'Crosshair',
	f: 'Soft cross',
	wrecker: 'Wrecker (tow)',
}

/** Originals first: medic classic car, then a–f, then pack styles. */
function markerSortKey(id: string): string {
	if (id === 'classic') return '0-0-classic'
	if (/^[a-f]$/.test(id)) return `0-1-${id}`
	return `1-${id}`
}

export type MarkerLane = 'svg' | 'png-tint' | 'png-fixed'

export type MarkerCatalogEntry = {
	id: string
	label: string
	lane: MarkerLane
	/** Inline SVG markup (lane svg). */
	svg?: string
	/** Public URL under /markers/... (png lanes). */
	url?: string
	placeDy?: number
	cross?: string
	/** True for svg + png-tint; false for png-fixed. */
	tintable: boolean
}

type MetaFile = {
	tint?: 'mask' | 'none'
	label?: string
	placeDy?: number
	cross?: string
}

function titleCase(stem: string): string {
	return stem
		.split(/[-_]+/)
		.filter(Boolean)
		.map((p) => p.charAt(0).toUpperCase() + p.slice(1).toLowerCase())
		.join(' ')
}

function readMeta(dir: string, stem: string): MetaFile | null {
	const metaPath = path.join(dir, `${stem}.meta.json`)
	if (!fs.existsSync(metaPath)) return null
	try {
		return JSON.parse(fs.readFileSync(metaPath, 'utf8')) as MetaFile
	} catch {
		return null
	}
}

function parseSvgHints(svg: string): { placeDy?: number; cross?: string } {
	const dyRaw = svg.match(/\bdata-place-dy="([^"]+)"/i)?.[1]
	const dy = dyRaw != null ? Number(dyRaw) : NaN
	const cross = svg.match(/\bdata-cross="([^"]+)"/i)?.[1]
	return {
		placeDy: Number.isFinite(dy) ? dy : undefined,
		cross: cross ? cross.toLowerCase() : undefined,
	}
}

function scanKind(
	dir: string,
	kind: 'racer' | 'medic',
	labels: Record<string, string>,
): MarkerCatalogEntry[] {
	if (!fs.existsSync(dir)) return []
	const files = fs.readdirSync(dir)
	const entries: MarkerCatalogEntry[] = []

	for (const file of files.sort((a, b) => {
		const ia = path.basename(a, path.extname(a)).toLowerCase()
		const ib = path.basename(b, path.extname(b)).toLowerCase()
		return markerSortKey(ia).localeCompare(markerSortKey(ib), undefined, { sensitivity: 'base' })
	})) {
		const lower = file.toLowerCase()
		const stem = path.basename(file, path.extname(file))
		const id = stem.toLowerCase()

		if (lower.endsWith('.svg')) {
			const svg = fs.readFileSync(path.join(dir, file), 'utf8')
			const hints = parseSvgHints(svg)
			entries.push({
				id,
				label: labels[id] || titleCase(id),
				lane: 'svg',
				svg,
				tintable: true,
				placeDy: hints.placeDy,
				cross: hints.cross,
			})
			continue
		}

		if (!lower.endsWith('.png')) continue
		const meta = readMeta(dir, stem)
		if (!meta) continue // require sidecar so previews/etc. stay out of catalog
		const tint = meta.tint === 'mask' ? 'mask' : 'none'
		const lane: MarkerLane = tint === 'mask' ? 'png-tint' : 'png-fixed'
		entries.push({
			id,
			label: meta.label || labels[id] || titleCase(id),
			lane,
			url: `/markers/${kind}/${file}`,
			tintable: lane === 'png-tint',
			placeDy: typeof meta.placeDy === 'number' ? meta.placeDy : undefined,
			cross: meta.cross ? String(meta.cross).toLowerCase() : undefined,
		})
	}

	return entries
}

function buildModule(root: string): string {
	const racerDir = path.join(root, 'static/markers/racer')
	const medicDir = path.join(root, 'static/markers/medic')
	const racer = scanKind(racerDir, 'racer', RACER_LABELS)
	const medic = scanKind(medicDir, 'medic', MEDIC_LABELS)
	return `export const RACER_MARKERS = ${JSON.stringify(racer)};
export const MEDIC_MARKERS = ${JSON.stringify(medic)};
`
}

/** Scans ui/static/markers/{racer,medic} SVG + PNG(+meta) into a virtual module. */
export function markersCatalogPlugin(root: string): Plugin {
	const watchDirs = [
		path.join(root, 'static/markers/racer'),
		path.join(root, 'static/markers/medic'),
	]

	return {
		name: 'markers-catalog',
		resolveId(id) {
			if (id === VIRTUAL_ID) return RESOLVED_ID
		},
		load(id) {
			if (id === RESOLVED_ID) return buildModule(root)
		},
		configureServer(server) {
			for (const dir of watchDirs) {
				if (fs.existsSync(dir)) server.watcher.add(dir)
			}
			server.watcher.on('all', (_event, file) => {
				const norm = file.replace(/\\/g, '/')
				if (!norm.includes('/static/markers/')) return
				const l = norm.toLowerCase()
				if (!l.endsWith('.svg') && !l.endsWith('.png') && !l.endsWith('.meta.json')) return
				const mod = server.moduleGraph.getModuleById(RESOLVED_ID)
				if (mod) {
					server.moduleGraph.invalidateModule(mod)
					server.ws.send({ type: 'full-reload' })
				}
			})
		},
	}
}
