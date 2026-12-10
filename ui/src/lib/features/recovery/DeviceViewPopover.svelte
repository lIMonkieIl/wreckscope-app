<script lang="ts">
	import { Popover, Portal, QrCode } from '@skeletonlabs/skeleton-svelte';
	import BrandMark from '#lib/components/BrandMark.svelte';
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import { overlayPopoverMotion } from '#lib/components/overlayMotion';
	import SettingSwitch from '#lib/features/settings/SettingSwitch.svelte';

	type DeviceListenState = 'off' | 'online' | 'error';

	let {
		open = $bindable(false),
		deviceListenState,
		lanEnabled,
		hideToTray,
		qrURL,
		qrStatus,
		deviceWarn,
		deviceBusy,
		onOpenChange,
		onToggleLan,
		onToggleHideToTray,
	}: {
		open?: boolean;
		deviceListenState: DeviceListenState;
		lanEnabled: boolean;
		hideToTray: boolean;
		qrURL: string;
		qrStatus: string;
		deviceWarn: string;
		deviceBusy: boolean;
		onOpenChange: (open: boolean) => void;
		onToggleLan: (enabled: boolean) => void;
		onToggleHideToTray: (enabled: boolean) => void;
	} = $props();

	const triggerLabel = $derived(
		deviceListenState === 'online'
			? 'Device view, online'
			: deviceListenState === 'error'
				? 'Device view, error'
				: 'Device view, off',
	);
	const triggerTitle = $derived(
		deviceListenState === 'online'
			? 'Device view · online'
			: deviceListenState === 'error'
				? 'Device view · error'
				: 'Device view · off',
	);
</script>

<Popover
	open={open}
	onOpenChange={({ open: next }) => {
		open = next;
		onOpenChange(next);
	}}
	positioning={{ placement: 'bottom-end', gutter: 8 }}
>
	<Popover.Trigger
		type="button"
		class="btn-icon preset-ghost device-listen-btn"
		data-state={deviceListenState}
		aria-label={triggerLabel}
		title={triggerTitle}
	>
		<span class="device-listen-dot" data-state={deviceListenState} aria-hidden="true"></span>
		<ControlIcon name="device" />
	</Popover.Trigger>
	<Portal>
		<Popover.Positioner class="z-[100]">
			<Popover.Content
				class="card w-[min(17.5rem,calc(100vw-1.5rem))] border border-surface-300-700 bg-surface-50-950 p-3 shadow-xl {overlayPopoverMotion}"
			>
				<header class="mb-2 flex items-center justify-between gap-2">
					<Popover.Title class="text-sm font-semibold">Device view</Popover.Title>
					<Popover.CloseTrigger
						type="button"
						class="btn-icon preset-ghost size-7"
						aria-label="Close device view"
					>
						<ControlIcon name="close" />
					</Popover.CloseTrigger>
				</header>

				<div class="space-y-1">
					<!-- No FieldHelp here: nested popover tips dismiss this panel. Full tips stay in Settings. -->
					<SettingSwitch
						label="Device view"
						checked={lanEnabled}
						disabled={deviceBusy}
						onChange={onToggleLan}
					/>
					<SettingSwitch
						label="Hide to tray"
						checked={hideToTray}
						disabled={deviceBusy || !lanEnabled}
						onChange={onToggleHideToTray}
					/>
				</div>

				{#if lanEnabled}
					<div class="mt-3 space-y-2 border-t border-surface-300-700/60 pt-3">
						{#if qrURL}
							<div class="grid justify-items-center gap-2">
								<QrCode value={qrURL} encoding={{ ecc: 'H' }} class="grid place-items-center">
									<QrCode.Frame class="device-qr device-qr-compact" aria-label="Phone dashboard QR code">
										<QrCode.Pattern fill="#090909" />
									</QrCode.Frame>
									<QrCode.Overlay
										class="grid size-6 place-items-center rounded-full border-2 border-surface-50 bg-surface-950"
									>
										<BrandMark size={16} />
									</QrCode.Overlay>
								</QrCode>
								<p
									class="w-full truncate text-center font-mono text-[0.65rem] text-surface-700-300"
									title={qrURL}
								>
									{qrURL}
								</p>
							</div>
						{:else}
							<p role="status" class="text-xs text-surface-700-300">
								{qrStatus || 'Starting…'}
							</p>
						{/if}
						{#if deviceWarn}
							<p role="status" class="text-xs text-warning-700-300">{deviceWarn}</p>
						{/if}
					</div>
				{:else if qrStatus}
					<p role="status" class="mt-2 text-xs text-surface-700-300">{qrStatus}</p>
				{/if}
			</Popover.Content>
		</Popover.Positioner>
	</Portal>
</Popover>
