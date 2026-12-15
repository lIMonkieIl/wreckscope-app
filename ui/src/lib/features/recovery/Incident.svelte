<script lang="ts">
  import { displaySpeed } from "./speed";
  import { completedLaps } from "./laps";
  import type { RecoveryCar, SpeedUnit } from "./telemetry";
  let {
    car,
    select,
    dismiss,
    speedUnit,
  }: {
    car: RecoveryCar;
    select: () => void;
    dismiss: () => void;
    speedUnit: SpeedUnit;
  } = $props();
  let checking = $derived(car.reason === "Checking sustained recovery");
  let urgent = $derived(car.state === "alert");
  let duration = $derived(
    Math.max(
      0,
      Math.floor(
        (Date.parse(car.updated) -
          Date.parse(car.incidentSince ?? car.updated)) /
          1000,
      ),
    ) || 0,
  );
  let title = $derived(
    checking
      ? "Moving again · confirming"
      : /overturn|rollover|upside/i.test(car.reason)
        ? "On its roof"
        : /damage|deceleration/i.test(car.reason)
          ? "Crashed and stopped"
          : /orientation|sideways|tilt/i.test(car.reason)
            ? "Possibly stuck on its side"
            : "Not moving",
  );
</script>

<div
  class="incident-entry card grid grid-cols-[minmax(0,1fr)_auto] items-stretch gap-0 overflow-hidden p-0"
  class:urgent>
  <button
    type="button"
    class="incident-brief grid min-w-0 cursor-pointer gap-0.5 wrap-anywhere px-2.5 py-2 text-start text-xs leading-[1.35]"
    aria-label={"Select " + car.name + " on the map"}
    onclick={select}>
    <span
      class="incident-heading flex flex-wrap items-center justify-between gap-2 wrap-anywhere">
      <strong>{car.name}</strong><span
        class="brief-status text-[0.65rem] font-bold uppercase">
        {checking ? "Checking recovery" : urgent ? "Needs help" : "Check car"}
      </span>
    </span>
    <span>{title} · {duration}s active</span>
    <span class="incident-meta text-surface-700-300">
      {car.place ? "P" + car.place : "Car #" + (car.slot + 1)}{completedLaps(car.lap) > 0
        ? " · Lap " + completedLaps(car.lap)
        : ""} ·
      {displaySpeed(car.speed, speedUnit)}
      {speedUnit} · {car.health}% health
    </span>
  </button>
  {#if car.incidentId}<button
      type="button"
      class="brief-dismiss min-h-11 cursor-pointer px-2 text-[0.7rem] font-bold max-sm:px-1.5"
      aria-label={"Mark " + car.name + " unrecoverable"}
      onclick={dismiss}>
      Unrecoverable
    </button>{/if}
</div>

<style>
  /* Glass border / accent tint — theme tokens Tailwind can't replace 1:1. */
  .incident-entry {
    --accent: var(--color-warning-500);
    --glass-surface: light-dark(
      var(--color-surface-50),
      var(--color-surface-950)
    );
    border: var(--default-border-width) solid
      color-mix(in srgb, var(--accent) 45%, transparent);
    border-inline-start: var(--default-border-width) solid var(--accent);
    border-radius: min(var(--radius-container), 0.45rem);
    background: color-mix(
      in srgb,
      var(--accent) 12%,
      color-mix(in srgb, var(--glass-surface) 94%, transparent)
    );
    backdrop-filter: blur(10px);
    box-shadow: 0 4px 16px #0002;
    animation: incident-in 180ms ease-out;
  }
  @keyframes incident-in {
    from {
      opacity: 0;
      translate: 0 0.35rem;
    }
    to {
      opacity: 1;
      translate: 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .incident-entry {
      animation: none;
    }
  }
  .incident-entry.urgent {
    --accent: var(--color-error-500);
  }
  .brief-status {
    color: light-dark(var(--color-warning-800), var(--color-warning-300));
  }
  .urgent .brief-status {
    color: light-dark(var(--color-error-800), var(--color-error-300));
  }
  .brief-dismiss {
    color: light-dark(var(--color-surface-950), var(--color-surface-50));
    border-inline-start: var(--default-border-width) solid
      color-mix(in srgb, var(--accent) 45%, transparent);
    background: color-mix(in srgb, var(--accent) 14%, transparent);
  }
  .brief-dismiss:hover {
    background: color-mix(in srgb, var(--accent) 24%, transparent);
  }
  :is(.incident-brief, .brief-dismiss):focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
</style>
