/** The choices of the recipe list's filter controls. */
export type ListFilter = {
	/** Recipes must have all of these tags. */
	tagIds: string[];
	/** Recipes must be in one of these categories. */
	categoryIds: string[];
	/** Recipes must use all of these tools. */
	toolIds: string[];
	/** The longest total time, in minutes. 0 is any. */
	maxMinutes: number;
	/** Only recipes of this household. Empty is all. */
	householdId: string;
	/** Only the favorites of the person. */
	favorite?: boolean;
};

/** The sort choices of the recipe list, as "sort" or "sort:order". */
export const SORTS = [
	'',
	'name:desc',
	'createdAt:desc',
	'createdAt',
	'updatedAt:desc',
	'rating:desc',
	'lastMade:desc',
	'lastMade',
	'random'
] as const;
export type SortChoice = (typeof SORTS)[number];

/** Splits a sort choice into the API's sort and order parameters. */
export function sortParams(choice: SortChoice): {
	sort?: 'name' | 'createdAt' | 'updatedAt' | 'rating' | 'lastMade' | 'random';
	order?: 'asc' | 'desc';
} {
	if (choice === '') return {};
	const [sort, order] = choice.split(':') as [
		'name' | 'createdAt' | 'updatedAt' | 'rating' | 'lastMade' | 'random',
		'desc'?
	];
	return { sort, order };
}

/** Builds the API's filter expression. Returns undefined when nothing is chosen. */
export function filterExpression(f: ListFilter): string | undefined {
	const parts: string[] = [];
	if (f.tagIds.length > 0) parts.push(`tags.id CONTAINS ALL [${f.tagIds.join(', ')}]`);
	if (f.categoryIds.length > 0) parts.push(`categories.id IN [${f.categoryIds.join(', ')}]`);
	if (f.toolIds.length > 0) parts.push(`tools.id CONTAINS ALL [${f.toolIds.join(', ')}]`);
	if (f.maxMinutes > 0) parts.push(`totalSeconds <= ${f.maxMinutes * 60}`);
	if (f.householdId) parts.push(`householdId = ${f.householdId}`);
	if (f.favorite) parts.push('favorite = true');
	return parts.length > 0 ? parts.join(' AND ') : undefined;
}

/** The address parameters that hold the tags, categories and tools of the recipe list. */
export const ORGANIZER_PARAMS = { tags: 'tag', categories: 'category', tools: 'tool' } as const;

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Reads the ids of one address parameter. It drops text that is not an id, and an id that is there twice. */
export function idsParam(params: Pick<URLSearchParams, 'getAll'>, key: string): string[] {
	return [...new Set(params.getAll(key).filter((id) => UUID.test(id)))];
}

/** The choices of the longest total time, in minutes. */
export const TIME_CHOICES = [15, 30, 45, 60, 120] as const;

/** The address parameters that hold the longest total time and the household. */
export const TIME_PARAM = 'time';
export const HOUSEHOLD_PARAM = 'household';

/** Reads the longest total time from the address. Returns "0" for no limit or a value that is not a choice. */
export function timeParam(params: Pick<URLSearchParams, 'get'>): string {
	const minutes = Number(params.get(TIME_PARAM));
	return (TIME_CHOICES as readonly number[]).includes(minutes) ? String(minutes) : '0';
}

/** Reads the household from the address. Returns "" when there is none or the value is not an id. */
export function householdParam(params: Pick<URLSearchParams, 'get'>): string {
	const id = params.get(HOUSEHOLD_PARAM) ?? '';
	return UUID.test(id) ? id : '';
}
