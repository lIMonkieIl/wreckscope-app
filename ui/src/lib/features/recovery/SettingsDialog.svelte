<script lang="ts">
	import { Accordion, Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import ThemePicker from '#lib/features/appearance/ThemePicker.svelte';
	import NumberSetting from '#lib/features/settings/NumberSetting.svelte';
	import ResponsivePicker from '#lib/components/ResponsivePicker.svelte';
	import SettingSwitch from '#lib/features/settings/SettingSwitch.svelte';
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import SettingMaturityBadge from '#lib/components/SettingMaturityBadge.svelte';
	import ThemedColorPicker from '#lib/components/ThemedColorPicker.svelte';
	import FieldHelp from '#lib/components/FieldHelp.svelte';
	import MarkerOptionsPopover from './MarkerOptionsPopover.svelte';
	import SettingsSectionHeader from '#lib/features/settings/SettingsSectionHeader.svelte';
	import {
		countSettingsTryFeatures,
		settingsTryFeatures,
	} from '#lib/features/settings/settingsTryFeatures';
	import MarkersCompositePreview from './MarkersCompositePreview.svelte';
	import {
		overlayBackdropMotion,
		overlayDrawerMotion,
	} from '#lib/components/overlayMotion';
	import UpdateHeaderControls, {
		type UpdateHeaderPhase,
	} from './updates/UpdateHeaderControls.svelte';
	import type {
		DashboardView,
		DetectionSettings,
		DisplayMode,
		TelemetrySnapshot,
	} from './telemetry';

	const HEX =
		/^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$/;

	function colourOr(value: string | undefined, fallback: string) {
		const v = (value || '').trim();
		return HEX.test(v) ? v : fallback;
	}

	function colourKey(hex: string) {
		const h = hex.toLowerCase();
		return h.length === 9 && h.endsWith('ff') ? h.slice(0, 7) : h;
	}
	function colourDirty(value: string | undefined, fallback: string) {
		return colourKey(colourOr(value, fallback)) !== colourKey(fallback);
	}

	let {
		open,
		onOpenChange,
		title,
		desktopBridge,
		firstRunSetup,
		settingsSecondary,
		configHighlighted,
		configBusy,
		configPath,
		configPathTone,
		configPathSelected,
		configLooksReady,
		configShowConfigure,
		configShowFind,
		configHasBackup,
		configNotice,
		configNeedsAttention,
		liveSettings,
		defaults,
		snapshotMode,
		demoPending,
		appearanceChanged,
		dashboardChanged,
		detectionChanged,
		notice,
		settingsUpdatePhase,
		settingsVersionLabel,
		updateLatest,
		updateErrorTitle,
		onCheckUpdates,
		onDownloadUpdate,
		onBrowseConfig,
		onFindConfig,
		onConfigureTelemetry,
		onRestoreBackup,
		onPatchSettings,
		onResetAppearance,
		onResetDashboard,
		onResetDetection,
		onToggleDemo,
		onOpenDataDir,
		dataDirBytes = 0,
		configSectionEl = $bindable(),
	}: {
		open: boolean;
		onOpenChange: (open: boolean) => void;
		title: string;
		desktopBridge: boolean;
		firstRunSetup: boolean;
		settingsSecondary: boolean;
		configHighlighted: boolean;
		configBusy: boolean;
		configPath: string;
		configPathTone: 'ok' | 'bad' | 'none';
		configPathSelected: boolean;
		configLooksReady: boolean;
		configShowConfigure: boolean;
		configShowFind: boolean;
		configHasBackup: boolean;
		configNotice: string;
		configNeedsAttention: boolean;
		liveSettings: DetectionSettings;
		defaults: DetectionSettings;
		snapshotMode: TelemetrySnapshot['mode'];
		demoPending: boolean;
		appearanceChanged: boolean;
		dashboardChanged: boolean;
		detectionChanged: boolean;
		notice: string;
		settingsUpdatePhase: UpdateHeaderPhase;
		settingsVersionLabel: string;
		updateLatest: string;
		updateErrorTitle: string;
		onCheckUpdates: () => void;
		onDownloadUpdate: () => void;
		onBrowseConfig: () => void;
		onFindConfig: () => void;
		onConfigureTelemetry: () => void;
		onRestoreBackup: () => void;
		onPatchSettings: (patch: Partial<DetectionSettings>) => void;
		onResetAppearance: () => void;
		onResetDashboard: () => void;
		onResetDetection: () => void;
		onToggleDemo: (enabled: boolean) => void;
		/** Open %AppData%\WreckScope\ in the OS file manager. */
		onOpenDataDir: () => void;
		/** Full %AppData%\WreckScope\ on-disk size (settings, caches, db, …). */
		dataDirBytes?: number;
		configSectionEl?: HTMLElement | undefined;
	} = $props();

	let offset = $state(0);
	let drag: { id: number; y: number } | undefined;
	let suppressClick = false;

	/** New / WIP / Beta from settingsTryFeatures (never Dev). */
	const tryFeatureCount = $derived(
		countSettingsTryFeatures({ desktopBridge }),
	);

	function formatDataDirBytes(n: number): string {
		if (!Number.isFinite(n) || n <= 0) return '0 B';
		if (n < 1024) return `${Math.round(n)} B`;
		if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
		return `${(n / (1024 * 1024)).toFixed(2)} MB`;
	}

	function normalizeView(value?: string): DashboardView {
		return value === 'race' ? 'race' : 'recovery';
	}

	function beginDrag(event: PointerEvent & { currentTarget: HTMLButtonElement }) {
		if (event.button !== 0) return;
		suppressClick = false;
		drag = { id: event.pointerId, y: event.clientY };
		event.currentTarget.setPointerCapture(event.pointerId);
	}
	function moveDrag(event: PointerEvent) {
		if (drag?.id !== event.pointerId) return;
		offset = Math.max(0, event.clientY - drag.y);
		if (Math.abs(event.clientY - drag.y) > 8) suppressClick = true;
	}
	function resetDrag() {
		drag = undefined;
		offset = 0;
	}
	function finishDrag(event: PointerEvent, close: () => void) {
		if (drag?.id !== event.pointerId) return;
		const dismiss = event.clientY - drag.y >= 64;
		resetDrag();
		if (dismiss) {
			suppressClick = true;
			close();
		}
	}
</script>

<Dialog
	preventScroll
	closeOnInteractOutside
	{open}
	onOpenChange={({ open: next }) => onOpenChange(next)}
>
	<Dialog.Trigger
		class="btn-icon preset-ghost relative"
		aria-label={tryFeatureCount > 0
			? `Settings, ${tryFeatureCount} new, WIP, or beta features`
			: 'Settings'}
		title={tryFeatureCount > 0
			? `Settings · ${tryFeatureCount} new / WIP / beta`
			: 'Settings'}
	>
		<ControlIcon name="settings" />
		{#if tryFeatureCount > 0}
			<span
				class="settings-try-count absolute top-0.5 right-0.5 grid min-w-3.5 place-items-center rounded-full px-0.5 text-[0.55rem] font-extrabold leading-none tabular-nums"
				aria-hidden="true">{tryFeatureCount}</span
			>
		{/if}
	</Dialog.Trigger>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-[100] bg-surface-950/60 {overlayBackdropMotion}" />
		<!-- Phone: bottom sheet. sm+: right drawer (same dock as medic roster). -->
		<Dialog.Positioner
			class="fixed inset-0 z-[100] flex items-end justify-center sm:items-stretch sm:justify-end"
		>
			<Dialog.Content
				style={`--sheet-offset: ${offset}px`}
				class="settings-dialog settings-drawer-panel responsive-dialog flex max-h-[85dvh] w-full max-w-full flex-col overflow-hidden rounded-t-(--radius-container) border border-surface-300-700 bg-surface-50-950 shadow-xl sm:h-screen sm:max-h-none sm:w-[min(28rem,100vw)] lg:w-[min(36rem,100vw)] sm:rounded-none sm:border-y-0 sm:border-r-0 {overlayDrawerMotion}"
			>
				<Dialog.Context>
					{#snippet children(dialog)}
						<button
							type="button"
							class="sheet-grab sm:hidden"
							aria-label={'Dismiss ' + title.toLowerCase()}
							onpointerdown={beginDrag}
							onpointermove={moveDrag}
							onpointerup={(event) => finishDrag(event, () => dialog().setOpen(false))}
							onpointercancel={resetDrag}
							onlostpointercapture={resetDrag}
							onclick={() => {
								if (!suppressClick) dialog().setOpen(false);
								suppressClick = false;
							}}
						>
							<span aria-hidden="true"></span>
						</button>
					{/snippet}
				</Dialog.Context>
				<header
					class="sticky top-0 z-10 flex shrink-0 items-center justify-between gap-3 border-b border-surface-300-700 bg-surface-50-950 px-5 pt-[max(0.25rem,env(safe-area-inset-top))] pb-3 sm:pt-4"
				>
					<Dialog.Title class="h4 min-w-0 truncate">{title}</Dialog.Title>
					<div class="flex min-w-0 shrink-0 items-center gap-2">
						{#if desktopBridge}
							<UpdateHeaderControls
								phase={settingsUpdatePhase}
								versionLabel={settingsVersionLabel}
								latest={updateLatest}
								errorTitle={updateErrorTitle}
								onCheck={onCheckUpdates}
								onDownload={onDownloadUpdate}
							/>
						{:else}
							<p
								class="truncate text-xs text-surface-700-300"
								title={settingsVersionLabel}
							>
								{settingsVersionLabel}
							</p>
						{/if}
						<Dialog.CloseTrigger
							class="btn-icon preset-ghost hidden sm:inline-flex"
							aria-label={'Close ' + title.toLowerCase()}
						>
							<ControlIcon name="close" />
						</Dialog.CloseTrigger>
					</div>
				</header>
				<div
					class="min-h-0 flex-1 overflow-x-hidden overflow-y-auto overscroll-contain px-5 py-4"
				>
					<div class="@container min-w-0 w-full">
						{#if firstRunSetup}
							<p class="mb-5 text-sm text-surface-700-300">
								Connect Wreckfest 2 telemetry so the live feed can start. Find or choose the
								game’s
								<code class="font-mono text-xs">config.json</code>, then Configure if needed.
							</p>
						{/if}
						<div class="min-w-0 space-y-6">
								{#if desktopBridge}
									<section
										bind:this={configSectionEl}
										class="config-section min-w-0 space-y-3 {configBusy
											? 'opacity-60'
											: ''} {configHighlighted
											? 'rounded-container p-3 shadow-[0_0_0_2px_var(--color-error-500)]'
											: ''}"
									>
										<SettingsSectionHeader>
											<span class="text-sm font-semibold leading-none"
												>{firstRunSetup ? 'Connect telemetry' : 'Config'}</span
											>
										</SettingsSectionHeader>
										<div class="min-w-0" inert={configBusy || undefined}>
											<span class="mb-1 flex items-center gap-1.5 text-sm font-semibold">
												{firstRunSetup
													? 'Wreckfest 2 telemetry config.json'
													: 'Telemetry config file'}
												{#if configPathSelected}
													<span
														class="inline-flex size-5 items-center justify-center {configLooksReady
															? 'text-success-700-300'
															: 'text-error-700-300'}"
														title={configLooksReady
															? 'Configured correctly'
															: 'Not configured correctly'}
														aria-label={configLooksReady
															? 'Configured correctly'
															: 'Not configured correctly'}
													>
														<ControlIcon name={configLooksReady ? 'check' : 'close'} />
													</span>
												{/if}
											</span>
											<div class="flex min-w-0 flex-wrap items-center gap-2">
												<input
													class="input config-path-input min-h-10 min-w-0 flex-1 cursor-pointer font-mono text-xs {configPathTone ===
													'ok'
														? 'border-success-500! shadow-[0_0_0_1px_var(--color-success-500)]'
														: configPathTone === 'bad' ||
															  (configNeedsAttention && !configPathSelected)
															? 'border-error-500! shadow-[0_0_0_1px_var(--color-error-500)]'
															: ''}"
													type="text"
													readonly
													spellcheck="false"
													value={configPath}
													placeholder="Path to game config.json"
													disabled={configBusy}
													aria-invalid={configPathTone === 'bad' ||
													(configNeedsAttention && !configPathSelected)
														? 'true'
														: undefined}
													aria-label="Telemetry config file, click to choose"
													title="Click to choose config file"
													onclick={() => onBrowseConfig()}
													onkeydown={(event) => {
														if (event.key === 'Enter' || event.key === ' ') {
															event.preventDefault();
															onBrowseConfig();
														}
													}}
												/>
												{#if configShowConfigure}
													<button
														type="button"
														class="btn preset-filled-primary-500 config-action-attention min-h-10 shrink-0 shadow-[0_0_0_2px_var(--color-primary-500)]"
														disabled={configBusy}
														onclick={onConfigureTelemetry}
													>
														{configBusy ? 'Working…' : 'Configure'}
													</button>
												{/if}
												{#if configShowFind}
													<button
														type="button"
														class="btn-icon preset-filled-primary-500 config-action-attention shrink-0 shadow-[0_0_0_2px_var(--color-primary-500)]"
														disabled={configBusy}
														aria-label="Find Wreckfest 2 telemetry config"
														title="Find Wreckfest 2 telemetry config"
														onclick={() => onFindConfig()}
													>
														<ControlIcon name="find" />
													</button>
												{/if}
												{#if configHasBackup}
													<button
														type="button"
														class="btn-icon preset-tonal-error shrink-0"
														disabled={configBusy}
														aria-label="Restore config_backup.wreckscope.json"
														title="Restore config_backup.wreckscope.json"
														onclick={onRestoreBackup}
													>
														<ControlIcon name="reset" />
													</button>
												{/if}
											</div>
										</div>
										{#if configNotice}
											<p role="status" class="text-sm text-surface-700-300">
												{configNotice}
											</p>
										{/if}
									</section>
								{/if}
								<Accordion
									multiple
									collapsible
									defaultValue={["appearance", "general", "map", "markers"]}
									class="settings-accordion min-w-0 space-y-6"
								>
								<Accordion.Item
									value="appearance"
									class="settings-accordion-item min-w-0 {settingsSecondary ? 'opacity-55' : ''}"
								>
									<SettingsSectionHeader>
										<Accordion.ItemTrigger
											class="settings-section-hit absolute inset-0 z-0"
											aria-label="Expand or collapse Appearance"
										></Accordion.ItemTrigger>
										<span class="relative z-10 pointer-events-none text-sm font-semibold leading-none">Appearance</span>
										{#if appearanceChanged}
											<button
												type="button"
												class="btn-icon preset-ghost relative z-10 size-7 shrink-0"
												aria-label="Restore default appearance"
												title="Restore defaults"
												onclick={(e) => {
													e.preventDefault();
													e.stopPropagation();
													onResetAppearance();
												}}
											>
												<ControlIcon name="reset" />
											</button>
										{/if}
										<Accordion.ItemIndicator
											class="settings-section-chevron relative z-10 ms-auto inline-flex size-7 shrink-0 items-center justify-center pointer-events-none data-[state=open]:[&>svg]:rotate-180"
											aria-hidden="true"
										>
											<svg
												class="size-4 shrink-0 transition"
												viewBox="0 0 24 24"
												fill="none"
												stroke="currentColor"
												stroke-width="2"
											>
												<path d="m6 9 6 6 6-6" />
											</svg>
										</Accordion.ItemIndicator>
									</SettingsSectionHeader>
									<Accordion.ItemContent class="space-y-3 pt-3">
										<ThemePicker
											theme={liveSettings.theme || defaults.theme}
											mode={(liveSettings.mode || defaults.mode) as DisplayMode}
											onTheme={(value) => onPatchSettings({ theme: value })}
											onMode={(value) => onPatchSettings({ mode: value })}
										/>
									</Accordion.ItemContent>
								</Accordion.Item>
								<Accordion.Item
									value="general"
									class="settings-accordion-item min-w-0 {settingsSecondary ? 'opacity-55' : ''}"
								>
									<SettingsSectionHeader>
										<Accordion.ItemTrigger
											class="settings-section-hit absolute inset-0 z-0"
											aria-label="Expand or collapse General"
										></Accordion.ItemTrigger>
										<span class="relative z-10 pointer-events-none text-sm font-semibold leading-none">General</span>
										{#if dashboardChanged}
											<button
												type="button"
												class="btn-icon preset-ghost relative z-10 size-7 shrink-0"
												aria-label="Restore default display settings"
												title="Restore display defaults (map, markers, colours)"
												onclick={(e) => {
													e.preventDefault();
													e.stopPropagation();
													onResetDashboard();
												}}
											>
												<ControlIcon name="reset" />
											</button>
										{/if}
										<Accordion.ItemIndicator
											class="settings-section-chevron relative z-10 ms-auto inline-flex size-7 shrink-0 items-center justify-center pointer-events-none data-[state=open]:[&>svg]:rotate-180"
											aria-hidden="true"
										>
											<svg
												class="size-4 shrink-0 transition"
												viewBox="0 0 24 24"
												fill="none"
												stroke="currentColor"
												stroke-width="2"
											>
												<path d="m6 9 6 6 6-6" />
											</svg>
										</Accordion.ItemIndicator>
									</SettingsSectionHeader>
									<Accordion.ItemContent class="space-y-3 pt-3">
										<div class="grid gap-3 @md:grid-cols-2">
											<ResponsivePicker
												label="View"
												bind:value={
													() => normalizeView(liveSettings.view),
													(v: DashboardView) => onPatchSettings({ view: v })
												}
												options={[
													{ value: 'race', label: 'Race view' },
													{ value: 'recovery', label: 'Recovery control' },
												]}
											/>
											<ResponsivePicker
												label="Display speed in"
												bind:value={
													() => liveSettings.speedUnit,
													(v: DetectionSettings['speedUnit']) =>
														onPatchSettings({ speedUnit: v })
												}
												options={[
													{
														value: 'km/h',
														label: 'Kilometres per hour',
														shortLabel: 'km/h',
													},
													{ value: 'mph', label: 'Miles per hour', shortLabel: 'mph' },
												]}
											/>
										</div>
										<div class="space-y-1">
											{#if desktopBridge}
												<SettingSwitch
													label="Hide to tray with Device view"
													maturity={settingsTryFeatures.hideToTray}
													description="Minimise and close keep Device view running in the system tray."
													checked={!!liveSettings.hideToTray}
													onChange={(v) => onPatchSettings({ hideToTray: v })}
													showReset={!!liveSettings.hideToTray}
													onReset={() => onPatchSettings({ hideToTray: false })}
												/>
											{/if}
											{#if import.meta.env.DEV}
												<SettingSwitch
													label="Demo mode"
													maturity="dev"
													description="Simulated cars. Live feed pauses while demo is on."
													checked={snapshotMode === 'demo'}
													onChange={onToggleDemo}
													disabled={demoPending}
												/>
											{/if}
										</div>
										<div
											class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-surface-700-300"
											title="%AppData%\WreckScope\ (settings, caches, wreckscope.db, …)"
										>
											<p>
												WreckScope data
												<span class="font-mono">{formatDataDirBytes(dataDirBytes)}</span>
												on disk
											</p>
											{#if desktopBridge}
												<button
													type="button"
													class="btn preset-outlined-surface-500 text-xs"
													onclick={() => onOpenDataDir()}
												>
													Open data folder
												</button>
											{/if}
										</div>
									</Accordion.ItemContent>
								</Accordion.Item>
								<Accordion.Item
									value="map"
									class="settings-accordion-item min-w-0 {settingsSecondary ? 'opacity-55' : ''}"
								>
									<SettingsSectionHeader>
										<Accordion.ItemTrigger
											class="settings-section-hit absolute inset-0 z-0"
											aria-label="Expand or collapse Map"
										></Accordion.ItemTrigger>
										<span
											class="relative z-10 inline-flex items-center gap-1.5 text-sm font-semibold leading-none"
										>
											<span class="pointer-events-none">Map</span>
											<span class="relative z-10 pointer-events-auto">
												<SettingMaturityBadge
													maturity={settingsTryFeatures.drawTrack}
													variant="tag"
												/>
											</span>
										</span>
										<Accordion.ItemIndicator
											class="settings-section-chevron relative z-10 ms-auto inline-flex size-7 shrink-0 items-center justify-center pointer-events-none data-[state=open]:[&>svg]:rotate-180"
											aria-hidden="true"
										>
											<svg
												class="size-4 shrink-0 transition"
												viewBox="0 0 24 24"
												fill="none"
												stroke="currentColor"
												stroke-width="2"
											>
												<path d="m6 9 6 6 6-6" />
											</svg>
										</Accordion.ItemIndicator>
									</SettingsSectionHeader>
									<Accordion.ItemContent class="space-y-3 pt-3">
										<div class="space-y-1">
											<SettingSwitch
												label="Draw track"
												maturity={settingsTryFeatures.drawTrack}
												description="Show the learned asphalt on the map. Off clears it."
												checked={!!liveSettings.drawTrackOutline}
												onChange={(v) =>
													onPatchSettings(
														v
															? { drawTrackOutline: true }
															: {
																	drawTrackOutline: false,
																	hideLearningOutline: false,
																},
													)}
												showReset={!!liveSettings.drawTrackOutline}
												onReset={() =>
													onPatchSettings({
														drawTrackOutline: false,
														hideLearningOutline: false,
													})}
											/>
											{#if liveSettings.drawTrackOutline}
												<div class="settings-nest" role="group" aria-label="Draw track options">
													<SettingSwitch
														nested
														label="Show learning outline"
														maturity={settingsTryFeatures.drawTrack}
														description="Edge stroke and learn HUD on top of the asphalt fill."
														checked={!liveSettings.hideLearningOutline}
														onChange={(v) =>
															onPatchSettings({ hideLearningOutline: !v })}
														showReset={!!liveSettings.hideLearningOutline}
														onReset={() =>
															onPatchSettings({ hideLearningOutline: false })}
													/>
													<div
														class="flex min-h-9 min-w-0 items-center gap-2 rounded-base px-1.5 py-0.5 transition-colors hover:bg-surface-300-700/60"
													>
														<div class="flex min-w-0 flex-1 items-center gap-1">
															<span
																class="truncate text-xs leading-none font-medium text-surface-700-200"
																>Track colour</span
															>
															{#if colourDirty(
																liveSettings.trackColour,
																defaults.trackColour || '#9aa8b0e0',
															)}
																<button
																	type="button"
																	class="btn-icon preset-ghost size-5 shrink-0"
																	aria-label="Reset track colour"
																	title="Reset track colour"
																	onclick={() =>
																		onPatchSettings({
																			trackColour: defaults.trackColour,
																		})}
																>
																	<ControlIcon name="reset" />
																</button>
															{/if}
															<SettingMaturityBadge
																maturity={settingsTryFeatures.trackColour}
																variant="dot"
															/>
														</div>
														<ThemedColorPicker
															label="Track colour"
															bind:value={
																() => colourOr(liveSettings.trackColour, '#9aa8b0e0'),
																(hex: string) => onPatchSettings({ trackColour: hex })
															}
														/>
													</div>
												</div>
											{/if}
											<SettingSwitch
												label="Show trails"
												maturity={settingsTryFeatures.showTrails}
												description="Car trail polylines on the map."
												checked={!liveSettings.hideTrails}
												onChange={(v) => onPatchSettings({ hideTrails: !v })}
												showReset={!!liveSettings.hideTrails}
												onReset={() => onPatchSettings({ hideTrails: false })}
											/>
											<SettingSwitch
												label="Show wrecked cars"
												maturity={settingsTryFeatures.showWreckedCars}
												description="DNF, eliminated, wrecked, and health-0 cars on the map."
												checked={!liveSettings.hideWreckedCars}
												onChange={(v) => onPatchSettings({ hideWreckedCars: !v })}
												showReset={!!liveSettings.hideWreckedCars}
												onReset={() => onPatchSettings({ hideWreckedCars: false })}
											/>
											<SettingSwitch
												label="Show finished racers"
												maturity={settingsTryFeatures.showFinishedRacers}
												description="Cars that finished the race stay on the map."
												checked={!liveSettings.hideFinishedRacers}
												onChange={(v) => onPatchSettings({ hideFinishedRacers: !v })}
												showReset={!!liveSettings.hideFinishedRacers}
												onReset={() => onPatchSettings({ hideFinishedRacers: false })}
											/>
											{#if !liveSettings.hideTrails}
												<div class="settings-nest" role="group" aria-label="Trail options">
													<div class="settings-pair">
														<NumberSetting
															nested
															label="Opacity"
															maturity={settingsTryFeatures.showTrails}
															unit="%"
															min={5}
															max={100}
															bind:value={
																() =>
																	liveSettings.trailOpacityPct ??
																	defaults.trailOpacityPct ??
																	70,
																(v: number) => onPatchSettings({ trailOpacityPct: v })
															}
															help="How strong car trails paint."
															showReset={
																(liveSettings.trailOpacityPct ??
																	defaults.trailOpacityPct ??
																	70) !== (defaults.trailOpacityPct ?? 70)
															}
															onReset={() =>
																onPatchSettings({
																	trailOpacityPct: defaults.trailOpacityPct ?? 70,
																})}
														/>
														<NumberSetting
															nested
															label="Length"
															maturity={settingsTryFeatures.showTrails}
															unit="m"
															min={200}
															max={4000}
															step={10}
															bind:value={
																() =>
																	liveSettings.trailLengthM ??
																	defaults.trailLengthM ??
																	500,
																(v: number) => onPatchSettings({ trailLengthM: v })
															}
															help="Trail length behind each car (metres)."
															showReset={
																(liveSettings.trailLengthM ??
																	defaults.trailLengthM ??
																	500) !== (defaults.trailLengthM ?? 500)
															}
															onReset={() =>
																onPatchSettings({
																	trailLengthM: defaults.trailLengthM ?? 500,
																})}
														/>
													</div>
												</div>
											{/if}
										</div>
									</Accordion.ItemContent>
								</Accordion.Item>
								<Accordion.Item
									value="markers"
									class="settings-accordion-item min-w-0 {settingsSecondary ? 'opacity-55' : ''}"
								>
									<SettingsSectionHeader>
										<Accordion.ItemTrigger
											class="settings-section-hit absolute inset-0 z-0"
											aria-label="Expand or collapse Markers"
										></Accordion.ItemTrigger>
										<span
											class="relative z-10 inline-flex items-center gap-1.5 text-sm font-semibold leading-none"
										>
											<span class="pointer-events-none">Markers</span>
											<span class="relative z-10 pointer-events-auto">
												<SettingMaturityBadge
													maturity={settingsTryFeatures.markers}
													variant="tag"
												/>
											</span>
										</span>
										<Accordion.ItemIndicator
											class="settings-section-chevron relative z-10 ms-auto inline-flex size-7 shrink-0 items-center justify-center pointer-events-none data-[state=open]:[&>svg]:rotate-180"
											aria-hidden="true"
										>
											<svg
												class="size-4 shrink-0 transition"
												viewBox="0 0 24 24"
												fill="none"
												stroke="currentColor"
												stroke-width="2"
											>
												<path d="m6 9 6 6 6-6" />
											</svg>
										</Accordion.ItemIndicator>
									</SettingsSectionHeader>
									<Accordion.ItemContent class="space-y-1.5 pt-2">
										<div class="grid grid-cols-2 gap-1.5">
											<MarkerOptionsPopover
												kind="racer"
												{liveSettings}
												{defaults}
												{onPatchSettings}
												settingsOpen={open}
											/>
											<MarkerOptionsPopover
												kind="medic"
												{liveSettings}
												{defaults}
												{onPatchSettings}
												settingsOpen={open}
											/>
										</div>
										<MarkersCompositePreview {liveSettings} {defaults} />
									</Accordion.ItemContent>
								</Accordion.Item>
								<Accordion.Item
									value="colours"
									class="settings-accordion-item min-w-0 {settingsSecondary ? 'opacity-55' : ''}"
								>
									<SettingsSectionHeader>
										<Accordion.ItemTrigger
											class="settings-section-hit absolute inset-0 z-0"
											aria-label="Expand or collapse Colours"
										></Accordion.ItemTrigger>
										<span
											class="relative z-10 inline-flex items-center gap-1.5 text-sm font-semibold leading-none"
										>
											<span class="pointer-events-none">Colours</span>
											<span class="relative z-10 pointer-events-auto">
												<SettingMaturityBadge
													maturity={settingsTryFeatures.colours}
													variant="tag"
												/>
											</span>
										</span>
										<Accordion.ItemIndicator
											class="settings-section-chevron relative z-10 ms-auto inline-flex size-7 shrink-0 items-center justify-center pointer-events-none data-[state=open]:[&>svg]:rotate-180"
											aria-hidden="true"
										>
											<svg
												class="size-4 shrink-0 transition"
												viewBox="0 0 24 24"
												fill="none"
												stroke="currentColor"
												stroke-width="2"
											>
												<path d="m6 9 6 6 6-6" />
											</svg>
										</Accordion.ItemIndicator>
									</SettingsSectionHeader>
									<Accordion.ItemContent class="space-y-3 pt-3">
										<div class="grid gap-2 @md:grid-cols-2">
											{#snippet colourRow(
												label: string,
												help: string,
												value: string | undefined,
												fallback: string,
												patchKey:
													| 'urgentColour'
													| 'warningColour'
													| 'sectorColour'
													| 'finishColour'
													| 'startColour',
											)}
												<div
													class="flex min-h-10 items-center gap-2 rounded-base px-1.5 py-1 transition-colors hover:bg-surface-300-700/60"
												>
													<div class="flex min-w-0 flex-1 items-center gap-1.5">
														<span class="truncate text-sm font-semibold">{label}</span>
														{#if colourDirty(value, fallback)}
															<button
																type="button"
																class="btn-icon preset-ghost size-6 shrink-0"
																aria-label="Reset {label}"
																title="Reset {label}"
																onclick={() =>
																	onPatchSettings({
																		[patchKey]: defaults[patchKey],
																	} as Partial<DetectionSettings>)}
															>
																<ControlIcon name="reset" />
															</button>
														{/if}
														<span data-setting-help class="relative z-10 inline-flex">
															<FieldHelp {label} text={help} />
														</span>
													</div>
													<ThemedColorPicker
														{label}
														bind:value={
															() => colourOr(value, fallback),
															(hex: string) =>
																onPatchSettings({
																	[patchKey]: hex,
																} as Partial<DetectionSettings>)
														}
													/>
												</div>
											{/snippet}
											{@render colourRow(
												'Urgent',
												'Alert cars on the map.',
												liveSettings.urgentColour,
												defaults.urgentColour || '#f85e63',
												'urgentColour',
											)}
											{@render colourRow(
												'Warning',
												'Caution cars on the map.',
												liveSettings.warningColour,
												defaults.warningColour || '#ffc66e',
												'warningColour',
											)}
											{@render colourRow(
												'Sector',
												'S1 / S2 ticks — colour and opacity.',
												liveSettings.sectorColour,
												defaults.sectorColour || '#9ca6adb3',
												'sectorColour',
											)}
											{@render colourRow(
												'Finish',
												'FINISH / START-FINISH ticks.',
												liveSettings.finishColour,
												defaults.finishColour || '#ff6268e6',
												'finishColour',
											)}
											{@render colourRow(
												'Start',
												'RACE START ticks.',
												liveSettings.startColour,
												defaults.startColour || '#5ec8ffe6',
												'startColour',
											)}
										</div>
									</Accordion.ItemContent>
								</Accordion.Item>
								<Accordion.Item
									value="alerts"
									class="settings-accordion-item min-w-0 {settingsSecondary ? 'opacity-55' : ''}"
								>
									<SettingsSectionHeader>
										<Accordion.ItemTrigger
											class="settings-section-hit absolute inset-0 z-0"
											aria-label="Expand or collapse Alerts"
										></Accordion.ItemTrigger>
										<span class="relative z-10 pointer-events-none text-sm font-semibold leading-none">Alerts</span>
										{#if detectionChanged}
											<button
												type="button"
												class="btn-icon preset-ghost relative z-10 size-7 shrink-0"
												aria-label="Restore default detection settings"
												title="Restore defaults"
												onclick={(e) => {
													e.preventDefault();
													e.stopPropagation();
													onResetDetection();
												}}
											>
												<ControlIcon name="reset" />
											</button>
										{/if}
										<Accordion.ItemIndicator
											class="settings-section-chevron relative z-10 ms-auto inline-flex size-7 shrink-0 items-center justify-center pointer-events-none data-[state=open]:[&>svg]:rotate-180"
											aria-hidden="true"
										>
											<svg
												class="size-4 shrink-0 transition"
												viewBox="0 0 24 24"
												fill="none"
												stroke="currentColor"
												stroke-width="2"
											>
												<path d="m6 9 6 6 6-6" />
											</svg>
										</Accordion.ItemIndicator>
									</SettingsSectionHeader>
									<Accordion.ItemContent class="space-y-3 pt-3">
										<div class="grid gap-3 @md:grid-cols-2">
											<NumberSetting
												label="Caution after"
												unit="sec"
												min={0.5}
												max={60}
												step={0.5}
												bind:value={
													() => liveSettings.cautionSeconds,
													(v: number) => onPatchSettings({ cautionSeconds: v })
												}
												help="Seconds before a possible stuck caution."
												showReset={liveSettings.cautionSeconds !== defaults.cautionSeconds}
												onReset={() =>
													onPatchSettings({
														cautionSeconds: defaults.cautionSeconds,
													})}
											/>
											<NumberSetting
												label="Recovery alert after"
												unit="sec"
												min={(liveSettings.cautionSeconds ?? 0.5) + 0.5}
												max={180}
												step={0.5}
												bind:value={
													() => liveSettings.alertSeconds,
													(v: number) => onPatchSettings({ alertSeconds: v })
												}
												invalid={liveSettings.alertSeconds <
													liveSettings.cautionSeconds + 0.5}
												help="At least 0.5s above caution."
												showReset={liveSettings.alertSeconds !== defaults.alertSeconds}
												onReset={() =>
													onPatchSettings({ alertSeconds: defaults.alertSeconds })}
											/>
											<NumberSetting
												label="Slow below"
												unit="km/h"
												min={0.5}
												max={20}
												step={0.5}
												bind:value={
													() => liveSettings.speedThreshold,
													(v: number) => onPatchSettings({ speedThreshold: v })
												}
												help="Below this counts as slow/stopped."
												showReset={liveSettings.speedThreshold !== defaults.speedThreshold}
												onReset={() =>
													onPatchSettings({
														speedThreshold: defaults.speedThreshold,
													})}
											/>
										</div>
										{#if liveSettings.alertSeconds < liveSettings.cautionSeconds + 0.5}
											<p role="alert" class="text-xs text-error-700-300">
												Recovery delay must be at least 0.5s above caution.
											</p>
										{/if}
										<div class="space-y-1">
											<SettingSwitch
												label="Mute alert sound"
												description="Mute on every connected dashboard."
												checked={!!liveSettings.muteAlertSound}
												onChange={(v) => onPatchSettings({ muteAlertSound: v })}
												showReset={!!liveSettings.muteAlertSound}
												onReset={() => onPatchSettings({ muteAlertSound: false })}
											/>
											<SettingSwitch
												label="Hide AI drivers"
												description="Hide bots from map, standings, and alerts."
												checked={!!liveSettings.hideBots}
												onChange={(v) => onPatchSettings({ hideBots: v })}
												showReset={!!liveSettings.hideBots}
												onReset={() => onPatchSettings({ hideBots: false })}
											/>
										</div>
									</Accordion.ItemContent>
								</Accordion.Item>
								<Accordion.Item
									value="between-race"
									class="settings-accordion-item min-w-0 {settingsSecondary ? 'opacity-55' : ''}"
								>
									<SettingsSectionHeader>
										<Accordion.ItemTrigger
											class="settings-section-hit absolute inset-0 z-0"
											aria-label="Expand or collapse Between races"
										></Accordion.ItemTrigger>
										<span class="relative z-10 pointer-events-none text-sm font-semibold leading-none"
											>Between races</span
										>
										<Accordion.ItemIndicator
											class="settings-section-chevron relative z-10 ms-auto inline-flex size-7 shrink-0 items-center justify-center pointer-events-none data-[state=open]:[&>svg]:rotate-180"
											aria-hidden="true"
										>
											<svg
												class="size-4 shrink-0 transition"
												viewBox="0 0 24 24"
												fill="none"
												stroke="currentColor"
												stroke-width="2"
											>
												<path d="m6 9 6 6 6-6" />
											</svg>
										</Accordion.ItemIndicator>
									</SettingsSectionHeader>
									<Accordion.ItemContent class="space-y-3 pt-3">
										<p class="text-xs text-surface-700-300">
											Loading-screen timings after a finish. Replay and Results play once, then
											screenshots / garage wall / art wall / game art cycle when files exist.
										</p>
										<div class="grid gap-3 @md:grid-cols-3">
											<NumberSetting
												label="Replay length"
												unit="sec"
												min={10}
												max={60}
												step={1}
												bind:value={
													() => liveSettings.betweenRaceReplaySeconds ?? 30,
													(v: number) => onPatchSettings({ betweenRaceReplaySeconds: v })
												}
												help="Last N seconds of race-time replay (10–60)."
												showReset={(liveSettings.betweenRaceReplaySeconds ?? 30) !==
													(defaults.betweenRaceReplaySeconds ?? 30)}
												onReset={() =>
													onPatchSettings({
														betweenRaceReplaySeconds: defaults.betweenRaceReplaySeconds ?? 30,
													})}
											/>
											<NumberSetting
												label="Results card"
												unit="sec"
												min={10}
												max={40}
												step={1}
												bind:value={
													() => liveSettings.betweenRaceResultsSeconds ?? 20,
													(v: number) => onPatchSettings({ betweenRaceResultsSeconds: v })
												}
												help="How long the Results card stays (10–40)."
												showReset={(liveSettings.betweenRaceResultsSeconds ?? 20) !==
													(defaults.betweenRaceResultsSeconds ?? 20)}
												onReset={() =>
													onPatchSettings({
														betweenRaceResultsSeconds: defaults.betweenRaceResultsSeconds ?? 20,
													})}
											/>
											<NumberSetting
												label="Slideshow"
												unit="sec"
												min={10}
												max={60}
												step={1}
												bind:value={
													() => liveSettings.betweenRaceSlideshowSeconds ?? 20,
													(v: number) => onPatchSettings({ betweenRaceSlideshowSeconds: v })
												}
												help="Screenshots, garage wall, art wall, and game art (10–60)."
												showReset={(liveSettings.betweenRaceSlideshowSeconds ?? 20) !==
													(defaults.betweenRaceSlideshowSeconds ?? 20)}
												onReset={() =>
													onPatchSettings({
														betweenRaceSlideshowSeconds:
															defaults.betweenRaceSlideshowSeconds ?? 20,
													})}
											/>
										</div>
									</Accordion.ItemContent>
								</Accordion.Item>
								</Accordion>

						</div>
					</div>
					{#if notice}
						<p role="alert" class="mt-4 text-sm text-error-700-300">{notice}</p>
					{/if}
				</div>
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>

<style>
	/* Accordion mechanics only — visual chrome is SettingsSectionHeader. */
	:global(.settings-accordion [data-scope='accordion'][data-part='item']),
	:global(.settings-accordion [data-scope='accordion'][data-part='item-content']) {
		padding: 0;
		margin: 0;
	}
	:global(
		.settings-accordion [data-scope='accordion'][data-part='item-content'][hidden]
	),
	:global(
		.settings-accordion
			[data-scope='accordion'][data-part='item-content'][data-state='closed']
	) {
		display: none !important;
	}
	:global(.settings-accordion [data-scope='accordion'][data-part='item-trigger']) {
		border: 0;
		background: transparent !important;
		box-shadow: none !important;
		overflow: visible;
		padding: 0;
		margin: 0;
		min-height: 0;
		line-height: inherit;
		color: inherit !important;
	}
	:global(.settings-section-hit) {
		width: 100%;
		height: 100%;
		cursor: pointer;
		border-radius: inherit;
		outline: none;
	}
	:global(.settings-section-hit:focus-visible) {
		outline: 2px solid color-mix(in oklab, var(--color-primary-500) 70%, transparent);
		outline-offset: 2px;
	}
	:global(.settings-section-chevron) {
		color: var(--color-surface-600-400);
	}

	.settings-try-count {
		background: light-dark(var(--color-primary-500), var(--color-primary-400));
		color: light-dark(var(--color-surface-50), var(--color-surface-950));
	}

	/* Flat nested rows — indent only, no card chrome. */
	.settings-nest {
		display: flex;
		flex-direction: column;
		gap: 0.1rem;
		margin-block: 0.1rem 0.2rem;
		margin-inline-start: 0.75rem;
		padding: 0;
		border: 0;
		background: transparent;
	}

	.settings-pair {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0.35rem;
	}

	/* Slightly smaller Settings slider thumbs. */
	:global(.settings-dialog [data-scope='slider'][data-part='thumb']) {
		width: 0.875rem;
		height: 0.875rem;
	}
</style>
