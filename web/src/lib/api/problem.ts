/** A problem+json error body from the API. */
export type Problem = {
	title?: string;
	status?: number;
	detail?: string;
	errors?: { message?: string; location?: string }[];
};

/** Returns a sentence to show the user for an API error, or the fallback. */
export function problemMessage(error: unknown, fallback: string): string {
	const p = error as Problem | undefined;
	if (!p) return fallback;
	if (p.detail && p.detail !== 'validation failed') return p.detail;
	const first = p.errors?.[0];
	if (first?.message) {
		const field = first.location?.replace(/^body\./, '');
		return field && field !== 'body' ? `${field}: ${first.message}` : first.message;
	}
	return p.title ?? fallback;
}
