<script lang="ts">
    import { router, inertia } from "@inertiajs/svelte";
    import { Mail, ArrowLeft, CheckCircle } from "lucide-svelte";
    import AuthLayout from "@layouts/AuthLayout.svelte";
    import { authInput, authLabel, authIcon, authPrimary, authLink } from "@lib/authUi";
    import type { Flash } from "@lib/types";

    interface Props {
        flash?: Flash;
    }

    let { flash }: Props = $props();

    let form = $state({ email: "" });
    let isLoading = $state(false);

    function submitForm(e: Event) {
        e.preventDefault();
        isLoading = true;
        router.post("/forgot-password", form, {
            onFinish: () => {
                isLoading = false;
            },
        });
    }
</script>

<AuthLayout
    title="Lupa kata sandi"
    pageTitle="Lupa Kata Sandi"
    subtitle="Masukkan email akun Anda. Kami kirimkan tautan untuk membuat kata sandi baru."
    headline="Atur ulang dengan tenang"
    subheadline="Tautan reset dikirim ke email yang terdaftar. Periksa juga folder spam bila belum masuk dalam beberapa menit."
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
            <label for="email" class={authLabel}>Email</label>
            <div class="relative">
                <div class="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-4">
                    <Mail class={authIcon} />
                </div>
                <input bind:value={form.email} required type="email" name="email" id="email" autocomplete="email" class={authInput} placeholder="nama@email.com" />
            </div>
        </div>

        <button type="submit" disabled={isLoading} class={authPrimary}>
            {isLoading ? "Mengirim..." : "Kirim tautan reset"}
        </button>
    </form>

    <p class="mt-7 text-center text-sm">
        <a href="/login" use:inertia class="inline-flex min-h-11 items-center gap-2 {authLink}">
            <ArrowLeft class="h-4 w-4" />
            Kembali ke halaman masuk
        </a>
    </p>
</AuthLayout>
