/** Fractions that have one character. */
const GLYPHS: Record<string, string> = {
	'1/2': '½',
	'1/3': '⅓',
	'2/3': '⅔',
	'1/4': '¼',
	'3/4': '¾',
	'1/5': '⅕',
	'2/5': '⅖',
	'3/5': '⅗',
	'4/5': '⅘',
	'1/6': '⅙',
	'5/6': '⅚',
	'1/8': '⅛',
	'3/8': '⅜',
	'5/8': '⅝',
	'7/8': '⅞'
};
const FROM_GLYPH = new Map(Object.entries(GLYPHS).map(([text, glyph]) => [glyph, text]));

/** The largest denominator a quantity is shown with. */
const MAX_DENOMINATOR = 10;
/** Digits a decimal quantity is shown with. */
const PRECISION = 3;

/**
 * Finds the fraction nearest to x with a denominator up to max.
 * Returns whole, numerator and denominator.
 */
export function toFraction(x: number, max = MAX_DENOMINATOR): [number, number, number] {
	const whole = Math.floor(x);
	const rest = x - whole;
	let best: [number, number] = [0, 1];
	let bestError = rest;
	for (let d = 1; d <= max; d++) {
		const n = Math.round(rest * d);
		const error = Math.abs(rest - n / d);
		if (error < bestError - 1e-9) {
			best = [n, d];
			bestError = error;
		}
	}
	const [n, d] = best;
	return n === d ? [whole + 1, 0, 1] : [whole, n, d];
}

/**
 * Formats a quantity for an ingredient line: "1 ½" when fraction is true,
 * and "1.5" when it is false. Returns "" for zero.
 */
export function formatQuantity(quantity: number, fraction: boolean): string {
	if (!(quantity > 0)) return '';
	if (!fraction) {
		const min = 10 ** -PRECISION;
		return quantity >= min ? String(Number(quantity.toPrecision(PRECISION))) : `< ${min}`;
	}
	if (quantity < 1 / MAX_DENOMINATOR) return `< 1/${MAX_DENOMINATOR}`;
	const [whole, n, d] = toFraction(quantity);
	const part = n > 0 ? (GLYPHS[`${n}/${d}`] ?? `${n}/${d}`) : '';
	return [whole > 0 ? String(whole) : '', part].filter(Boolean).join(' ');
}

/**
 * Reads a quantity a cook typed: "2", "1.5", "1,5", "1/2", "1 1/2" or "1½".
 * Returns undefined for empty text and NaN for text that is not a quantity.
 */
export function parseQuantity(text: string): number | undefined {
	let s = text.trim();
	if (s === '') return undefined;
	for (const [glyph, plain] of FROM_GLYPH) s = s.replace(glyph, ` ${plain}`);
	s = s.trim().replace(/\s+/g, ' ');
	const mixed = /^(?:(\d+) )?(\d+)\/(\d+)$/.exec(s);
	if (mixed) {
		const d = Number(mixed[3]);
		return d === 0 ? NaN : Number(mixed[1] ?? 0) + Number(mixed[2]) / d;
	}
	if (/^\d+(?:[.,]\d+)?$/.test(s)) return Number(s.replace(',', '.'));
	return NaN;
}

/** The text to put in a quantity input for a saved quantity. */
export function quantityInput(quantity: number | undefined): string {
	return quantity === undefined || quantity === 0 ? '' : String(Number(quantity.toPrecision(6)));
}
