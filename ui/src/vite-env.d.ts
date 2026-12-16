/// <reference types="svelte" />
/// <reference types="vite/client" />

declare module 'virtual:markers-catalog' {
	export type MarkerCatalogEntry = {
		id: string;
		label: string;
		svg: string;
	};
	export const RACER_MARKERS: MarkerCatalogEntry[];
	export const MEDIC_MARKERS: MarkerCatalogEntry[];
}
