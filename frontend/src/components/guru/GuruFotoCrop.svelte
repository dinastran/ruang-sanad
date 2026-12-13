<script lang="ts">
	import { onMount } from "svelte";
	import { fly } from "svelte/transition";
	import { ZoomIn, ZoomOut, RotateCcw } from "lucide-svelte";

	// Pemotong foto. Bawaannya untuk foto profil guru: persegi 1:1, JPEG maks
	// 640×640 px. Rasio lain (mis. pas foto ijazah 3:4) lewat prop `rasio`
	// (lebar/tinggi) dan `lebarMaks`. Geser untuk mengatur posisi, zoom lewat
	// slider, scroll, atau cubit dua jari.
	interface Props {
		file: File;
		onconfirm: (hasil: Blob) => void;
		oncancel: () => void;
		busy?: boolean;
		rasio?: number;
		lebarMaks?: number;
		// Lebar minimal hasil (px). Bila area crop lebih kecil, simpan ditolak.
		lebarMin?: number;
		judul?: string;
		keterangan?: string;
		labelSimpan?: string;
	}
	let {
		file,
		onconfirm,
		oncancel,
		busy = false,
		rasio = 1,
		lebarMaks = 640,
		lebarMin = 0,
		judul = "Atur foto profil",
		keterangan = "Geser foto dan atur zoom sampai wajah pas di bingkai.",
		labelSimpan = "Simpan foto",
	}: Props = $props();

	const ZOOM_MAKS = 4;

	let src = $state("");
	let img: HTMLImageElement | undefined = $state();
	let natW = $state(0);
	let natH = $state(0);
	let gagal = $state(false);
	let frameW = $state(0);
	let frame: HTMLDivElement | undefined = $state();

	let zoom = $state(1);
	let ox = $state(0);
	let oy = $state(0);

	const frameH = $derived(frameW / rasio);
	// Skala "cover": foto pas menutup seluruh bingkai.
	const dasar = $derived(natW && natH && frameW ? Math.max(frameW / natW, frameH / natH) : 0);
	const skala = $derived(dasar * zoom);
	const dispW = $derived(natW * skala);
	const dispH = $derived(natH * skala);
	const siap = $derived(dasar > 0 && !gagal);
	const kecil = $derived(siap && lebarMin > 0 && Math.round(frameW / skala) < lebarMin);

	onMount(() => {
		src = URL.createObjectURL(file);
		frame?.focus();
		return () => URL.revokeObjectURL(src);
	});

	function muat() {
		if (!img) return;
		natW = img.naturalWidth;
		natH = img.naturalHeight;
		if (!natW || !natH) gagal = true;
	}

	function batasi(x: number, y: number, z = zoom) {
		const s = dasar * z;
		const maxX = Math.max(0, (natW * s - frameW) / 2);
		const maxY = Math.max(0, (natH * s - frameH) / 2);
		ox = Math.min(maxX, Math.max(-maxX, x));
		oy = Math.min(maxY, Math.max(-maxY, y));
	}

	function setZoom(z: number) {
		const baru = Math.min(ZOOM_MAKS, Math.max(1, z));
		// Pertahankan titik tengah bingkai saat zoom.
		const r = baru / zoom;
		zoom = baru;
		batasi(ox * r, oy * r, baru);
	}

	// Jaga posisi tetap valid bila ukuran bingkai berubah (rotasi layar).
	$effect(() => {
		if (frameW && dasar) batasi(ox, oy);
	});

	const pointers = new Map<number, { x: number; y: number }>();
	let jarakAwal = 0;
	let zoomAwal = 1;

	function jarak() {
		const [a, b] = [...pointers.values()];
		return Math.hypot(a.x - b.x, a.y - b.y);
	}

	function down(e: PointerEvent) {
		if (!siap) return;
		frame?.setPointerCapture(e.pointerId);
		pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
		if (pointers.size === 2) {
			jarakAwal = jarak();
			zoomAwal = zoom;
		}
	}

	function move(e: PointerEvent) {
		const p = pointers.get(e.pointerId);
		if (!p) return;
		const dx = e.clientX - p.x;
		const dy = e.clientY - p.y;
		pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
		if (pointers.size >= 2) {
			if (jarakAwal > 0) setZoom(zoomAwal * (jarak() / jarakAwal));
		} else {
			batasi(ox + dx, oy + dy);
		}
	}

	function up(e: PointerEvent) {
		pointers.delete(e.pointerId);
		if (pointers.size < 2) jarakAwal = 0;
	}

	function wheel(e: WheelEvent) {
		if (!siap) return;
		e.preventDefault();
		setZoom(zoom * Math.exp(-e.deltaY * 0.0015));
	}

	function key(e: KeyboardEvent) {
		if (e.key === "Escape") {
			e.preventDefault();
			if (busy) return;
			oncancel();
			return;
		}
		if (!siap || e.target !== frame) return;
		const step = e.shiftKey ? 40 : 10;
		const aksi: Record<string, () => void> = {
			ArrowLeft: () => batasi(ox + step, oy),
			ArrowRight: () => batasi(ox - step, oy),
			ArrowUp: () => batasi(ox, oy + step),
			ArrowDown: () => batasi(ox, oy - step),
			"+": () => setZoom(zoom * 1.1),
			"=": () => setZoom(zoom * 1.1),
			"-": () => setZoom(zoom / 1.1),
		};
		const fn = aksi[e.key];
		if (fn) {
			e.preventDefault();
			fn();
		}
	}

	function reset() {
		zoom = 1;
		ox = 0;
		oy = 0;
	}

	function simpan() {
		if (!img || !siap || busy || kecil) return;
		// Area bingkai dalam koordinat piksel asli foto.
		const sw = frameW / skala;
		const sh = frameH / skala;
		const sx = Math.min(natW - sw, Math.max(0, (dispW / 2 - frameW / 2 - ox) / skala));
		const sy = Math.min(natH - sh, Math.max(0, (dispH / 2 - frameH / 2 - oy) / skala));
		const outW = Math.max(1, Math.min(lebarMaks, Math.round(sw)));
		const outH = Math.max(1, Math.round(outW / rasio));
		const canvas = document.createElement("canvas");
		canvas.width = outW;
		canvas.height = outH;
		const ctx = canvas.getContext("2d");
		if (!ctx) {
			gagal = true;
			return;
		}
		// Latar putih agar PNG transparan tidak jadi hitam saat dijadikan JPEG.
		ctx.fillStyle = "#fff";
		ctx.fillRect(0, 0, outW, outH);
		ctx.imageSmoothingQuality = "high";
		ctx.drawImage(img, sx, sy, sw, sh, 0, 0, outW, outH);
		canvas.toBlob((blob) => (blob ? onconfirm(blob) : (gagal = true)), "image/jpeg", 0.9);
	}
</script>

<svelte:window onkeydown={key} />

<div class="fixed inset-0 z-50 flex items-center justify-center p-4">
	<button class="absolute inset-0 h-full w-full bg-neutral-900/50 backdrop-blur-sm" aria-label="Batal" onclick={oncancel} disabled={busy}></button>
	<div
		role="dialog"
		aria-modal="true"
		aria-labelledby="crop-foto-judul"
		class="relative max-h-[calc(100dvh-2rem)] w-full max-w-sm overflow-y-auto rounded-2xl border border-neutral-200/80 bg-white p-5 shadow-xl dark:border-white/[0.06] dark:bg-neutral-925"
		in:fly={{ y: 20, duration: 200 }}
	>
		<h3 id="crop-foto-judul" class="text-lg font-bold text-neutral-900 dark:text-white">{judul}</h3>
		<p class="mt-1 text-sm text-neutral-600 dark:text-neutral-400">{keterangan}</p>

		<!-- Bingkai bisa difokus supaya foto bisa digeser dengan tombol panah. -->
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div
			bind:this={frame}
			bind:clientWidth={frameW}
			tabindex="0"
			role="application"
			aria-label="Bingkai foto. Panah untuk menggeser, plus dan minus untuk zoom."
			style:aspect-ratio={rasio}
			style:max-width={rasio < 1 ? `calc(55dvh * ${rasio})` : undefined}
			class="relative mx-auto mt-4 w-full overflow-hidden rounded-2xl bg-neutral-100 dark:bg-neutral-800 touch-none select-none cursor-grab active:cursor-grabbing outline-none focus-visible:ring-2 focus-visible:ring-gold-500"
			onpointerdown={down}
			onpointermove={move}
			onpointerup={up}
			onpointercancel={up}
			onwheel={wheel}
		>
			{#if src && !gagal}
				<img
					bind:this={img}
					{src}
					alt=""
					draggable="false"
					onload={muat}
					onerror={() => (gagal = true)}
					class="pointer-events-none absolute left-1/2 top-1/2 max-w-none"
					style:width="{dispW}px"
					style:height="{dispH}px"
					style:transform="translate(calc(-50% + {ox}px), calc(-50% + {oy}px))"
					style:visibility={siap ? "visible" : "hidden"}
				/>
			{/if}
			{#if siap}
				<!-- Garis bantu sepertiga -->
				<div class="pointer-events-none absolute inset-0 grid grid-cols-3 grid-rows-3" aria-hidden="true">
					{#each Array(9) as _, i (i)}
						<div class="border-white/40 {i % 3 < 2 ? 'border-r' : ''} {i < 6 ? 'border-b' : ''}"></div>
					{/each}
				</div>
			{/if}
			{#if gagal}
				<p class="absolute inset-0 flex items-center justify-center p-6 text-center text-sm font-medium text-red-600 dark:text-red-400" role="alert">Foto ini tidak bisa dibaca. Coba foto lain dalam format JPG, PNG, atau WEBP.</p>
			{/if}
		</div>

		{#if kecil}
			<p class="mt-3 text-sm font-medium text-red-600 dark:text-red-400" role="alert">Foto terlalu kecil di bagian ini. Kurangi zoom atau pakai foto dengan resolusi lebih besar.</p>
		{/if}

		<div class="mt-4 flex items-center gap-3">
			<button type="button" class="p-1.5 rounded-lg text-neutral-600 hover:bg-neutral-100 dark:text-neutral-400 dark:hover:bg-white/5 disabled:opacity-40" aria-label="Perkecil" disabled={!siap || zoom <= 1} onclick={() => setZoom(zoom / 1.2)}><ZoomOut class="w-4 h-4" /></button>
			<input
				type="range"
				min="1"
				max={ZOOM_MAKS}
				step="0.01"
				value={zoom}
				oninput={(e) => setZoom(+(e.currentTarget as HTMLInputElement).value)}
				disabled={!siap}
				aria-label="Zoom"
				class="flex-1 accent-brand-700 dark:accent-gold-500"
			/>
			<button type="button" class="p-1.5 rounded-lg text-neutral-600 hover:bg-neutral-100 dark:text-neutral-400 dark:hover:bg-white/5 disabled:opacity-40" aria-label="Perbesar" disabled={!siap || zoom >= ZOOM_MAKS} onclick={() => setZoom(zoom * 1.2)}><ZoomIn class="w-4 h-4" /></button>
			<button type="button" class="p-1.5 rounded-lg text-neutral-600 hover:bg-neutral-100 dark:text-neutral-400 dark:hover:bg-white/5 disabled:opacity-40" aria-label="Atur ulang" title="Atur ulang" disabled={!siap} onclick={reset}><RotateCcw class="w-4 h-4" /></button>
		</div>

		<div class="mt-5 flex gap-3">
			<button type="button" onclick={oncancel} disabled={busy} class="flex-1 rounded-xl border border-neutral-300 px-4 py-2.5 text-sm font-medium text-neutral-700 hover:bg-neutral-100 disabled:opacity-50 dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800">Batal</button>
			<button type="button" onclick={simpan} disabled={!siap || busy || kecil} class="flex-1 rounded-xl bg-brand-700 px-4 py-2.5 text-sm font-semibold text-white hover:bg-brand-800 disabled:cursor-not-allowed disabled:opacity-50 dark:bg-gold-500 dark:text-neutral-950 dark:hover:bg-gold-400">{busy ? "Mengunggah..." : labelSimpan}</button>
		</div>
	</div>
</div>
