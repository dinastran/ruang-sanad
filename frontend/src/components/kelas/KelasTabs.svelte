<script lang="ts">
	import { inertia } from "@inertiajs/svelte";

	let { aktif }: { aktif: "daftar" | "guru" } = $props();

	const tabs = [
		{ id: "daftar", label: "Daftar Kelas", href: "/app/kelas" },
		{ id: "guru", label: "Per Guru", href: "/app/kelas/per-guru" },
	] as const;
</script>

<nav class="-mb-px flex gap-1" aria-label="Tampilan kelas">
	{#each tabs as tab (tab.id)}
		<a
			href={tab.href}
			use:inertia
			aria-current={tab.id === aktif ? "page" : undefined}
			class="inline-flex min-h-11 items-center border-b-2 px-3 text-sm font-semibold transition-colors {tab.id === aktif
				? 'border-brand-600 text-brand-800 dark:border-brand-400 dark:text-brand-300'
				: 'border-transparent text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-neutral-100'}"
		>
			{tab.label}
		</a>
	{/each}
</nav>
