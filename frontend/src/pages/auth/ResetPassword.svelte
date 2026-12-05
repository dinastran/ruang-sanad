<script lang="ts">
    import { router, inertia } from "@inertiajs/svelte";
    import { Lock, Eye, EyeOff, CheckCircle } from "lucide-svelte";
    import AuthLayout from "@layouts/AuthLayout.svelte";
    import { authInput, authLabel, authIcon, authPrimary, authLink } from "@lib/authUi";
    import type { Flash } from "@lib/types";

    interface Props {
        flash?: Flash;
        token?: string;
    }

    let { flash, token }: Props = $props();

    let form = $state({ password: "", password_confirmation: "" });
    let isLoading = $state(false);
    let showPassword = $state(false);
    let mismatch = $state("");

    function submitForm(e: Event) {
        e.preventDefault();
        if (form.password !== form.password_confirmation) {
            mismatch = "Konfirmasi kata sandi belum sama. Ketik ulang kata sandi yang sama di kedua kolom.";
            return;
        }
        mismatch = "";
        isLoading = true;
        router.post(`/reset-password/${token}`, form, {
            onFinish: () => {
                isLoading = false;
            },
        });
    }
</script>

<AuthLayout
    title="Kata sandi baru"
    pageTitle="Reset Kata Sandi"
    subtitle="Buat kata sandi baru untuk akun Anda."
    headline="Satu langkah lagi"
    subheadline="Setelah disimpan, masuk kembali dengan kata sandi baru Anda."
    {flash}
>
    {#if flash?.success}
        <div role="status" class="mb-6 flex items-start gap-3 rounded-xl border border-green-600/25 bg-green-500/[0.08] p-4">
            <CheckCircle class="mt-0.5 h-5 w-5 shrink-0 text-green-700 dark:text-green-300" />
            <span class="text-sm text-green-800 dark:text-green-200">{flash.success}</span>
        </div>
    {/if}

    <form class="space-y-5" onsubmit={submitForm}>
        <div class="space-y-2">
            <label for="password" class={authLabel}>Kata sandi baru</label>
            <div class="relative">
                <div class="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-4">
                    <Lock class={authIcon} />
                </div>
                <input bind:value={form.password} required minlength="8" type={showPassword ? "text" : "password"} name="password" id="password" autocomplete="new-password" aria-describedby="password-hint" class="{authInput} pr-12" />
                <button
                    type="button"
                    onclick={() => (showPassword = !showPassword)}
                    aria-label={showPassword ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"}
                    class="absolute inset-y-0 right-0 flex w-12 items-center justify-center text-neutral-500 transition-colors hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-neutral-100"
                >
                    {#if showPassword}<EyeOff class="h-5 w-5" />{:else}<Eye class="h-5 w-5" />{/if}
                </button>
            </div>
            <p id="password-hint" class="text-xs text-neutral-600 dark:text-neutral-300">Minimal 8 karakter.</p>
        </div>

        <div class="space-y-2">
            <label for="password_confirmation" class={authLabel}>Ulangi kata sandi baru</label>
            <div class="relative">
                <div class="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-4">
                    <Lock class={authIcon} />
                </div>
                <input bind:value={form.password_confirmation} required minlength="8" type={showPassword ? "text" : "password"} name="password_confirmation" id="password_confirmation" autocomplete="new-password" aria-invalid={mismatch ? "true" : undefined} aria-describedby={mismatch ? "mismatch" : undefined} class={authInput} />
            </div>
            {#if mismatch}<p id="mismatch" role="alert" class="text-xs text-red-700 dark:text-red-300">{mismatch}</p>{/if}
        </div>

        <button type="submit" disabled={isLoading} class={authPrimary}>
            {isLoading ? "Menyimpan..." : "Simpan kata sandi"}
        </button>
    </form>

    <p class="mt-7 text-center text-sm">
        <a href="/login" use:inertia class="inline-flex min-h-11 items-center {authLink}">Kembali ke halaman masuk</a>
    </p>
</AuthLayout>
