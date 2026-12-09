<script lang="ts">
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import Incident from '../Incident.svelte';
	import type { RecoveryCar, SpeedUnit } from '../telemetry';

	let {
		raceView,
		portraitDock,
		landscapeDock,
		landscape,
		dockSize,
		driverUpMap = $bindable(),
		elevatedMap = $bindable(),
		dismissedCount,
		incidents,
		speedUnit,
		mapStatus,
		emptyCars,
		onUndo,
		onSetDriverUp,
		onSetElevated,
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
		dismissedCount: number;
		incidents: RecoveryCar[];
		speedUnit: SpeedUnit;
		mapStatus: string[];
		emptyCars: boolean;
		onUndo: () => void;
		onSetDriverUp: (value: boolean) => void;
		onSetElevated: (value: boolean) => void;
		onFocusIncident: (slot: number) => void;
		onDismiss: (id?: string) => void;
		onDockPointerDown: (event: PointerEvent & { currentTarget: HTMLDivElement }) => void;
		onDockPointerMove: (event: PointerEvent) => void;
		onDockLostCapture: () => void;
		onDockKeyDown: (event: KeyboardEvent) => void;
	} = $props();
</script>

<section class="race-panel card track-panel">
	<div class="race-panel-heading">
		<div><h2 class="panel-title">Track map</h2></div>
		<div class="map-buttons flex items-center gap-2">
			<button
				id="mapFull"
				type="button"
				class="btn-icon preset-tonal-surface"
				aria-label="Fullscreen"
				title="Fullscreen"><ControlIcon name="expand" /></button
			>
		</div>
	</div>
	<div
		id="mapSurface"
		class="map-surface"
		style:--portrait-dock={portraitDock + '%'}
		style:--landscape-dock={landscapeDock + '%'}
	>
		<div class="fullscreen-toolbar">
			<button
				id="undoUnrecoverable"
				class="btn preset-tonal-surface"
				type="button"
				hidden={dismissedCount === 0}
				onclick={onUndo}>Undo dismissal</button
			>
			<div class="fullscreen-zoom" role="group" aria-label="Map controls">
				<button
					type="button"
					class="btn preset-tonal-surface"
					aria-pressed={driverUpMap}
					title="Switch map orientation"
					onclick={() => {
						driverUpMap = !driverUpMap;
						onSetDriverUp(driverUpMap);
					}}>{driverUpMap ? 'Driver up' : 'North up'}</button
				>
				<button
					type="button"
					class="btn preset-tonal-surface"
					aria-pressed={elevatedMap}
					aria-label="3D elevation view"
					title="Toggle elevation view"
					onclick={() => {
						elevatedMap = !elevatedMap;
						onSetElevated(elevatedMap);
					}}>{elevatedMap ? '3D' : '2D'}</button
				>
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
			<button
				id="mapTrueFullscreen"
				class="btn preset-tonal-surface"
				type="button"
				aria-pressed="false">True fullscreen</button
			>
			<button
				id="mapExit"
				class="btn-icon preset-tonal-surface"
				type="button"
				aria-label="Exit fullscreen"
				title="Exit fullscreen"><ControlIcon name="close" /></button
			>
		</div>
		<svg id="map" viewBox="0 0 900 560" role="img" aria-label="Live vehicle map"
			><defs
				><pattern id="grid" width="32" height="32" patternUnits="userSpaceOnUse"
					><path d="M32 0H0V32" fill="none" stroke="#151d1e" stroke-width=".5" /></pattern
				></defs
			><rect width="100%" height="100%" fill="url(#grid)" /><g id="pathLayer"></g><g
				id="trackFeatureLayer"
			></g><g id="carLayer"></g></svg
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
		{#if emptyCars}<div class="empty" role="status">
				<h3>{mapStatus[0]}</h3>
				<p>{mapStatus[1]}</p>
			</div>{/if}
	</div>
</section>
