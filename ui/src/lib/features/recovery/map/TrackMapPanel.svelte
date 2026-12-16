<script lang="ts">
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import BetweenRaceSlideshow from '../BetweenRaceSlideshow.svelte';
	import Incident from '../Incident.svelte';
	import type { BetweenRaceAssets, BetweenRacePack, BetweenRaceSlide } from '../betweenRace';
	import type { RecoveryCar, SpeedUnit } from '../telemetry';

	let {
		raceView,
		portraitDock,
		landscapeDock,
		landscape,
		dockSize,
		driverUpMap = $bindable(),
		elevatedMap = $bindable(),
		drawTrackOutline = false,
		dismissedCount,
		incidents,
		speedUnit,
		mapStatus,
		emptyCars,
		betweenRacePack = null,
		betweenRaceSlide = null,
		betweenRaceAssets = null,
		betweenRaceReplaySeconds = 30,
		carPreview = () => '',
		onUndo,
		onSetDriverUp,
		onSetElevated,
		onToggleDrawTrack,
		onFocusIncident,
		onDismiss,
		onDockPointerDown,
		onDockPointerMove,
		onDockLostCapture,
		onDockKeyDown,
	}: {
		raceView: boolean;
		portraitDock: number;
		landscapeDock: number;
		landscape: boolean;
		dockSize: number;
		driverUpMap: boolean;
		elevatedMap: boolean;
		drawTrackOutline?: boolean;
		dismissedCount: number;
		incidents: RecoveryCar[];
		speedUnit: SpeedUnit;
		mapStatus: string[];
		emptyCars: boolean;
		betweenRacePack?: BetweenRacePack | null;
		betweenRaceSlide?: BetweenRaceSlide | null;
		betweenRaceAssets?: BetweenRaceAssets | null;
		betweenRaceReplaySeconds?: number;
		carPreview?: (id?: string) => string;
		onUndo: () => void;
		onSetDriverUp: (value: boolean) => void;
		onSetElevated: (value: boolean) => void;
		onToggleDrawTrack: (value: boolean) => void;
		onFocusIncident: (slot: number) => void;
		onDismiss: (id?: string) => void;
		onDockPointerDown: (event: PointerEvent & { currentTarget: HTMLDivElement }) => void;
		onDockPointerMove: (event: PointerEvent) => void;
		onDockLostCapture: () => void;
		onDockKeyDown: (event: KeyboardEvent) => void;
	} = $props();

	let slideshowActive = $derived(!!betweenRacePack && !!betweenRaceSlide);
</script>

<section class="race-panel card track-panel" aria-label="Track map">
	<div
		id="mapSurface"
		class="map-surface"
		style:--portrait-dock={portraitDock + '%'}
		style:--landscape-dock={landscapeDock + '%'}
	>
		<div class="map-chrome">
			<button
				id="undoUnrecoverable"
				class="btn preset-tonal-surface map-chrome-undo"
				type="button"
				hidden={dismissedCount === 0}
				onclick={onUndo}>Undo dismissal</button
			>
			<div class="map-chrome-end">
				<button
					id="mapTrueFullscreen"
					class="btn-icon preset-tonal-surface rounded-base"
					type="button"
					aria-pressed="false"
					aria-label="True fullscreen"
					title="True fullscreen"><ControlIcon name="trueFullscreen" /></button
				>
				<button
					id="mapExit"
					class="btn-icon preset-tonal-surface rounded-base"
					type="button"
					aria-label="Exit fullscreen"
					title="Exit fullscreen"><ControlIcon name="close" /></button
				>
			</div>
		</div>
		<svg id="map" viewBox="0 0 900 560" role="img" aria-label="Live vehicle map"
			><defs
				><pattern id="grid" width="32" height="32" patternUnits="userSpaceOnUse"
					><path d="M32 0H0V32" fill="none" stroke="#151d1e" stroke-width=".5" /></pattern
				></defs
			><rect width="100%" height="100%" fill="url(#grid)" /><!-- paint order: road → trails → features → cars -->
			<g id="trackLearnLayer"></g><g id="pathLayer"></g><g id="trackFeatureLayer"></g><g
				id="carLayer"
			></g></svg
		>
		<div class="map-view-strip" role="toolbar" aria-label="Map view">
			<div class="map-view-modes" role="group" aria-label="Orientation and elevation">
				<button
					type="button"
					class="btn-icon preset-tonal-surface rounded-base"
					aria-pressed={driverUpMap}
					aria-label={driverUpMap ? 'Driver up' : 'North up'}
					title={driverUpMap ? 'Driver up — switch to North up' : 'North up — switch to Driver up'}
					onclick={() => {
						driverUpMap = !driverUpMap;
						onSetDriverUp(driverUpMap);
					}}><ControlIcon name={driverUpMap ? 'driverUp' : 'northUp'} /></button
				>
				<button
					type="button"
					class="btn-icon preset-tonal-surface rounded-base"
					aria-pressed={elevatedMap}
					aria-label={elevatedMap ? '3D elevation view' : '2D map view'}
					title={elevatedMap ? '3D — switch to 2D' : '2D — switch to 3D'}
					onclick={() => {
						elevatedMap = !elevatedMap;
						onSetElevated(elevatedMap);
					}}><ControlIcon name={elevatedMap ? 'view3d' : 'view2d'} /></button
				>
			</div>
			<div class="map-zoom-seg rounded-base" role="group" aria-label="Zoom">
				<button
					id="zoomOut"
					class="btn-icon preset-tonal-surface"
					type="button"
					aria-label="Zoom out"
					title="Zoom out"><ControlIcon name="minus" /></button
				>
				<button
					id="zoomFit"
					class="btn-icon preset-tonal-surface"
					type="button"
					aria-label="Fit track"
					title="Fit track"><ControlIcon name="fit" /></button
				>
				<button
					id="zoomIn"
					class="btn-icon preset-tonal-surface"
					type="button"
					aria-label="Zoom in"
					title="Zoom in"><ControlIcon name="plus" /></button
				>
			</div>
		</div>
		<button
			type="button"
			class="btn-icon preset-tonal-surface rounded-base map-compose"
			aria-pressed={drawTrackOutline}
			aria-label={drawTrackOutline ? 'Hide track outline' : 'Draw track outline'}
			title={drawTrackOutline ? 'Track outline on — click to hide' : 'Draw track outline'}
			onclick={() => onToggleDrawTrack(!drawTrackOutline)}><ControlIcon name="pen" /></button
		>
		{#if !raceView}
			<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions (A movable ARIA window splitter must be focusable.) -->
			<div
				class="dock-resizer"
				role="separator"
				tabindex="0"
				aria-label="Resize recovery alerts"
				title="Drag to resize recovery alerts"
				aria-controls="fullscreenAlerts"
				aria-orientation={landscape ? 'vertical' : 'horizontal'}
				aria-valuemin="18"
				aria-valuemax="55"
				aria-valuenow={dockSize}
				aria-valuetext={dockSize + '% alert space'}
				onpointerdown={onDockPointerDown}
				onpointermove={onDockPointerMove}
				onlostpointercapture={onDockLostCapture}
				onkeydown={onDockKeyDown}
			>
				<span aria-hidden="true"></span>
			</div>
			<aside id="fullscreenAlerts" class="recovery-toasts" aria-label="Active recovery alerts">
				{#each incidents as car (car.incidentId || car.slot)}
					<Incident
						{car}
						{speedUnit}
						select={() => onFocusIncident(car.slot)}
						dismiss={() => onDismiss(car.incidentId)}
					/>
				{/each}
			</aside>
		{/if}
		{#if emptyCars && !slideshowActive}<div class="empty" role="status">
				<h3>{mapStatus[0]}</h3>
				<p>{mapStatus[1]}</p>
			</div>{/if}
		{#if slideshowActive && betweenRacePack && betweenRaceSlide}
			<BetweenRaceSlideshow
				slide={betweenRaceSlide}
				pack={betweenRacePack}
				assets={betweenRaceAssets}
				replaySeconds={betweenRaceReplaySeconds}
				{carPreview}
			/>
		{/if}
	</div>
</section>
