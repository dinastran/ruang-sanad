<script lang="ts">
    import { router, inertia } from "@inertiajs/svelte";
    import { Lock, Mail, Eye, EyeOff } from "lucide-svelte";
    import AuthLayout from "@layouts/AuthLayout.svelte";
    import type { Flash } from "@lib/types";

    let form = $state({
        email: "",
        password: "",
    });

    let isLoading = $state(false);
    let showPassword = $state(false);

    interface Props {
        flash?: Flash;
    }

    let { flash }: Props = $props();

    function submitForm(e: Event) {
        e.preventDefault();
        isLoading = true;
        router.post(
            "/login",
            { email: form.email, password: form.password },
            {
                onFinish: () => {
                    setTimeout(() => {
                        isLoading = false;
                    }, 500);
                },
            },
        );
    }
</script>

<AuthLayout
    title="Masuk"
    subtitle="Gunakan akun yang terdaftar di Ruang Sanad."
    headline="Selamat datang kembali"
    subheadline="Masuk untuk mengelola pendaftaran, pembagian kelas, jadwal, dan laporan mahasantri Ruang Sanad."
    {flash}
>
    <a
        href="/auth/google"
        class="flex min-h-12 w-full items-center justify-center gap-3 rounded-full border border-neutral-300 bg-white px-4 font-medium text-neutral-800 transition-colors duration-200 hover:border-gold-500 dark:border-white/[0.12] dark:bg-neutral-850 dark:text-neutral-100 dark:hover:border-gold-500"
    >
        <svg class="h-5 w-5" viewBox="0 0 24 24">
            <path
                d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92c-.26 1.37-1.04 2.53-2.21 3.31v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.09z"
                fill="#4285F4"
            />
            <path
                d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z"
                fill="#34A853"
            />
            <path
                d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z"
                fill="#FBBC05"
            />
            <path
                d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z"
                fill="#EA4335"
            />
        </svg>
        Lanjutkan dengan Google
    </a>

    <div class="my-7 flex items-center gap-4 text-sm text-neutral-500 dark:text-neutral-400">
        <span class="h-px flex-1 bg-neutral-200 dark:bg-white/[0.08]"></span>
        atau dengan email
        <span class="h-px flex-1 bg-neutral-200 dark:bg-white/[0.08]"></span>
    </div>

    <form class="space-y-5" onsubmit={submitForm}>
        <div class="space-y-2">
            <label
                for="email"
                class="block text-sm font-medium text-neutral-800 dark:text-neutral-200"
            >Email</label>
            <div class="relative">
                <div class="absolute inset-y-0 left-0 pl-4 flex items-center pointer-events-none">
                    <Mail class="w-5 h-5 text-neutral-500 dark:text-neutral-400" />
                </div>
                <input
                    bind:value={form.email}
                    required
                    type="email"
                    name="email"
                    id="email"
                    class="min-h-12 w-full rounded-lg border border-neutral-400/70 bg-white pl-12 pr-4 text-neutral-900 placeholder-neutral-500 transition-[border-color,box-shadow] duration-200 focus:border-gold-500 focus:outline-none focus:ring-[3px] focus:ring-gold-500/30 dark:border-white/[0.16] dark:bg-neutral-950 dark:text-neutral-50 dark:placeholder-neutral-400"
                    placeholder="nama@email.com"
                />
            </div>
        </div>

        <div class="space-y-2">
            <label
                for="password"
                class="block text-sm font-medium text-neutral-800 dark:text-neutral-200"
            >Kata Sandi</label>
            <div class="relative">
                <div class="absolute inset-y-0 left-0 pl-4 flex items-center pointer-events-none">
                    <Lock class="w-5 h-5 text-neutral-500 dark:text-neutral-400" />
                </div>
                <input
                    bind:value={form.password}
                    required
                    type={showPassword ? "text" : "password"}
                    name="password"
                    id="password"
                    placeholder="••••••••"
                    class="min-h-12 w-full rounded-lg border border-neutral-400/70 bg-white pl-12 pr-12 text-neutral-900 placeholder-neutral-500 transition-[border-color,box-shadow] duration-200 focus:border-gold-500 focus:outline-none focus:ring-[3px] focus:ring-gold-500/30 dark:border-white/[0.16] dark:bg-neutral-950 dark:text-neutral-50 dark:placeholder-neutral-400"
                />
                <button
                    type="button"
                    onclick={() => (showPassword = !showPassword)}
                    aria-label={showPassword ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"}
                    class="absolute inset-y-0 right-0 flex w-12 items-center justify-center text-neutral-500 transition-colors hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-neutral-100"
                >
                    {#if showPassword}
                        <EyeOff class="w-5 h-5" />
                    {:else}
                        <Eye class="w-5 h-5" />
                    {/if}
                </button>
            </div>
        </div>

        <div class="flex justify-end">
            <a
                href="/forgot-password"
                use:inertia
                class="text-sm font-medium text-neutral-800 underline decoration-gold-500 underline-offset-4 hover:text-gold-700 dark:text-neutral-100 dark:hover:text-gold-300 transition-colors"
            >
                Lupa kata sandi?
            </a>
        </div>

        <button
            type="submit"
            disabled={isLoading}
            class="flex min-h-12 w-full items-center justify-center gap-2 rounded-full bg-brand-700 px-4 font-semibold text-white shadow-button transition-[background-color,transform] duration-200 hover:bg-brand-800 active:translate-y-px active:scale-[.985] disabled:cursor-not-allowed disabled:opacity-60 dark:bg-gold-500 dark:text-neutral-950 dark:shadow-none dark:hover:bg-gold-400"
        >
            {#if isLoading}
                <svg class="animate-spin h-5 w-5" viewBox="0 0 24 24">
                    <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" fill="none"></circle>
                    <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
                </svg>
                Memproses...
            {:else}
                Masuk
            {/if}
        </button>
    </form>

    <p class="mt-7 text-center text-sm text-neutral-600 dark:text-neutral-300">
        Belum punya akun?
        <a
            href="/register"
            use:inertia
            class="font-semibold text-neutral-900 underline decoration-gold-500 underline-offset-4 hover:text-gold-700 dark:text-neutral-50 dark:hover:text-gold-300 transition-colors"
        >
            Daftar di sini
        </a>
    </p>
</AuthLayout>