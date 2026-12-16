<script lang="ts">
	import { Slider } from '@skeletonlabs/skeleton-svelte';
	import FieldHelp from '#lib/components/FieldHelp.svelte';
	import SettingMaturityBadge from '#lib/components/SettingMaturityBadge.svelte';
	import ControlIcon from '#lib/components/ControlIcon.svelte';
	import type { SettingMaturity } from '#lib/components/settingMaturity';

	let {
		label,
		help,
		unit,
		min,
		max,
		value = $bindable(),
		invalid = false,
		maturity,
		onReset,
		showReset = false,
		/** Nested card row: quieter label, compact control. */
		nested = false,
		step,
		/** Skeleton origin — use "center" for signed offsets. */
		origin = 'start',
		/** When false, keep nested FieldHelp popover closed (parent overlay shutting down). */
		parentOpen = true,
	}: {
		label: string;
		help: string;
		unit: string;
		min: number;
		max: number;
		value: number;
		invalid?: boolean;
		maturity?: SettingMaturity;
		onReset?: () => void;
		showReset?: boolean;
		nested?: boolean;
		step?: number;
		origin?: 'start' | 'center' | 'end';
		parentOpen?: boolean;
	} = $props();

	const id = $props.id();
	const resolvedStep = $derived(
		step ?? (nested || (Number.isInteger(min) && Number.isInteger(max)) ? 1 : 0.1),
	);
	const clamped = $derived.by(() => {
		const n = Number(value);
		if (!Number.isFinite(n)) return min;
		return Math.min(max, Math.max(min, n));
	});
	const display = $derived.by(() => {
		const n = clamped;
		return nested || Number.isInteger(resolvedStep) ? String(Math.round(n)) : String(n);
	});

	function commit(raw: number) {
		let n = Number(raw);
		if (!Number.isFinite(n)) return;
		n = Math.min(max, Math.max(min, n));
		n = nested || Number.isInteger(resolvedStep) ? Math.round(n) : Math.round(n * 1000) / 1000;
		if (n === value) return;
		value = n;
	}
</script>

<div
	class="rounded-base transition-colors hover:bg-surface-300-700/60 {nested
		? 'min-h-9 px-1.5 py-1'
		: '-mx-2 px-2 py-1.5'} {invalid ? 'ring-1 ring-error-500/50' : ''}"
>
	<div class="mb-1 flex min-w-0 items-center gap-1.5">
		<span
			class="truncate leading-none {nested
				? 'text-xs font-medium text-surface-700-200'
				: 'text-sm font-semibold'}">{label}</span
		>
		{#if onReset && showReset}
			<button
				type="button"
				class="btn-icon preset-ghost {nested ? 'size-5' : 'size-6'} shrink-0"
				aria-label="Reset {label}"
				title="Reset {label}"
				onclick={(e) => {
					e.preventDefault();
					e.stopPropagation();
					onReset();
				}}
			>
				<ControlIcon name="reset" />
			</button>
		{/if}
		<span data-setting-help class="relative z-10 inline-flex shrink-0">
			<FieldHelp {label} text={help} {parentOpen} />
		</span>
		<SettingMaturityBadge {maturity} variant="dot" />
		<span
			class="ml-auto shrink-0 tabular-nums text-surface-600-400 {nested
				? 'text-[11px]'
				: 'text-xs'}"
			aria-hidden="true"
		>
			{display}{unit ? ` ${unit}` : ''}
		</span>
	</div>
	<Slider
		value={[clamped]}
		{min}
		{max}
		step={resolvedStep}
		{origin}
		aria-label={[label]}
		onValueChange={(d) => commit(d.value[0] ?? min)}
		onValueChangeEnd={(d) => commit(d.value[0] ?? min)}
	>
		<Slider.Control class="w-full">
			<Slider.Track>
				<Slider.Range />
			</Slider.Track>
			<Slider.Thumb index={0} class="size-3.5!">
				<Slider.HiddenInput />
			</Slider.Thumb>
		</Slider.Control>
	</Slider>
	<p id={id + '-help'} class="sr-only">{help}</p>
</div>
