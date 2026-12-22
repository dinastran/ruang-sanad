// Batas unggah tanda tangan di server 5 MB; sisakan ruang.
const MAKS_BYTE = 4.5 * 1024 * 1024;

/**
 * Kecilkan foto/scan tanda tangan sebelum diunggah: sisi terpanjang `maks` px.
 * PNG tetap PNG agar latar transparan terjaga, selain itu jadi JPEG.
 * Melempar error bila browser tidak bisa membaca gambarnya (mis. HEIC).
 */
export async function siapkanGambarTTD(file: File, maks = 1600): Promise<Blob> {
	const bmp = await createImageBitmap(file, { imageOrientation: "from-image" });
	const skala = Math.min(1, maks / Math.max(bmp.width, bmp.height));
	const canvas = document.createElement("canvas");
	canvas.width = Math.max(1, Math.round(bmp.width * skala));
	canvas.height = Math.max(1, Math.round(bmp.height * skala));
	const ctx = canvas.getContext("2d");
	if (!ctx) throw new Error("canvas");
	ctx.imageSmoothingQuality = "high";

	const jadi = (tipe: string) => new Promise<Blob | null>((ok) => canvas.toBlob(ok, tipe, 0.92));
	if (file.type === "image/png") {
		ctx.drawImage(bmp, 0, 0, canvas.width, canvas.height);
		const png = await jadi("image/png");
		if (png && png.size <= MAKS_BYTE) return png;
	}
	ctx.globalCompositeOperation = "source-over";
	ctx.fillStyle = "white";
	ctx.fillRect(0, 0, canvas.width, canvas.height);
	ctx.drawImage(bmp, 0, 0, canvas.width, canvas.height);
	const jpg = await jadi("image/jpeg");
	if (!jpg) throw new Error("canvas");
	return jpg;
}
