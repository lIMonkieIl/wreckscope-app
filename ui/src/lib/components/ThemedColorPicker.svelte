<script lang="ts">
	/**
	 * Skeleton-themed colour picker (extras-style):
	 * Theme tab = current theme *-500 swatches + opacity; Custom = Area + Hue + Alpha + hex8.
	 */
	import { untrack } from 'svelte';
	import { Popover, Portal } from '@skeletonlabs/skeleton-svelte';
	import { overlayPopoverMotion } from '#lib/components/overlayMotion';

	let {
		value = $bindable('#9aa8b0ff'),
		label = 'Colour',
		disabled = false,
		onChange,
		/**
		 * When false (parent closed), keep this picker closed via derived `open`.
		 * Do not write open inside $effect — Zag bindable uses flushSync and trips
		 * Svelte's null-batch schedule crash.
		 */
		parentOpen = true,
	}: {
		value?: string;
		label?: string;
		disabled?: boolean;
		onChange?: (hex: string) => void;
		parentOpen?: boolean;
	} = $props();

	let open = $state(false);
	let tab = $state<'theme' | 'custom'>('custom');
	const menuOpen = $derived(open && parentOpen);

	type ThemeSwatch = { name: string; hex: string; r: number; g: number; b: number };

	function clamp(n: number, lo: number, hi: number) {
		return Math.min(hi, Math.max(lo, n));
	}

	function parseHex(hex: string): { r: number; g: number; b: number; a: number } | null {
		const m = hex.trim().match(/^#?([0-9a-fA-F]{6})([0-9a-fA-F]{2})?$/);
		if (!m) return null;
		const n = parseInt(m[1], 16);
		const a = m[2] !== undefined ? parseInt(m[2], 16) / 255 : 1;
		return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255, a };
	}

	function toHex8(r: number, g: number, b: number, a: number) {
		const h = (n: number) => clamp(Math.round(n), 0, 255).toString(16).padStart(2, '0');
		return `#${h(r)}${h(g)}${h(b)}${h(a * 255)}`;
	}

	/** Resolve any CSS colour (oklch, hex, rgb, var-backed) to #RRGGBB. */
	function cssColorToHex(css: string): string | null {
		const direct = parseHex(css);
		if (direct) return toHex8(direct.r, direct.g, direct.b, 1).slice(0, 7);
		if (typeof document === 'undefined') return null;
		const probe = css.trim();
		if (!probe) return null;
		try {
			const canvas = document.createElement('canvas');
			canvas.width = canvas.height = 1;
			const ctx = canvas.getContext('2d', { willReadFrequently: true });
			if (!ctx) return null;
			ctx.fillStyle = '#000000';
			ctx.fillStyle = probe;
			// Invalid colours leave fillStyle as the previous valid value.
			if (ctx.fillStyle === '#000000' && !/^#?0{3,8}$/i.test(probe) && probe !== 'black') {
				// Might still be valid black — read pixels after fill.
			}
			ctx.clearRect(0, 0, 1, 1);
			ctx.fillStyle = probe;
			ctx.fillRect(0, 0, 1, 1);
			const [r, g, b, a] = ctx.getImageData(0, 0, 1, 1).data;
			if (a === 0 && !/transparent/i.test(probe)) {
				// Fallback: computed style via a temp node (handles some WebView quirks).
				const el = document.createElement('span');
				el.style.color = probe;
				el.style.position = 'absolute';
				el.style.visibility = 'hidden';
				document.documentElement.appendChild(el);
				const computed = getComputedStyle(el).color;
				el.remove();
				const m = computed.match(/^rgba?\(\s*([\d.]+)\s*,\s*([\d.]+)\s*,\s*([\d.]+)/i);
				if (!m) return null;
				return toHex8(Number(m[1]), Number(m[2]), Number(m[3]), 1).slice(0, 7);
			}
			return toHex8(r, g, b, 1).slice(0, 7);
		} catch {
			return null;
		}
	}

	function readThemeSwatches(): ThemeSwatch[] {
		if (typeof document === 'undefined') return [];
		const styles = getComputedStyle(document.documentElement);
		// Pass 2f: *-500 bases only; opacity slider owns alpha.
		const keys = [
			['Primary', '--color-primary-500'],
			['Secondary', '--color-secondary-500'],
			['Tertiary', '--color-tertiary-500'],
			['Success', '--color-success-500'],
			['Warning', '--color-warning-500'],
			['Error', '--color-error-500'],
			['Surface', '--color-surface-500'],
		] as const;
		const out: ThemeSwatch[] = [];
		const seen = new Set<string>();
		for (const [name, token] of keys) {
			const raw = styles.getPropertyValue(token).trim();
			if (!raw) continue;
			const hex = cssColorToHex(raw);
			if (!hex || seen.has(hex.toLowerCase())) continue;
			const rgb = parseHex(hex);
			if (!rgb) continue;
			seen.add(hex.toLowerCase());
			out.push({ name, hex, r: rgb.r, g: rgb.g, b: rgb.b });
		}
		return out;
	}

	let themeSwatches = $state<ThemeSwatch[]>([]);

	$effect(() => {
		if (!menuOpen) return;
		// untrack writes — avoid self-invalidation + Zag flushSync null-batch crash
		untrack(() => {
			themeSwatches = readThemeSwatches();
		});
	});

	function rgbToHsv(r: number, g: number, b: number): [number, number, number] {
		r /= 255;
		g /= 255;
		b /= 255;
		const max = Math.max(r, g, b),
			min = Math.min(r, g, b);
		const d = max - min;
		let h = 0;
		if (d !== 0) {
			switch (max) {
				case r:
					h = ((g - b) / d + (g < b ? 6 : 0)) * 60;
					break;
				case g:
					h = ((b - r) / d + 2) * 60;
					break;
				default:
					h = ((r - g) / d + 4) * 60;
			}
		}
		const s = max === 0 ? 0 : d / max;
		return [h, s, max];
	}

	function hsvToRgb(h: number, s: number, v: number): [number, number, number] {
		const c = v * s;
		const x = c * (1 - Math.abs(((h / 60) % 2) - 1));
		const m = v - c;
		let r = 0,
			g = 0,
			b = 0;
		if (h < 60) [r, g, b] = [c, x, 0];
		else if (h < 120) [r, g, b] = [x, c, 0];
		else if (h < 180) [r, g, b] = [0, c, x];
		else if (h < 240) [r, g, b] = [0, x, c];
		else if (h < 300) [r, g, b] = [x, 0, c];
		else [r, g, b] = [c, 0, x];
		return [(r + m) * 255, (g + m) * 255, (b + m) * 255];
	}

	const parsed = $derived(parseHex(value || '') ?? { r: 154, g: 168, b: 176, a: 1 });
	const swatchSolid = $derived(toHex8(parsed.r, parsed.g, parsed.b, 1).slice(0, 7));
	const swatchCss = $derived(`rgba(${parsed.r},${parsed.g},${parsed.b},${parsed.a})`);

	let hue = $state(200);
	let sat = $state(0.35);
	let bright = $state(0.7);
	let alpha = $state(1);
	let hexDraft = $state('#9aa8b0ff');
	let syncedFrom = $state('');

	function syncFromValue(hex: string) {
		const p = parseHex(hex);
		if (!p) return;
		const [h, s, v] = rgbToHsv(p.r, p.g, p.b);
		hue = h;
		sat = s;
		bright = v;
		alpha = p.a;
		hexDraft = toHex8(p.r, p.g, p.b, p.a);
		syncedFrom = hexDraft.toLowerCase();
	}

	$effect(() => {
		const incoming = (value || '').trim();
		if (!incoming) return;
		const key = incoming.toLowerCase();
		if (key === untrack(() => syncedFrom)) return;
		untrack(() => syncFromValue(incoming));
	});

	function commit(r: number, g: number, b: number, a: number) {
		const next = toHex8(r, g, b, a);
		syncedFrom = next.toLowerCase();
		value = next;
		hexDraft = next;
		alpha = a;
		onChange?.(next);
	}

	function commitHex(hex: string) {
		const p = parseHex(hex);
		if (!p) {
			hexDraft = toHex8(parsed.r, parsed.g, parsed.b, alpha);
			return;
		}
		const a = hex.trim().replace(/^#/, '').length <= 6 ? alpha : p.a;
		commit(p.r, p.g, p.b, a);
		syncFromValue(toHex8(p.r, p.g, p.b, a));
	}

	function commitHsv(h: number, s: number, v: number, a = alpha) {
		hue = h;
		sat = s;
		bright = v;
		const [r, g, b] = hsvToRgb(h, s, v);
		commit(r, g, b, a);
	}

	function pickTheme(hex6: string) {
		const p = parseHex(hex6);
		if (!p) return;
		commit(p.r, p.g, p.b, alpha);
	}

	function areaPointer(event: PointerEvent, el: HTMLElement) {
		const rect = el.getBoundingClientRect();
		const s = clamp((event.clientX - rect.left) / rect.width, 0, 1);
		const v = clamp(1 - (event.clientY - rect.top) / rect.height, 0, 1);
		commitHsv(hue, s, v);
	}

	function onAreaPointerDown(event: PointerEvent) {
		if (disabled) return;
		const el = event.currentTarget as HTMLElement;
		el.setPointerCapture(event.pointerId);
		areaPointer(event, el);
	}

	function onAreaPointerMove(event: PointerEvent) {
		if (disabled || !(event.currentTarget as HTMLElement).hasPointerCapture(event.pointerId))
			return;
		areaPointer(event, event.currentTarget as HTMLElement);
	}

	const hueGradient =
		'linear-gradient(to right, #f00 0%, #ff0 17%, #0f0 33%, #0ff 50%, #00f 67%, #f0f 83%, #f00 100%)';
	const areaBg = $derived(
		`linear-gradient(to top, #000, transparent), linear-gradient(to right, #fff, hsl(${hue} 100% 50%))`,
	);
	const alphaGradient = $derived(
		`linear-gradient(to right, rgba(${parsed.r},${parsed.g},${parsed.b},0), ${swatchSolid})`,
	);
</script>

<Popover
	open={menuOpen}
	onOpenChange={({ open: next }) => {
		if (disabled) return;
		if (!parentOpen) {
			open = false;
			return;
		}
		open = next;
	}}
	positioning={{ placement: 'bottom-end', gutter: 8 }}
>
	<Popover.Trigger
		type="button"
		class="inline-flex h-8 w-10 shrink-0 items-center justify-center rounded-base border border-surface-300-700 bg-surface-50-950 p-0.5 disabled:cursor-not-allowed disabled:opacity-50"
		aria-label={label}
		title={label}
		{disabled}
	>
		<span
			class="tcp-swatch relative block size-full overflow-hidden rounded-[calc(var(--radius-base)-2px)] border border-surface-300-700/80"
			aria-hidden="true"
		>
			<span class="absolute inset-0" style:background={swatchCss}></span>
		</span>
	</Popover.Trigger>
	<Portal>
		<Popover.Positioner class="z-[120]">
			<Popover.Content
				class="card w-[16.5rem] border border-surface-300-700 bg-surface-50-950 p-3 shadow-xl {overlayPopoverMotion}"
			>
				<Popover.Title class="sr-only">{label}</Popover.Title>
				<div class="mb-2.5 flex gap-1 rounded-base bg-surface-200-800 p-0.5" role="tablist">
					<button
						type="button"
						role="tab"
						aria-selected={tab === 'theme'}
						class="flex-1 rounded-[calc(var(--radius-base)-2px)] px-2 py-1 text-xs font-semibold transition-colors {tab ===
						'theme'
							? 'bg-surface-50-950 text-surface-950-50 shadow-sm'
							: 'text-surface-600-400 hover:text-surface-900-100'}"
						onclick={() => (tab = 'theme')}
					>
						Theme
					</button>
					<button
						type="button"
						role="tab"
						aria-selected={tab === 'custom'}
						class="flex-1 rounded-[calc(var(--radius-base)-2px)] px-2 py-1 text-xs font-semibold transition-colors {tab ===
						'custom'
							? 'bg-surface-50-950 text-surface-950-50 shadow-sm'
							: 'text-surface-600-400 hover:text-surface-900-100'}"
						onclick={() => (tab = 'custom')}
					>
						Custom
					</button>
				</div>

				{#if tab === 'theme'}
					<div class="space-y-2" role="tabpanel">
						<p class="text-[11px] text-surface-600-400">Theme 500 tokens · opacity below</p>
						{#if themeSwatches.length}
							<div class="grid grid-cols-7 gap-1.5">
								{#each themeSwatches as swatch (swatch.name)}
									<button
										type="button"
										class="group flex flex-col items-center gap-1"
										title="{swatch.name} {swatch.hex}"
										aria-label="{swatch.name} {swatch.hex}"
										onclick={() => pickTheme(swatch.hex)}
									>
										<span
											class="size-7 rounded-base border border-surface-300-700 shadow-sm ring-offset-1 ring-offset-surface-50-950 group-hover:ring-2 group-hover:ring-primary-500"
											style:background="rgba({swatch.r},{swatch.g},{swatch.b},{alpha})"
										></span>
									</button>
								{/each}
							</div>
						{:else}
							<p class="text-xs text-surface-600-400">No theme tokens found.</p>
						{/if}
						<label class="tcp-slider mt-2 block space-y-1">
							<span class="text-[11px] text-surface-600-400">Opacity</span>
							<span class="tcp-slider-track" style:--tcp-alpha-fill={alphaGradient}>
								<input
									class="tcp-range"
									type="range"
									min="0"
									max="100"
									step="1"
									aria-label="Opacity"
									value={Math.round(alpha * 100)}
									oninput={(e) =>
										commit(parsed.r, parsed.g, parsed.b, Number(e.currentTarget.value) / 100)}
								/>
							</span>
						</label>
					</div>
				{:else}
					<div class="space-y-2.5" role="tabpanel" aria-label={label}>
						<div
							class="relative h-28 w-full cursor-crosshair touch-none rounded-base border border-surface-300-700"
							style:background={areaBg}
							role="slider"
							tabindex="0"
							aria-label="Saturation and brightness"
							aria-valuemin={0}
							aria-valuemax={100}
							aria-valuenow={Math.round(sat * 100)}
							onpointerdown={onAreaPointerDown}
							onpointermove={onAreaPointerMove}
						>
							<span
								class="pointer-events-none absolute size-3.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-surface-50 shadow-sm"
								style:left="{sat * 100}%"
								style:top="{(1 - bright) * 100}%"
								style:background={swatchSolid}
								aria-hidden="true"
							></span>
						</div>
						<label class="tcp-slider block space-y-1">
							<span class="sr-only">Hue</span>
							<span class="tcp-slider-track tcp-slider-track--hue" style:--tcp-hue-fill={hueGradient}>
								<input
									class="tcp-range"
									type="range"
									min="0"
									max="360"
									step="1"
									aria-label="Hue"
									value={Math.round(hue)}
									oninput={(e) =>
										commitHsv(Number(e.currentTarget.value), sat, bright)}
								/>
							</span>
						</label>
						<label class="tcp-slider block space-y-1">
							<span class="sr-only">Opacity</span>
							<span class="tcp-slider-track" style:--tcp-alpha-fill={alphaGradient}>
								<input
									class="tcp-range"
									type="range"
									min="0"
									max="100"
									step="1"
									aria-label="Opacity"
									value={Math.round(alpha * 100)}
									oninput={(e) =>
										commitHsv(hue, sat, bright, Number(e.currentTarget.value) / 100)}
								/>
							</span>
						</label>
						<input
							class="input w-full font-mono text-sm tabular-nums"
							type="text"
							spellcheck="false"
							aria-label="{label} hex"
							bind:value={hexDraft}
							onkeydown={(e) => {
								if (e.key === 'Enter') {
									e.preventDefault();
									commitHex(hexDraft);
								}
								if (e.key === 'Escape') {
									hexDraft = toHex8(parsed.r, parsed.g, parsed.b, alpha);
									open = false;
								}
							}}
							onblur={() => commitHex(hexDraft)}
						/>
					</div>
				{/if}
			</Popover.Content>
		</Popover.Positioner>
	</Portal>
</Popover>

<style>
	/* Checker behind the trigger swatch only (not on the range track). */
	.tcp-swatch {
		background-color: #c0c0c0;
		background-image:
			linear-gradient(45deg, #808080 25%, transparent 25%),
			linear-gradient(-45deg, #808080 25%, transparent 25%),
			linear-gradient(45deg, transparent 75%, #808080 75%),
			linear-gradient(-45deg, transparent 75%, #808080 75%);
		background-size: 8px 8px;
		background-position:
			0 0,
			0 4px,
			4px -4px,
			-4px 0;
	}

	/*
	 * Pass 2f: opacity/hue tracks use a wrapper background.
	 * Putting multi-layer gradients on the <input type=range> itself made
	 * background-size cycle and look ribbed/glitchy in WebView2.
	 */
	.tcp-slider-track {
		display: block;
		height: 0.75rem;
		border-radius: 999px;
		border: 1px solid color-mix(in oklab, var(--color-surface-300) 70%, var(--color-surface-700));
		background-color: #bdbdbd;
		background-image:
			var(--tcp-alpha-fill),
			linear-gradient(45deg, #9e9e9e 25%, transparent 25%),
			linear-gradient(-45deg, #9e9e9e 25%, transparent 25%),
			linear-gradient(45deg, transparent 75%, #9e9e9e 75%),
			linear-gradient(-45deg, transparent 75%, #9e9e9e 75%);
		background-size:
			100% 100%,
			8px 8px,
			8px 8px,
			8px 8px,
			8px 8px;
		background-position:
			0 0,
			0 0,
			0 4px,
			4px -4px,
			-4px 0;
		overflow: hidden;
	}

	.tcp-slider-track--hue {
		background-color: transparent;
		background-image: var(--tcp-hue-fill);
		background-size: 100% 100%;
		background-position: 0 0;
	}

	.tcp-range {
		display: block;
		width: 100%;
		height: 0.75rem;
		margin: 0;
		padding: 0;
		cursor: pointer;
		appearance: none;
		-webkit-appearance: none;
		background: transparent;
		border: 0;
		accent-color: var(--color-primary-500);
	}

	.tcp-range::-webkit-slider-runnable-track {
		height: 0.75rem;
		background: transparent;
		border: 0;
	}

	.tcp-range::-moz-range-track {
		height: 0.75rem;
		background: transparent;
		border: 0;
	}

	.tcp-range::-webkit-slider-thumb {
		-webkit-appearance: none;
		appearance: none;
		width: 0.875rem;
		height: 0.875rem;
		margin-top: -0.0625rem;
		border-radius: 999px;
		border: 2px solid var(--color-surface-50);
		background: var(--color-primary-500);
		box-shadow: 0 0 0 1px color-mix(in oklab, var(--color-surface-950) 35%, transparent);
		cursor: pointer;
	}

	.tcp-range::-moz-range-thumb {
		width: 0.875rem;
		height: 0.875rem;
		border-radius: 999px;
		border: 2px solid var(--color-surface-50);
		background: var(--color-primary-500);
		box-shadow: 0 0 0 1px color-mix(in oklab, var(--color-surface-950) 35%, transparent);
		cursor: pointer;
	}
</style>
