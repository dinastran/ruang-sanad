/** Ringkas daftar nomor juz jadi rentang: [1, 2, 3, 29, 30] → "1–3, 29–30". */
export function ringkasJuz(daftar: number[]): string {
	const urut = [...new Set(daftar)].sort((a, b) => a - b);
	const bagian: string[] = [];
	for (let i = 0; i < urut.length; i++) {
		const awal = urut[i];
		while (i + 1 < urut.length && urut[i + 1] === urut[i] + 1) i++;
		bagian.push(awal === urut[i] ? `${awal}` : `${awal}–${urut[i]}`);
	}
	return bagian.join(", ");
}
