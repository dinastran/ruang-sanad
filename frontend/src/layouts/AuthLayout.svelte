<script lang="ts">
	import type { Snippet } from "svelte";
	import { AlertCircle } from "lucide-svelte";
	import Logo from "@components/Logo.svelte";
	import type { Flash } from "@lib/types";

	/**
	 * Bingkai halaman autentikasi. Desktop: panel teal tua (momen "pita gelap"
	 * dari design system) di kiri, kartu formulir di kanan. Mobile: kartu saja.
	 * Kata terakhir `headline` ditulis miring emas, pola judul Ruang Sanad.
	 */
	interface Props {
		title: string;
		subtitle?: string;
		pageTitle?: string;
		headline: string;
		subheadline: string;
		flash?: Flash;
		children: Snippet;
	}

	let { title, subtitle, pageTitle, headline, subheadline, flash, children }: Props = $props();

	let headlineParts = $derived.by(() => {
		const words = headline.trim().split(/\s+/);
		const last = words.pop() ?? "";
		return { lead: words.join(" "), accent: last };
	});
</script>

<svelte:head>
	<title>{pageTitle ?? title} - Ruang Sanad</title>
</svelte:head>

<section class="flex min-h-screen bg-neutral-50 dark:bg-neutral-950">
	<div class="relative hidden overflow-hidden bg-neutral-800 lg:flex lg:w-[46%] xl:w-1/2">
		<div class="relative z-10 flex w-full flex-col justify-between p-12 xl:p-16">
			<div class="auth-rise flex items-center gap-3" style="--d: 0ms">
				<span class="flex h-14 w-14 items-center justify-center rounded-2xl bg-neutral-50 ring-1 ring-gold-300/50">
					<Logo size={44} />
				</span>
				<span class="font-display text-2xl font-semibold text-neutral-50">Ruang <em class="font-medium text-gold-300">Sanad</em></span>
			</div>

			<div class="max-w-lg">
				<h1 class="auth-rise text-[clamp(2.5rem,4vw,3.6rem)] leading-[1.08] text-neutral-50" style="--d: 80ms">
					{headlineParts.lead}
					<em class="font-medium text-gold-300">{headlineParts.accent}</em>
				</h1>
				<div class="ornament auth-rise my-7 max-w-[220px] text-gold-300" style="--d: 160ms" aria-hidden="true">
					<span class="block h-2 w-2 rotate-45 bg-gold-300"></span>
				</div>
				<p class="auth-rise text-lg leading-relaxed text-[#bfd0cc]" style="--d: 220ms">{subheadline}</p>
			</div>

			<p class="auth-rise font-display text-lg italic text-gold-300" style="--d: 300ms">
				Tahsin Al-Qur'an bersanad, aman dan tanpa menghakimi.
			</p>
		</div>
	</div>

	<div class="flex w-full items-center justify-center px-5 py-10 sm:px-8 lg:w-[54%] lg:p-12 xl:w-1/2">
		<div class="w-full max-w-[420px]">
			<div class="mb-8 flex flex-col items-center gap-3 lg:hidden">
				<span class="flex h-16 w-16 items-center justify-center rounded-2xl bg-white ring-1 ring-gold-500/30 dark:bg-neutral-50">
					<Logo size={50} />
				</span>
				<span class="font-display text-xl font-semibold text-neutral-900 dark:text-neutral-50">Ruang <em class="font-medium text-gold-600 dark:text-gold-300">Sanad</em></span>
			</div>

			<div class="auth-rise rounded-3xl border border-neutral-200 bg-white p-7 shadow-soft sm:p-9 dark:border-white/[0.07] dark:bg-neutral-900" style="--d: 120ms">
				<div class="mb-7">
					<h2 class="text-[28px] leading-tight text-neutral-900 dark:text-neutral-50">{title}</h2>
					{#if subtitle}
						<p class="mt-1.5 text-[15px] text-neutral-600 dark:text-neutral-300">{subtitle}</p>
					{/if}
				</div>

				{#if flash?.error}
					<div role="alert" class="mb-6 flex items-start gap-3 rounded-xl border border-red-500/25 bg-red-500/[0.07] p-4">
						<AlertCircle class="mt-0.5 h-5 w-5 shrink-0 text-red-700 dark:text-red-300" />
						<span class="text-sm text-red-800 dark:text-red-200">{flash.error}</span>
					</div>
				{/if}

				{@render children()}
			</div>
		</div>
	</div>
</section>

<style>
	.auth-rise {
		animation: rise 560ms cubic-bezier(0.22, 0.61, 0.36, 1) backwards;
		animation-delay: var(--d, 0ms);
	}
</style>
