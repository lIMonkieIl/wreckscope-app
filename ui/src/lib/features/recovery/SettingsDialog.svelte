<script lang="ts">
	import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import ThemePicker from '#lib/features/appearance/ThemePicker.svelte';
	import NumberSetting from '#lib/features/settings/NumberSetting.svelte';
	import ResponsivePicker from '#lib/components/ResponsivePicker.svelte';
	import SettingSwitch from '#lib/features/settings/SettingSwitch.svelte';
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import SettingMaturityBadge from '#lib/components/SettingMaturityBadge.svelte';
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

	/** New / Testing / Beta (never Dev). Config is no longer marked New. */
	const tryFeatureCount = $derived.by(() => {
		let n = 1; // Draw track outline — Beta
		n += 1; // Track outline colour — Beta
		if (desktopBridge) n += 1; // Hide to tray — New
		return n;
	});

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
			? `Settings, ${tryFeatureCount} new, testing, or beta features`
			: 'Settings'}
		title={tryFeatureCount > 0
			? `Settings · ${tryFeatureCount} new / testing / beta`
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
				class="settings-drawer-panel responsive-dialog flex max-h-[85dvh] w-full max-w-full flex-col overflow-hidden rounded-t-(--radius-container) border border-surface-300-700 bg-surface-50-950 shadow-xl sm:h-screen sm:max-h-none sm:w-md sm:rounded-none sm:border-y-0 sm:border-r-0 {overlayDrawerMotion}"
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
						<div class="grid min-w-0 gap-6">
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
										<header
											class="flex items-center gap-2 border-b border-surface-300-700/60 pb-1.5 text-sm font-semibold"
										>
											{firstRunSetup ? 'Connect telemetry' : 'Config'}
										</header>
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

								<section
									class="min-w-0 space-y-3 {settingsSecondary ? 'opacity-55' : ''}"
								>
									<header
										class="flex items-center gap-2 border-b border-surface-300-700/60 pb-1.5 text-sm font-semibold"
									>
										Appearance
										{#if appearanceChanged}
											<button
												type="button"
												class="btn-icon preset-ghost size-7"
												aria-label="Restore default appearance"
												title="Restore defaults"
												onclick={onResetAppearance}
											>
												<ControlIcon name="reset" />
											</button>
										{/if}
									</header>
									<ThemePicker
										theme={liveSettings.theme || defaults.theme}
										mode={(liveSettings.mode || defaults.mode) as DisplayMode}
										onTheme={(value) => onPatchSettings({ theme: value })}
										onMode={(value) => onPatchSettings({ mode: value })}
									/>
								</section>

								<section
									class="min-w-0 space-y-3 {settingsSecondary ? 'opacity-55' : ''}"
								>
									<header
										class="flex items-center gap-2 border-b border-surface-300-700/60 pb-1.5 text-sm font-semibold"
									>
										Dashboard
										{#if dashboardChanged}
											<button
												type="button"
												class="btn-icon preset-ghost size-7"
												aria-label="Restore default dashboard settings"
												title="Restore defaults"
												onclick={onResetDashboard}
											>
												<ControlIcon name="reset" />
											</button>
										{/if}
									</header>
									<div class="grid gap-3">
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
										<SettingSwitch
											label="Draw track outline"
											maturity="beta"
											description="Learned track outline from telemetry, saved per track."
											checked={!!liveSettings.drawTrackOutline}
											onChange={(v) => onPatchSettings({ drawTrackOutline: v })}
										/>
										<div
											class="-mx-2 flex min-h-10 items-center gap-2 rounded-base px-2 transition-colors hover:bg-surface-300-700"
										>
											<div class="flex min-w-0 flex-1 items-center gap-1.5">
												<span class="truncate text-sm leading-none font-semibold"
													>Track outline colour</span
												>
												<SettingMaturityBadge maturity="beta" />
											</div>
											<input
												class="h-8 w-10 cursor-pointer rounded-base border border-surface-300-700 bg-transparent p-0.5"
												type="color"
												aria-label="Track outline colour"
												title="Track outline colour"
												value={liveSettings.trackColour?.match(/^#[0-9a-fA-F]{6}$/)
													? liveSettings.trackColour
													: '#9aa8b0'}
												oninput={(event) =>
													onPatchSettings({
														trackColour: event.currentTarget.value,
													})}
											/>
										</div>
										{#if desktopBridge}
											<SettingSwitch
												label="Hide to tray with Device view"
												maturity="new"
												description="Minimise and close keep Device view running in the system tray."
												checked={!!liveSettings.hideToTray}
												onChange={(v) => onPatchSettings({ hideToTray: v })}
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
								</section>
							</div>

							<div class="min-w-0 space-y-6">
								<section
									class="@container min-w-0 space-y-3 {settingsSecondary
										? 'opacity-55'
										: ''}"
								>
									<header
										class="flex items-center gap-2 border-b border-surface-300-700/60 pb-1.5 text-sm font-semibold"
									>
										Alerts &amp; detection
										{#if detectionChanged}
											<button
												type="button"
												class="btn-icon preset-ghost size-7"
												aria-label="Restore default detection settings"
												title="Restore defaults"
												onclick={onResetDetection}
											>
												<ControlIcon name="reset" />
											</button>
										{/if}
									</header>
									<div class="grid grid-cols-1 gap-3">
										<NumberSetting
											label="Caution after"
											unit="sec"
											min={0.5}
											max={60}
											bind:value={
												() => liveSettings.cautionSeconds,
												(v: number) => onPatchSettings({ cautionSeconds: v })
											}
											help="Seconds before a possible stuck caution."
										/>
										<NumberSetting
											label="Recovery alert after"
											unit="sec"
											min={(liveSettings.cautionSeconds ?? 0.5) + 0.5}
											max={180}
											bind:value={
												() => liveSettings.alertSeconds,
												(v: number) => onPatchSettings({ alertSeconds: v })
											}
											invalid={liveSettings.alertSeconds <
												liveSettings.cautionSeconds + 0.5}
											help="At least 0.5s above caution."
										/>
										<NumberSetting
											label="Slow below"
											unit="km/h"
											min={0.5}
											max={20}
											bind:value={
												() => liveSettings.speedThreshold,
												(v: number) => onPatchSettings({ speedThreshold: v })
											}
											help="Below this counts as slow/stopped."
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
										/>
										<SettingSwitch
											label="Hide AI drivers"
											description="Hide bots from map, standings, and alerts."
											checked={!!liveSettings.hideBots}
											onChange={(v) => onPatchSettings({ hideBots: v })}
										/>
									</div>
								</section>
							</div>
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
	.settings-try-count {
		background: light-dark(var(--color-primary-500), var(--color-primary-400));
		color: light-dark(var(--color-surface-50), var(--color-surface-950));
	}
</style>
