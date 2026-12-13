import type { components } from '#lib/api/schema.js';

export type Substitution = components['schemas']['SubstitutionOut'];
export type SubstitutionBody = components['schemas']['SubstitutionBody'];

/** A substitution in a form. It is saved when it has a food or a note. */
export type SubstitutionDraft = {
	key: string;
	food: { id: string; name: string } | null;
	note: string;
};

export function blankSubstitution(): SubstitutionDraft {
	return { key: crypto.randomUUID(), food: null, note: '' };
}

export function substitutionDrafts(subs: Substitution[]): SubstitutionDraft[] {
	return subs.map((s) => ({
		key: crypto.randomUUID(),
		food: s.food ? { id: s.food.id, name: s.food.name } : null,
		note: s.note
	}));
}

/** Builds the request list. It leaves out the rows that are empty. */
export function substitutionBodies(drafts: SubstitutionDraft[]): SubstitutionBody[] {
	return drafts
		.filter((d) => d.food || d.note.trim())
		.map((d) => ({ note: d.note.trim(), ...(d.food ? { foodId: d.food.id } : {}) }));
}

/** One substitution as text: "margarine (same amount)", "margarine" or the note. */
export function substitutionText(s: Substitution): string {
	if (!s.food) return s.note;
	return s.note ? `${s.food.name} (${s.note})` : s.food.name;
}

/**
 * The substitutions to show for an ingredient line: those of the line,
 * then those of its food. A food that the line names is not shown twice.
 */
export function lineSubstitutions(line: Substitution[], food: Substitution[] = []): Substitution[] {
	const named = new Set(line.flatMap((s) => (s.food ? [s.food.id] : [])));
	return [...line, ...food.filter((s) => !s.food || !named.has(s.food.id))];
}

/** Substitutions as one text, or "" when there are none. */
export function substitutionList(subs: Substitution[]): string {
	return subs.map(substitutionText).join('; ');
}
