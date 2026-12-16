/**
 * The letters that stand for a person where they have no picture: the first letters of
 * the first and the last word of the full name, or the first letter of the username.
 */
export function initials(fullName: string | undefined, username: string | undefined): string {
	const words = (fullName ?? '').trim().split(/\s+/).filter(Boolean);
	const first = (word: string | undefined) => [...(word ?? '')][0] ?? '';
	const letters =
		words.length > 1 ? first(words[0]) + first(words[words.length - 1]) : first(words[0]);
	return (letters || first(username?.trim())).toUpperCase();
}
