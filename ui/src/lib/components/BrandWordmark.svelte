<script lang="ts">
	/** Wreck / Scope halves follow primary / secondary. */
	let { class: className = '' }: { class?: string } = $props();
</script>

<strong
	class="brand-wordmark m-0 block text-[length:inherit] font-extrabold tracking-[inherit] leading-[1.1] uppercase {className}"
	aria-label="WreckScope"
	><span class="brand-wreck">Wreck</span><span class="brand-scope">Scope</span></strong
>

<style>
	/* Dark uses 500s; 300s wash both halves toward the same cyan. */
	.brand-wreck {
		color: light-dark(var(--color-primary-700), var(--color-primary-500));
	}
	.brand-scope {
		color: light-dark(var(--color-secondary-800), var(--color-secondary-500));
	}
</style>
