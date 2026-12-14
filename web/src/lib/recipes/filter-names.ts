import { parseFilter } from '#lib/planner/rule-filter.js';
import type { Option } from './draft.js';
import { organizersByID } from './lookups.js';

/** The tags, categories and tools of a filter, with their names. */
export type FilterNames = { tags: Option[]; categories: Option[]; tools: Option[] };

/** A filter as a form can show it. */
export type ReadFilter = {
	/** Absent for a filter that the form cannot read. Such a filter stays text. */
	parts?: FilterNames;
	/** True when the filter has an id that the group no longer has. */
	missing: boolean;
};

/** Reads a filter that the form made, and gets the names of what it has. */
export async function readFilter(filter: string): Promise<ReadFilter> {
	const parts = parseFilter(filter);
	if (!parts) return { missing: false };
	const [tags, categories, tools] = await Promise.all([
		organizersByID('tags', parts.tagIds),
		organizersByID('categories', parts.categoryIds),
		organizersByID('tools', parts.toolIds)
	]);
	const wanted = parts.tagIds.length + parts.categoryIds.length + parts.toolIds.length;
	return {
		parts: { tags, categories, tools },
		missing: tags.length + categories.length + tools.length < wanted
	};
}
