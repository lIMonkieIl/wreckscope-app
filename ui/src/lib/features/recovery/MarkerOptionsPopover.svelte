<script lang="ts">
	import { untrack } from 'svelte';
	import { Popover, Portal } from '@skeletonlabs/skeleton-svelte';
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import FieldHelp from '#lib/components/FieldHelp.svelte';
	import ThemedColorPicker from '#lib/components/ThemedColorPicker.svelte';
	import { overlayPopoverMotion } from '#lib/components/overlayMotion';
	import NumberSetting from '#lib/features/settings/NumberSetting.svelte';
	import SettingSwitch from '#lib/features/settings/SettingSwitch.svelte';
	import MarkerStylePicker from './MarkerStylePicker.svelte';
	import {
		MARKER_BODY_SIZE,
		MARKER_OVERLAY_SIZE,
		getMarkerEntry,
		markerIsTintable,
		normalizeMarkerStyle,
	} from './map/map-markers';
	import type { DetectionSettings } from './telemetry';

	const HEX = /^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$/;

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

	/** Appearance knobs edited locally while the popover is open (not every slider tick). */
	type AppearanceDraft = {
		sizePct: number;
		opacityPct: number;
		overlaySizePct: number;
		offsetE: number;
		offsetN: number;
		hideBodyOutline: boolean;
		hideOverlayOutline: boolean;
		hideOverlay: boolean;
	};

	let {
		kind,
		liveSettings,
		defaults,
		onPatchSettings,
		/** Settings dialog open — when false, force this panel closed without $effect→Zag writes. */
		settingsOpen = true,
	}: {
		kind: 'racer' | 'medic';
		liveSettings: DetectionSettings;
		defaults: DetectionSettings;
		onPatchSettings: (patch: Partial<DetectionSettings>) => void;
		settingsOpen?: boolean;
	} = $props();

	const isRacer = $derived(kind === 'racer');
	const title = $derived(isRacer ? 'Racer' : 'Medic');
	const colourLabel = $derived(isRacer ? 'Field (P4+)' : 'Medic');
	const colourHelp = $derived(
		isRacer
			? 'Places 1–3 stay fixed; pack/rest on the map and this preview.'
			: 'Medic markers on the map and this preview.',
	);
	const colourFallback = $derived(
		isRacer
			? defaults.fieldColour || '#45d4ac'
			: defaults.medicColour || '#55c3feff',
	);
	const colourValue = $derived(isRacer ? liveSettings.fieldColour : liveSettings.medicColour);
	const styleId = $derived(
		normalizeMarkerStyle(
			isRacer ? liveSettings.racerMarkerStyle : liveSettings.medicMarkerStyle,
			isRacer ? 'sedan' : 'wrecker',
			kind,
		),
	);
	const styleEntry = $derived(getMarkerEntry(kind, styleId));
	const showTintColour = $derived(markerIsTintable(styleEntry));
	const styleDirty = $derived(
		isRacer
			? (liveSettings.racerMarkerStyle || 'sedan') !== (defaults.racerMarkerStyle || 'sedan')
			: (liveSettings.medicMarkerStyle || 'wrecker') !==
				(defaults.medicMarkerStyle || 'wrecker'),
	);

	let open = $state(false);
	/** Local draft while open — composite/map keep last committed live settings. */
	let draft = $state<AppearanceDraft | null>(null);
	/** Derived panel visibility — parent settings close does not write Zag open in an $effect. */
	const panelOpen = $derived(open && settingsOpen);

	function readLiveAppearance(): AppearanceDraft {
		if (isRacer) {
			return {
				sizePct: liveSettings.racerMarkerSizePct ?? defaults.racerMarkerSizePct ?? 100,
				opacityPct:
					liveSettings.racerMarkerOpacityPct ?? defaults.racerMarkerOpacityPct ?? 100,
				overlaySizePct:
					liveSettings.racerOverlaySizePct ?? defaults.racerOverlaySizePct ?? 100,
				offsetE: liveSettings.racerOverlayOffsetE ?? 0,
				offsetN: liveSettings.racerOverlayOffsetN ?? 0,
				hideBodyOutline: !!liveSettings.racerMarkerHideOutline,
				hideOverlayOutline: !!liveSettings.racerOverlayHideOutline,
				hideOverlay: !!liveSettings.racerOverlayHide,
			};
		}
		return {
			sizePct: liveSettings.medicMarkerSizePct ?? defaults.medicMarkerSizePct ?? 100,
			opacityPct: liveSettings.medicMarkerOpacityPct ?? defaults.medicMarkerOpacityPct ?? 100,
			overlaySizePct: liveSettings.medicOverlaySizePct ?? defaults.medicOverlaySizePct ?? 100,
			offsetE: liveSettings.medicOverlayOffsetE ?? 0,
			offsetN: liveSettings.medicOverlayOffsetN ?? 0,
			hideBodyOutline: !!liveSettings.medicMarkerHideOutline,
			hideOverlayOutline: !!liveSettings.medicOverlayHideOutline,
			hideOverlay: !!liveSettings.medicOverlayHide,
		};
	}

	function appearancePatch(d: AppearanceDraft): Partial<DetectionSettings> {
		if (isRacer) {
			return {
				racerMarkerSizePct: d.sizePct,
				racerMarkerOpacityPct: d.opacityPct,
				racerOverlaySizePct: d.overlaySizePct,
				racerOverlayOffsetE: d.offsetE,
				racerOverlayOffsetN: d.offsetN,
				racerMarkerHideOutline: d.hideBodyOutline,
				racerOverlayHideOutline: d.hideOverlayOutline,
				racerOverlayHide: d.hideOverlay,
			};
		}
		return {
			medicMarkerSizePct: d.sizePct,
			medicMarkerOpacityPct: d.opacityPct,
			medicOverlaySizePct: d.overlaySizePct,
			medicOverlayOffsetE: d.offsetE,
			medicOverlayOffsetN: d.offsetN,
			medicMarkerHideOutline: d.hideBodyOutline,
			medicOverlayHideOutline: d.hideOverlayOutline,
			medicOverlayHide: d.hideOverlay,
		};
	}

	function flushDraft() {
		const d = draft;
		if (!d) return;
		const live = readLiveAppearance();
		const changed =
			d.sizePct !== live.sizePct ||
			d.opacityPct !== live.opacityPct ||
			d.overlaySizePct !== live.overlaySizePct ||
			d.offsetE !== live.offsetE ||
			d.offsetN !== live.offsetN ||
			d.hideBodyOutline !== live.hideBodyOutline ||
			d.hideOverlayOutline !== live.hideOverlayOutline ||
			d.hideOverlay !== live.hideOverlay;
		draft = null;
		if (changed) onPatchSettings(appearancePatch(d));
	}

	// Clear local open flag after Settings closes (panelOpen already false via derived).
	// untrack the write so this effect does not self-invalidate + Zag flushSync.
	$effect(() => {
		if (settingsOpen) return;
		untrack(() => {
			if (!open) return;
			open = false;
			queueMicrotask(() => flushDraft());
		});
	});

	function setOpen(next: boolean) {
		if (next === open) return;
		if (next) {
			draft = readLiveAppearance();
			open = true;
			return;
		}
		// Close first; defer settings flush so it is not in the same Svelte/Zag
		// flush as nested popover teardown (null-batch schedule crash).
		open = false;
		queueMicrotask(() => {
			flushDraft();
		});
	}

	/** Active appearance for previews + sliders (draft while open, else live). */
	const appearance = $derived(draft ?? readLiveAppearance());

	const defSize = $derived(
		isRacer ? (defaults.racerMarkerSizePct ?? 100) : (defaults.medicMarkerSizePct ?? 100),
	);
	const defOpacity = $derived(
		isRacer
			? (defaults.racerMarkerOpacityPct ?? 100)
			: (defaults.medicMarkerOpacityPct ?? 100),
	);
	const defOverlaySize = $derived(
		isRacer ? (defaults.racerOverlaySizePct ?? 100) : (defaults.medicOverlaySizePct ?? 100),
	);

	function patchDraft(partial: Partial<AppearanceDraft>) {
		const base = draft ?? readLiveAppearance();
		draft = { ...base, ...partial };
		if (!open) {
			// Safety: if somehow edited while closed, commit immediately.
			flushDraft();
		}
	}
</script>

<Popover
	open={panelOpen}
	onOpenChange={(d) => {
		if (!settingsOpen) {
			open = false;
			queueMicrotask(() => flushDraft());
			return;
		}
		setOpen(d.open);
	}}
	positioning={{
		placement: 'bottom',
		gutter: 8,
		flip: true,
		slide: true,
		fitViewport: true,
		overflowPadding: 12,
		strategy: 'fixed',
	}}
>
	<Popover.Trigger
		class="flex w-full flex-col items-center gap-0.5 rounded-base border border-surface-300-700 bg-surface-100-900/40 px-1.5 py-1.5 text-center transition-colors hover:border-primary-500/50 hover:bg-surface-200-800/50"
		aria-label="{title} marker options"
	>
		<MarkerStylePicker
			{kind}
			compact
			label={title}
			value={styleId}
			fieldColour={liveSettings.fieldColour || defaults.fieldColour}
			medicColour={liveSettings.medicColour || defaults.medicColour}
			iconSizePct={appearance.sizePct}
			opacityPct={appearance.opacityPct}
			overlaySizePct={appearance.overlaySizePct}
			offsetE={appearance.offsetE}
			offsetN={appearance.offsetN}
			showBodyOutline={!appearance.hideBodyOutline}
			showOutline={!appearance.hideOverlayOutline}
			showGlyph={!appearance.hideOverlay}
		/>
		<span class="text-xs font-semibold leading-none">{title}</span>
	</Popover.Trigger>
	<Portal>
		<Popover.Positioner class="z-[120]">
			<Popover.Content
				class="card flex max-h-[min(36rem,var(--available-height,70dvh))] w-[min(22rem,var(--available-width,calc(100vw-1.5rem)))] flex-col overflow-hidden border border-surface-300-700 bg-surface-50-950 shadow-xl {overlayPopoverMotion}"
			>
				<div
					class="flex shrink-0 items-center justify-between gap-2 border-b border-surface-300-700/60 px-3 py-2"
				>
					<Popover.Title class="text-sm font-semibold">{title} marker</Popover.Title>
					<Popover.CloseTrigger class="btn-icon preset-ghost size-7" aria-label="Close">
						<ControlIcon name="close" />
					</Popover.CloseTrigger>
				</div>
				<div class="min-h-0 flex-1 space-y-3 overflow-y-auto overscroll-contain p-3">
					<!-- Keep colour picker mounted (hidden when not tintable) to avoid
					     Zag machine mount/destroy mid-batch when switching styles. -->
					<div
						class="flex min-h-9 items-center gap-2 rounded-base px-1.5 py-1 transition-colors hover:bg-surface-300-700/60"
						class:hidden={!showTintColour}
					>
						<div class="flex min-w-0 flex-1 items-center gap-1.5">
							<span class="truncate text-xs font-medium text-surface-700-200"
								>{colourLabel}</span
							>
							{#if colourDirty(colourValue, colourFallback)}
								<button
									type="button"
									class="btn-icon preset-ghost size-5 shrink-0"
									aria-label="Reset {colourLabel}"
									title="Reset {colourLabel}"
									onclick={() =>
										onPatchSettings(
											isRacer
												? { fieldColour: defaults.fieldColour }
												: { medicColour: defaults.medicColour },
										)}
								>
									<ControlIcon name="reset" />
								</button>
							{/if}
							<span data-setting-help class="relative z-10 inline-flex">
								<FieldHelp
									label={colourLabel}
									text={colourHelp}
									parentOpen={panelOpen}
								/>
							</span>
						</div>
						<ThemedColorPicker
							label={colourLabel}
							parentOpen={panelOpen}
							disabled={!showTintColour}
							bind:value={
								() => colourOr(colourValue, colourFallback),
								(hex: string) =>
									onPatchSettings(
										isRacer ? { fieldColour: hex } : { medicColour: hex },
									)
							}
						/>
					</div>

					<MarkerStylePicker
						{kind}
						label="Style"
						value={styleId}
						parentOpen={panelOpen}
						fieldColour={liveSettings.fieldColour || defaults.fieldColour}
						medicColour={liveSettings.medicColour || defaults.medicColour}
						onChange={(id) =>
							onPatchSettings(
								isRacer ? { racerMarkerStyle: id } : { medicMarkerStyle: id },
							)}
						showReset={styleDirty}
						onReset={() =>
							onPatchSettings(
								isRacer
									? { racerMarkerStyle: defaults.racerMarkerStyle }
									: { medicMarkerStyle: defaults.medicMarkerStyle },
							)}
						iconSizePct={appearance.sizePct}
						opacityPct={appearance.opacityPct}
						overlaySizePct={appearance.overlaySizePct}
						offsetE={appearance.offsetE}
						offsetN={appearance.offsetN}
						showBodyOutline={!appearance.hideBodyOutline}
						showOutline={!appearance.hideOverlayOutline}
						showGlyph={!appearance.hideOverlay}
					/>

					<div class="settings-pair">
						<NumberSetting
							nested
							parentOpen={panelOpen}
							label="Opacity"
							unit="%"
							min={5}
							max={100}
							bind:value={
								() => appearance.opacityPct,
								(v: number) => patchDraft({ opacityPct: v })
							}
							help="Marker opacity on the map (applies when this panel closes)."
							showReset={appearance.opacityPct !== defOpacity}
							onReset={() => patchDraft({ opacityPct: defOpacity })}
						/>
						<NumberSetting
							nested
							parentOpen={panelOpen}
							label="Size"
							unit="%"
							min={MARKER_BODY_SIZE.min}
							max={MARKER_BODY_SIZE.max}
							bind:value={
								() => appearance.sizePct,
								(v: number) => patchDraft({ sizePct: v })
							}
							help="Marker body size (previewed on the selected style; applies when this panel closes)."
							showReset={appearance.sizePct !== defSize}
							onReset={() => patchDraft({ sizePct: defSize })}
						/>
					</div>

					<SettingSwitch
						nested
						parentOpen={panelOpen}
						label="Icon outline"
						description="White silhouette outline around the marker body."
						checked={!appearance.hideBodyOutline}
						onChange={(v) => patchDraft({ hideBodyOutline: !v })}
						showReset={appearance.hideBodyOutline}
						onReset={() => patchDraft({ hideBodyOutline: false })}
					/>

					{#if isRacer}
						<SettingSwitch
							nested
							parentOpen={panelOpen}
							label="Show number"
							description="Place number on top of the marker."
							checked={!appearance.hideOverlay}
							onChange={(v) => patchDraft({ hideOverlay: !v })}
							showReset={appearance.hideOverlay}
							onReset={() => patchDraft({ hideOverlay: false })}
						/>
						{#if !appearance.hideOverlay}
							<div class="settings-nest" role="group" aria-label="Number options">
								<NumberSetting
									nested
									parentOpen={panelOpen}
									label="Number size"
									unit="%"
									min={MARKER_OVERLAY_SIZE.min}
									max={MARKER_OVERLAY_SIZE.max}
									bind:value={
										() => appearance.overlaySizePct,
										(v: number) => patchDraft({ overlaySizePct: v })
									}
									help="Size of the place number."
									showReset={appearance.overlaySizePct !== defOverlaySize}
									onReset={() => patchDraft({ overlaySizePct: defOverlaySize })}
								/>
								<div class="settings-pair">
									<NumberSetting
										nested
										parentOpen={panelOpen}
										label="Offset E/W"
										unit=""
										min={-20}
										max={20}
										origin="center"
										bind:value={
											() => appearance.offsetE,
											(v: number) => patchDraft({ offsetE: v })
										}
										help="East (+) or west (−)."
										showReset={appearance.offsetE !== 0}
										onReset={() => patchDraft({ offsetE: 0 })}
									/>
									<NumberSetting
										nested
										parentOpen={panelOpen}
										label="Offset N/S"
										unit=""
										min={-20}
										max={20}
										origin="center"
										bind:value={
											() => appearance.offsetN,
											(v: number) => patchDraft({ offsetN: v })
										}
										help="North (+) or south (−)."
										showReset={appearance.offsetN !== 0}
										onReset={() => patchDraft({ offsetN: 0 })}
									/>
								</div>
								<SettingSwitch
									nested
									parentOpen={panelOpen}
									label="Number outline"
									description="Dark stroke around the place number."
									checked={!appearance.hideOverlayOutline}
									onChange={(v) => patchDraft({ hideOverlayOutline: !v })}
									showReset={appearance.hideOverlayOutline}
									onReset={() => patchDraft({ hideOverlayOutline: false })}
								/>
							</div>
						{/if}
					{:else}
						<SettingSwitch
							nested
							parentOpen={panelOpen}
							label="Show cross"
							description="Medic cross on top of the marker."
							checked={!appearance.hideOverlay}
							onChange={(v) => patchDraft({ hideOverlay: !v })}
							showReset={appearance.hideOverlay}
							onReset={() => patchDraft({ hideOverlay: false })}
						/>
						{#if !appearance.hideOverlay}
							<div class="settings-nest" role="group" aria-label="Cross options">
								<NumberSetting
									nested
									parentOpen={panelOpen}
									label="Cross size"
									unit="%"
									min={MARKER_OVERLAY_SIZE.min}
									max={MARKER_OVERLAY_SIZE.max}
									bind:value={
										() => appearance.overlaySizePct,
										(v: number) => patchDraft({ overlaySizePct: v })
									}
									help="Size of the medic cross."
									showReset={appearance.overlaySizePct !== defOverlaySize}
									onReset={() => patchDraft({ overlaySizePct: defOverlaySize })}
								/>
								<div class="settings-pair">
									<NumberSetting
										nested
										parentOpen={panelOpen}
										label="Offset E/W"
										unit=""
										min={-20}
										max={20}
										origin="center"
										bind:value={
											() => appearance.offsetE,
											(v: number) => patchDraft({ offsetE: v })
										}
										help="East (+) or west (−)."
										showReset={appearance.offsetE !== 0}
										onReset={() => patchDraft({ offsetE: 0 })}
									/>
									<NumberSetting
										nested
										parentOpen={panelOpen}
										label="Offset N/S"
										unit=""
										min={-20}
										max={20}
										origin="center"
										bind:value={
											() => appearance.offsetN,
											(v: number) => patchDraft({ offsetN: v })
										}
										help="North (+) or south (−)."
										showReset={appearance.offsetN !== 0}
										onReset={() => patchDraft({ offsetN: 0 })}
									/>
								</div>
								<SettingSwitch
									nested
									parentOpen={panelOpen}
									label="Cross outline"
									description="Dark stroke behind the medic cross."
									checked={!appearance.hideOverlayOutline}
									onChange={(v) => patchDraft({ hideOverlayOutline: !v })}
									showReset={appearance.hideOverlayOutline}
									onReset={() => patchDraft({ hideOverlayOutline: false })}
								/>
							</div>
						{/if}
					{/if}
				</div>
			</Popover.Content>
		</Popover.Positioner>
	</Portal>
</Popover>

<style>
	.settings-pair {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0.35rem;
	}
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
</style>
