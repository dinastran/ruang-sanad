// Search for program participants by name, WhatsApp number or order number.
// Numbers match without the leading 0 / 62 and without spaces or dashes, so
// "0812-3456" finds "+62 812 3456 ...".
const digit = (s: string) => s.replace(/\D/g, "").replace(/^(62|0)/, "");

export function cocokPeserta(q: string, p: { nama: string; no_wa?: string; order_no?: string }, ...lain: (string | undefined | null)[]): boolean {
	const t = q.trim().toLowerCase();
	if (!t) return true;
	const teks = [p.nama, p.order_no ?? "", ...lain.map((x) => x ?? "")].join(" ").toLowerCase();
	if (t.split(/\s+/).every((k) => teks.includes(k))) return true;
	const d = digit(t);
	return d.length >= 3 && !!p.no_wa && digit(p.no_wa).includes(d);
}
