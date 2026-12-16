<script lang="ts">
  import FieldHelp from "#lib/components/FieldHelp.svelte";
  import SettingMaturityBadge from "#lib/components/SettingMaturityBadge.svelte";
  import ControlIcon from "#lib/components/ControlIcon.svelte";
  import type { SettingMaturity } from "#lib/components/settingMaturity";

  let {
    label,
    description = "",
    checked = $bindable(),
    disabled = false,
    maturity,
    onChange,
    onReset,
    showReset = false,
    /** Nested card row: quieter label, tighter padding. */
    nested = false,
    /** When false, keep nested FieldHelp closed (parent overlay shutting down). */
    parentOpen = true,
  }: {
    label: string;
    /** Tip text; omit to hide FieldHelp (compact surfaces / nested popovers). */
    description?: string;
    checked: boolean;
    disabled?: boolean;
    maturity?: SettingMaturity;
    onChange?: (value: boolean) => void;
    /** Per-setting reset (icon beside the name) — only when showReset. */
    onReset?: () => void;
    showReset?: boolean;
    nested?: boolean;
    parentOpen?: boolean;
  } = $props();
  const id = $props.id();
  const helpId = id + "-help";
</script>

<!-- Tip stays outside <label>; wrapping FieldHelp in the switch label made row
     clicks activate the help trigger instead of flipping the control. -->
<div
  class="flex items-center gap-2 rounded-base transition-colors hover:bg-surface-300-700/60 has-disabled:opacity-60 {nested
    ? 'min-h-9 px-1.5 py-0.5'
    : '-mx-2 min-h-10 px-2'} {disabled
    ? 'cursor-not-allowed'
    : ''}">
  <div class="flex min-w-0 flex-1 items-center gap-1.5">
    <label
      for={id}
      class="truncate leading-none {nested
        ? 'text-xs font-medium text-surface-700-200'
        : 'text-sm font-semibold'} {disabled
        ? 'cursor-not-allowed'
        : 'cursor-pointer'}">
      {label}
    </label>
    {#if onReset && showReset}
      <button
        type="button"
        class="btn-icon preset-ghost size-6 shrink-0"
        aria-label="Reset {label}"
        title="Reset {label}"
        disabled={disabled}
        onclick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          onReset();
        }}>
        <ControlIcon name="reset" />
      </button>
    {/if}
    {#if description}
      <span data-setting-help class="relative z-10 inline-flex shrink-0">
        <FieldHelp {label} text={description} {parentOpen} />
      </span>
    {/if}
    <SettingMaturityBadge {maturity} variant="dot" />
    <label
      for={id}
      class="min-h-10 min-w-0 flex-1 {disabled ? 'cursor-not-allowed' : 'cursor-pointer'}"
      aria-hidden="true"></label>
  </div>
  <label
    for={id}
    class="relative shrink-0 {disabled ? 'cursor-not-allowed' : 'cursor-pointer'}"
    data-setting-control>
    <input
      {id}
      class="peer sr-only"
      type="checkbox"
      role="switch"
      aria-label={label}
      aria-describedby={description ? helpId : undefined}
      {checked}
      onchange={(event) => {
        const next = event.currentTarget.checked;
        if (!onChange) {
          checked = next;
          return;
        }
        event.currentTarget.checked = checked;
        onChange(next);
      }}
      {disabled} />
    <span
      aria-hidden="true"
      class="block h-6 w-11 rounded-full bg-surface-400-600 peer-checked:bg-primary-600 peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary-500 peer-disabled:opacity-50"
    ></span>
    <span
      aria-hidden="true"
      class="absolute top-1 left-1 size-4 rounded-full bg-white transition-transform peer-checked:translate-x-5 motion-reduce:transition-none"
    ></span>
  </label>
  {#if description}
    <span id={helpId} class="sr-only">{description}</span>
  {/if}
</div>
