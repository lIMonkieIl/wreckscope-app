<script lang="ts">
	import { Popover, Portal } from '@skeletonlabs/skeleton-svelte';
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import FieldHelp from '#lib/components/FieldHelp.svelte';
	import SettingMaturityBadge from '#lib/components/SettingMaturityBadge.svelte';
	import ThemedColorPicker from '#lib/components/ThemedColorPicker.svelte';
	import { overlayPopoverMotion } from '#lib/components/overlayMotion';
	import NumberSetting from '#lib/features/settings/NumberSetting.svelte';
	import SettingSwitch from '#lib/features/settings/SettingSwitch.svelte';
	import MarkerStylePicker from './MarkerStylePicker.svelte';
	import { normalizeMarkerStyle } from './map/map-markers';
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

	let {
		kind,
		liveSettings,
		defaults,
		onPatchSettings,
	}: {
		kind: 'racer' | 'medic';
		liveSettings: DetectionSettings;
		defaults: DetectionSettings;
		onPatchSettings: (patch: Partial<DetectionSettings>) => void;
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
			: defaults.medicColour || '#4fd1c5',
	);
	const colourValue = $derived(isRacer ? liveSettings.fieldColour : liveSettings.medicColour);
	const styleId = $derived(
		normalizeMarkerStyle(
			isRacer ? liveSettings.racerMarkerStyle : liveSettings.medicMarkerStyle,
			isRacer ? 'b' : 'a',
			kind,
		),
	);
	const styleDirty = $derived(
		isRacer
			? (liveSettings.racerMarkerStyle || 'b') !== (defaults.racerMarkerStyle || 'b')
			: (liveSettings.medicMarkerStyle || 'a') !== (defaults.medicMarkerStyle || 'a'),
	);

	let open = $state(false);
</script>

<Popover
	{open}
	onOpenChange={(d) => {
		open = d.open;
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
			iconSizePct={isRacer
				? (liveSettings.racerMarkerSizePct ?? defaults.racerMarkerSizePct ?? 100)
				: (liveSettings.medicMarkerSizePct ?? defaults.medicMarkerSizePct ?? 100)}
			opacityPct={isRacer
				? (liveSettings.racerMarkerOpacityPct ?? defaults.racerMarkerOpacityPct ?? 100)
				: (liveSettings.medicMarkerOpacityPct ?? defaults.medicMarkerOpacityPct ?? 100)}
			overlaySizePct={isRacer
				? (liveSettings.racerOverlaySizePct ?? defaults.racerOverlaySizePct ?? 100)
				: (liveSettings.medicOverlaySizePct ?? defaults.medicOverlaySizePct ?? 100)}
			offsetE={isRacer
				? (liveSettings.racerOverlayOffsetE ?? 0)
				: (liveSettings.medicOverlayOffsetE ?? 0)}
			offsetN={isRacer
				? (liveSettings.racerOverlayOffsetN ?? 0)
				: (liveSettings.medicOverlayOffsetN ?? 0)}
			showBodyOutline={isRacer
				? !liveSettings.racerMarkerHideOutline
				: !liveSettings.medicMarkerHideOutline}
			showOutline={isRacer
				? !liveSettings.racerOverlayHideOutline
				: !liveSettings.medicOverlayHideOutline}
			showGlyph={isRacer ? !liveSettings.racerOverlayHide : !liveSettings.medicOverlayHide}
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
					<div
						class="flex min-h-9 items-center gap-2 rounded-base px-1.5 py-1 transition-colors hover:bg-surface-300-700/60"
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
								<FieldHelp label={colourLabel} text={colourHelp} />
							</span>
							<SettingMaturityBadge maturity="beta" />
						</div>
						<ThemedColorPicker
							label={colourLabel}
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
						iconSizePct={isRacer
							? (liveSettings.racerMarkerSizePct ?? defaults.racerMarkerSizePct ?? 100)
							: (liveSettings.medicMarkerSizePct ?? defaults.medicMarkerSizePct ?? 100)}
						opacityPct={isRacer
							? (liveSettings.racerMarkerOpacityPct ??
								defaults.racerMarkerOpacityPct ??
								100)
							: (liveSettings.medicMarkerOpacityPct ??
								defaults.medicMarkerOpacityPct ??
								100)}
						overlaySizePct={isRacer
							? (liveSettings.racerOverlaySizePct ?? defaults.racerOverlaySizePct ?? 100)
							: (liveSettings.medicOverlaySizePct ?? defaults.medicOverlaySizePct ?? 100)}
						offsetE={isRacer
							? (liveSettings.racerOverlayOffsetE ?? 0)
							: (liveSettings.medicOverlayOffsetE ?? 0)}
						offsetN={isRacer
							? (liveSettings.racerOverlayOffsetN ?? 0)
							: (liveSettings.medicOverlayOffsetN ?? 0)}
						showBodyOutline={isRacer
							? !liveSettings.racerMarkerHideOutline
							: !liveSettings.medicMarkerHideOutline}
						showOutline={isRacer
							? !liveSettings.racerOverlayHideOutline
							: !liveSettings.medicOverlayHideOutline}
						showGlyph={isRacer
							? !liveSettings.racerOverlayHide
							: !liveSettings.medicOverlayHide}
					/>

					<div class="settings-pair">
						<NumberSetting
							nested
							label="Opacity"
							maturity="beta"
							unit="%"
							min={5}
							max={100}
							bind:value={
								() =>
									isRacer
										? (liveSettings.racerMarkerOpacityPct ??
											defaults.racerMarkerOpacityPct ??
											100)
										: (liveSettings.medicMarkerOpacityPct ??
											defaults.medicMarkerOpacityPct ??
											100),
								(v: number) =>
									onPatchSettings(
										isRacer
											? { racerMarkerOpacityPct: v }
											: { medicMarkerOpacityPct: v },
									)
							}
							help="Marker opacity on the map."
							showReset={
								isRacer
									? (liveSettings.racerMarkerOpacityPct ?? 100) !==
										(defaults.racerMarkerOpacityPct ?? 100)
									: (liveSettings.medicMarkerOpacityPct ?? 100) !==
										(defaults.medicMarkerOpacityPct ?? 100)
							}
							onReset={() =>
								onPatchSettings(
									isRacer
										? {
												racerMarkerOpacityPct:
													defaults.racerMarkerOpacityPct ?? 100,
											}
										: {
												medicMarkerOpacityPct:
													defaults.medicMarkerOpacityPct ?? 100,
											},
								)}
						/>
						<NumberSetting
							nested
							label="Size"
							maturity="beta"
							unit="%"
							min={50}
							max={160}
							bind:value={
								() =>
									isRacer
										? (liveSettings.racerMarkerSizePct ??
											defaults.racerMarkerSizePct ??
											100)
										: (liveSettings.medicMarkerSizePct ??
											defaults.medicMarkerSizePct ??
											100),
								(v: number) =>
									onPatchSettings(
										isRacer ? { racerMarkerSizePct: v } : { medicMarkerSizePct: v },
									)
							}
							help="Marker size on the map."
							showReset={
								isRacer
									? (liveSettings.racerMarkerSizePct ?? 100) !==
										(defaults.racerMarkerSizePct ?? 100)
									: (liveSettings.medicMarkerSizePct ?? 100) !==
										(defaults.medicMarkerSizePct ?? 100)
							}
							onReset={() =>
								onPatchSettings(
									isRacer
										? { racerMarkerSizePct: defaults.racerMarkerSizePct ?? 100 }
										: { medicMarkerSizePct: defaults.medicMarkerSizePct ?? 100 },
								)}
						/>
					</div>

					<SettingSwitch
						nested
						label="Icon outline"
						maturity="beta"
						description="White stroke around the marker body."
						checked={isRacer
							? !liveSettings.racerMarkerHideOutline
							: !liveSettings.medicMarkerHideOutline}
						onChange={(v) =>
							onPatchSettings(
								isRacer
									? { racerMarkerHideOutline: !v }
									: { medicMarkerHideOutline: !v },
							)}
						showReset={isRacer
							? !!liveSettings.racerMarkerHideOutline
							: !!liveSettings.medicMarkerHideOutline}
						onReset={() =>
							onPatchSettings(
								isRacer
									? { racerMarkerHideOutline: false }
									: { medicMarkerHideOutline: false },
							)}
					/>

					{#if isRacer}
						<SettingSwitch
							nested
							label="Show number"
							maturity="beta"
							description="Place number on top of the marker."
							checked={!liveSettings.racerOverlayHide}
							onChange={(v) => onPatchSettings({ racerOverlayHide: !v })}
							showReset={!!liveSettings.racerOverlayHide}
							onReset={() => onPatchSettings({ racerOverlayHide: false })}
						/>
						{#if !liveSettings.racerOverlayHide}
							<div class="settings-nest" role="group" aria-label="Number options">
								<NumberSetting
									nested
									label="Number size"
									maturity="beta"
									unit="%"
									min={50}
									max={160}
									bind:value={
										() =>
											liveSettings.racerOverlaySizePct ??
											defaults.racerOverlaySizePct ??
											100,
										(v: number) => onPatchSettings({ racerOverlaySizePct: v })
									}
									help="Size of the place number."
									showReset={
										(liveSettings.racerOverlaySizePct ?? 100) !==
										(defaults.racerOverlaySizePct ?? 100)
									}
									onReset={() =>
										onPatchSettings({
											racerOverlaySizePct: defaults.racerOverlaySizePct ?? 100,
										})}
								/>
								<div class="settings-pair">
									<NumberSetting
										nested
										label="Offset E/W"
										maturity="beta"
										unit=""
										min={-20}
										max={20}
										origin="center"
										bind:value={
											() => liveSettings.racerOverlayOffsetE ?? 0,
											(v: number) => onPatchSettings({ racerOverlayOffsetE: v })
										}
										help="East (+) or west (−)."
										showReset={(liveSettings.racerOverlayOffsetE ?? 0) !== 0}
										onReset={() => onPatchSettings({ racerOverlayOffsetE: 0 })}
									/>
									<NumberSetting
										nested
										label="Offset N/S"
										maturity="beta"
										unit=""
										min={-20}
										max={20}
										origin="center"
										bind:value={
											() => liveSettings.racerOverlayOffsetN ?? 0,
											(v: number) => onPatchSettings({ racerOverlayOffsetN: v })
										}
										help="North (+) or south (−)."
										showReset={(liveSettings.racerOverlayOffsetN ?? 0) !== 0}
										onReset={() => onPatchSettings({ racerOverlayOffsetN: 0 })}
									/>
								</div>
								<SettingSwitch
									nested
									label="Number outline"
									maturity="beta"
									description="Dark stroke around the place number."
									checked={!liveSettings.racerOverlayHideOutline}
									onChange={(v) =>
										onPatchSettings({ racerOverlayHideOutline: !v })
									}
									showReset={!!liveSettings.racerOverlayHideOutline}
									onReset={() =>
										onPatchSettings({ racerOverlayHideOutline: false })
									}
								/>
							</div>
						{/if}
					{:else}
						<SettingSwitch
							nested
							label="Show cross"
							maturity="beta"
							description="Medic cross on top of the marker."
							checked={!liveSettings.medicOverlayHide}
							onChange={(v) => onPatchSettings({ medicOverlayHide: !v })}
							showReset={!!liveSettings.medicOverlayHide}
							onReset={() => onPatchSettings({ medicOverlayHide: false })}
						/>
						{#if !liveSettings.medicOverlayHide}
							<div class="settings-nest" role="group" aria-label="Cross options">
								<NumberSetting
									nested
									label="Cross size"
									maturity="beta"
									unit="%"
									min={50}
									max={160}
									bind:value={
										() =>
											liveSettings.medicOverlaySizePct ??
											defaults.medicOverlaySizePct ??
											100,
										(v: number) => onPatchSettings({ medicOverlaySizePct: v })
									}
									help="Size of the medic cross."
									showReset={
										(liveSettings.medicOverlaySizePct ?? 100) !==
										(defaults.medicOverlaySizePct ?? 100)
									}
									onReset={() =>
										onPatchSettings({
											medicOverlaySizePct: defaults.medicOverlaySizePct ?? 100,
										})}
								/>
								<div class="settings-pair">
									<NumberSetting
										nested
										label="Offset E/W"
										maturity="beta"
										unit=""
										min={-20}
										max={20}
										origin="center"
										bind:value={
											() => liveSettings.medicOverlayOffsetE ?? 0,
											(v: number) => onPatchSettings({ medicOverlayOffsetE: v })
										}
										help="East (+) or west (−)."
										showReset={(liveSettings.medicOverlayOffsetE ?? 0) !== 0}
										onReset={() => onPatchSettings({ medicOverlayOffsetE: 0 })}
									/>
									<NumberSetting
										nested
										label="Offset N/S"
										maturity="beta"
										unit=""
										min={-20}
										max={20}
										origin="center"
										bind:value={
											() => liveSettings.medicOverlayOffsetN ?? 0,
											(v: number) => onPatchSettings({ medicOverlayOffsetN: v })
										}
										help="North (+) or south (−)."
										showReset={(liveSettings.medicOverlayOffsetN ?? 0) !== 0}
										onReset={() => onPatchSettings({ medicOverlayOffsetN: 0 })}
									/>
								</div>
								<SettingSwitch
									nested
									label="Cross outline"
									maturity="beta"
									description="Dark stroke behind the medic cross."
									checked={!liveSettings.medicOverlayHideOutline}
									onChange={(v) =>
										onPatchSettings({ medicOverlayHideOutline: !v })
									}
									showReset={!!liveSettings.medicOverlayHideOutline}
									onReset={() =>
										onPatchSettings({ medicOverlayHideOutline: false })
									}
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
