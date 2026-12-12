/** The choices of the recipe list's filter controls. */
export type ListFilter = {
	/** Recipes must have all of these tags. */
	tagIds: string[];
	/** Recipes must be in one of these categories. */
	categoryIds: string[];
	/** The longest total time, in minutes. 0 is any. */
	maxMinutes: number;
	/** Only recipes of this household. Empty is all. */
	householdId: string;
};

/** The sort choices of the recipe list, as "sort" or "sort:order". */
export const SORTS = [
	'',
	'name:desc',
	'createdAt:desc',
	'createdAt',
	'updatedAt:desc',
	'random'
] as const;
export type SortChoice = (typeof SORTS)[number];

/** Splits a sort choice into the API's sort and order parameters. */
export function sortParams(choice: SortChoice): {
	sort?: 'name' | 'createdAt' | 'updatedAt' | 'random';
	order?: 'asc' | 'desc';
} {
	if (choice === '') return {};
	const [sort, order] = choice.split(':') as [
		'name' | 'createdAt' | 'updatedAt' | 'random',
		'desc'?
	];
	return { sort, order };
}

/** Builds the API's filter expression. Returns undefined when nothing is chosen. */
export function filterExpression(f: ListFilter): string | undefined {
	const parts: string[] = [];
	if (f.tagIds.length > 0) parts.push(`tags.id CONTAINS ALL [${f.tagIds.join(', ')}]`);
	if (f.categoryIds.length > 0) parts.push(`categories.id IN [${f.categoryIds.join(', ')}]`);
	if (f.maxMinutes > 0) parts.push(`totalSeconds <= ${f.maxMinutes * 60}`);
	if (f.householdId) parts.push(`householdId = ${f.householdId}`);
	return parts.length > 0 ? parts.join(' AND ') : undefined;
}
