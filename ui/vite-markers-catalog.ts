import fs from 'node:fs'
import path from 'node:path'
import type { Plugin } from 'vite'

const VIRTUAL_ID = 'virtual:markers-catalog'
const RESOLVED_ID = '\0' + VIRTUAL_ID

/** Optional labels for short ids; new files use a title-cased stem. */
const RACER_LABELS: Record<string, string> = {
	a: 'Chevron',
	b: 'Triangle',
	c: 'Car',
	d: 'Circle',
	e: 'Pill',
	f: 'Diamond',
}

const MEDIC_LABELS: Record<string, string> = {
	a: 'Ring cross',
	b: 'Shield',
	c: 'Ambulance',
	d: 'Badge',
	e: 'Crosshair',
	f: 'Soft cross',
}

function titleCase(stem: string): string {
	return stem
		.split(/[-_]+/)
		.filter(Boolean)
		.map((p) => p.charAt(0).toUpperCase() + p.slice(1).toLowerCase())
		.join(' ')
}

function scanKind(dir: string, labels: Record<string, string>) {
	if (!fs.existsSync(dir)) return [] as { id: string; label: string; svg: string }[]
	const files = fs
		.readdirSync(dir)
		.filter((f) => f.toLowerCase().endsWith('.svg'))
		.sort((a, b) => a.localeCompare(b, undefined, { sensitivity: 'base' }))
	return files.map((file) => {
		const id = path.basename(file, path.extname(file)).toLowerCase()
		const svg = fs.readFileSync(path.join(dir, file), 'utf8')
		const label = labels[id] || titleCase(id)
		return { id, label, svg }
	})
}

function buildModule(root: string): string {
	const racerDir = path.join(root, 'static/markers/racer')
	const medicDir = path.join(root, 'static/markers/medic')
	const racer = scanKind(racerDir, RACER_LABELS)
	const medic = scanKind(medicDir, MEDIC_LABELS)
	return `export const RACER_MARKERS = ${JSON.stringify(racer)};
export const MEDIC_MARKERS = ${JSON.stringify(medic)};
`
}

/** Scans ui/static/markers/{racer,medic}/*.svg into a virtual module. */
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
				if (!norm.toLowerCase().endsWith('.svg')) return
				const mod = server.moduleGraph.getModuleById(RESOLVED_ID)
				if (mod) {
					server.moduleGraph.invalidateModule(mod)
					server.ws.send({ type: 'full-reload' })
				}
			})
		},
	}
}
