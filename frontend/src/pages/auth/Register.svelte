<script lang="ts">
    import { router, inertia } from "@inertiajs/svelte";
    import { Lock, Mail, User, Eye, EyeOff, KeyRound } from "lucide-svelte";
    import AuthLayout from "@layouts/AuthLayout.svelte";
    import { authInput, authLabel, authIcon, authPrimary, authSecondary, authLink } from "@lib/authUi";
    import type { Flash } from "@lib/types";

    let form = $state({
        name: "",
        email: "",
        password: "",
        password_confirmation: "",
    });

    let isLoading = $state(false);
    let showPassword = $state(false);
    let passwordError = $state("");

    interface Props {
        flash?: Flash;
    }

    let { flash }: Props = $props();

    function generatePassword() {
        const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ123456789!@#_";
        let password = "";
        for (let i = 0; i < 12; i++) {
            password += chars.charAt(Math.floor(Math.random() * chars.length));
        }
        form.password = password;
        form.password_confirmation = password;
        showPassword = true;
    }

    function submitForm(e: Event) {
        e.preventDefault();

        if (form.password !== form.password_confirmation) {
            passwordError = "Kata sandi tidak cocok";
            return;
        }
        passwordError = "";
        isLoading = true;

        router.post("/register", form, {
            onFinish: () => {
                setTimeout(() => {
                    isLoading = false;
                }, 500);
            },
        });
    }
</script>

<AuthLayout
    title="Daftar"
    subtitle="Buat akun untuk mengakses Ruang Sanad"
    headline="Bergabung dengan Ruang Sanad"
    subheadline="Kelola pendaftaran, pembagian kelas, jadwal, dan keuangan mahasantri dalam satu sistem terintegrasi."
    {flash}
>
    <a
        href="/auth/google"
        class={authSecondary}
    >
        <svg class="h-5 w-5" viewBox="0 0 24 24">
            <path d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92c-.26 1.37-1.04 2.53-2.21 3.31v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.09z" fill="#4285F4"/>
            <path d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" fill="#34A853"/>
            <path d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" fill="#FBBC05"/>
            <path d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" fill="#EA4335"/>
        </svg>
        Daftar dengan Google
    </a>

    <div class="relative my-6">
        <div class="absolute inset-0 flex items-center">
            <div class="w-full border-t border-neutral-200/80 dark:border-white/[0.04]"></div>
        </div>
        <div class="relative flex justify-center">
            <span class="px-4 text-sm text-neutral-500 bg-white dark:bg-neutral-925">atau daftar dengan email</span>
        </div>
    </div>

    <form class="space-y-4" onsubmit={submitForm}>
        <div class="space-y-2">
            <label for="name" class={authLabel}>Nama Lengkap</label>
            <div class="relative">
                <div class="absolute inset-y-0 left-0 pl-4 flex items-center pointer-events-none">
                    <User class={authIcon} />
                </div>
                <input
                    bind:value={form.name}
                    required
                    type="text"
                    name="name"
                    id="name"
                    class={authInput}
                    placeholder="Nama lengkap Anda"
                />
            </div>
        </div>

        <div class="space-y-2">
            <label for="email" class={authLabel}>Email</label>
            <div class="relative">
                <div class="absolute inset-y-0 left-0 pl-4 flex items-center pointer-events-none">
                    <Mail class={authIcon} />
                </div>
                <input
                    bind:value={form.email}
                    required
                    type="email"
                    name="email"
                    id="email"
                    class={authInput}
                    placeholder="nama@email.com"
                />
            </div>
        </div>

        <div class="space-y-2">
            <label for="password" class={authLabel}>Kata Sandi</label>
            <div class="relative">
                <div class="absolute inset-y-0 left-0 pl-4 flex items-center pointer-events-none">
                    <Lock class={authIcon} />
                </div>
                <input
                    bind:value={form.password}
                    required
                    type={showPassword ? 'text' : 'password'}
                    name="password"
                    id="password"
                    placeholder="••••••••"
                    class="{authInput} pr-12"
                />
                <button
                    type="button"
                    onclick={() => showPassword = !showPassword}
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
            <button
                type="button"
                onclick={generatePassword}
                class="inline-flex min-h-9 items-center gap-1.5 text-xs {authLink}"
            >
                <KeyRound class="h-3.5 w-3.5" />
                Buat kata sandi otomatis
            </button>
        </div>

        <div class="space-y-2">
            <label for="confirm-password" class={authLabel}>Konfirmasi Kata Sandi</label>
            <div class="relative">
                <div class="absolute inset-y-0 left-0 pl-4 flex items-center pointer-events-none">
                    <Lock class={authIcon} />
                </div>
                <input
                    bind:value={form.password_confirmation}
                    required
                    type={showPassword ? 'text' : 'password'}
                    name="confirm-password"
                    id="confirm-password"
                    placeholder="••••••••"
                    class={authInput}
                />
            </div>
            {#if passwordError}
                <p role="alert" class="text-xs text-red-700 dark:text-red-300">{passwordError}</p>
            {/if}
        </div>

        <button
            type="submit"
            disabled={isLoading}
            class="{authPrimary} mt-6"
        >
            {#if isLoading}
                <svg class="animate-spin h-5 w-5" viewBox="0 0 24 24">
                    <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" fill="none"></circle>
                    <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
                </svg>
                Membuat akun...
            {:else}
                Buat akun
            {/if}
        </button>
    </form>

    <p class="mt-7 text-center text-sm text-neutral-600 dark:text-neutral-300">
        Sudah punya akun?
        <a href="/login" use:inertia class={authLink}>Masuk</a>
    </p>
</AuthLayout>