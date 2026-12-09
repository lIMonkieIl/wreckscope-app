<script lang="ts">
  import FieldHelp from "#lib/components/FieldHelp.svelte";
  import SettingMaturityBadge from "#lib/components/SettingMaturityBadge.svelte";
  import type { SettingMaturity } from "#lib/components/settingMaturity";
  let {
    label,
    help,
    unit,
    min,
    max,
    value = $bindable(),
    invalid = false,
    maturity,
  }: {
    label: string;
    help: string;
    unit: string;
    min: number;
    max: number;
    value: number;
    invalid?: boolean;
    maturity?: SettingMaturity;
  } = $props();
  const id = $props.id();
</script>

<label
  class="-mx-2 block min-w-0 cursor-pointer rounded-base px-2 py-1 transition-colors hover:bg-surface-300-700">
  <div class="mb-1 flex min-h-6 items-center gap-1.5">
    <span class="text-sm leading-none font-semibold">{label}</span>
    <span data-setting-help class="relative z-10 inline-flex">
      <FieldHelp {label} text={help} />
    </span>
    <SettingMaturityBadge {maturity} />
  </div>
  <div class="relative min-w-0" data-setting-control>
    <input
      {id}
      class="input w-full min-w-0 appearance-none pr-12 tabular-nums [&::-webkit-inner-spin-button]:m-0 [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:m-0 [&::-webkit-outer-spin-button]:appearance-none"
      type="number"
      {min}
      {max}
      step="any"
      required
      aria-label={label}
      aria-invalid={invalid || undefined}
      aria-describedby={id + "-help"}
      bind:value />
    <span
      aria-hidden="true"
      class="pointer-events-none absolute inset-y-0 right-0 flex w-11 items-center justify-center text-xs text-surface-600-400">
      {unit}
    </span>
  </div>
  <p id={id + "-help"} class="sr-only">{help}</p>
</label>
