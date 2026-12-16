/// <reference types="svelte" />
/// <reference types="vite/client" />

declare module 'virtual:markers-catalog' {
	export type MarkerLane = 'svg' | 'png-tint' | 'png-fixed';

	export type MarkerCatalogEntry = {
		id: string;
		label: string;
		lane: MarkerLane;
		svg?: string;
		url?: string;
		placeDy?: number;
		cross?: string;
		tintable: boolean;
	};

	export const RACER_MARKERS: MarkerCatalogEntry[];
	export const MEDIC_MARKERS: MarkerCatalogEntry[];
}
