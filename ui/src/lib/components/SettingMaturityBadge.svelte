<script lang="ts">
	import {
		settingMaturityDotClass,
		settingMaturityHint,
		settingMaturityLabel,
		settingMaturityTagClass,
		type SettingMaturity,
		type SettingMaturityVariant,
	} from './settingMaturity';

	let {
		maturity,
		/** Section headers: full New/Beta/WIP text. Nested/sub: colour dot only. */
		variant = 'dot',
	}: {
		maturity?: SettingMaturity;
		variant?: SettingMaturityVariant;
	} = $props();
</script>

{#if maturity}
	{#if variant === 'tag'}
		<span
			class="inline-flex shrink-0 items-center rounded-sm border px-1 py-px text-[0.65rem] font-semibold tracking-wide uppercase {settingMaturityTagClass[
				maturity
			]}"
			title={settingMaturityHint[maturity]}
			>{settingMaturityLabel[maturity]}</span
		>
	{:else}
		<span
			class="inline-flex size-1.5 shrink-0 rounded-full {settingMaturityDotClass[maturity]}"
			title="{settingMaturityLabel[maturity]} — {settingMaturityHint[maturity]}"
			role="img"
			aria-label="{settingMaturityLabel[maturity]}: {settingMaturityHint[maturity]}"
		></span>
	{/if}
{/if}
