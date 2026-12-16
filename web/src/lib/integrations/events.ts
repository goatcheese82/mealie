import { m } from '#lib/paraglide/messages.js';

/** One kind of event that a notifier can get, such as recipe.created. */
export type EventChoice = { type: string; label: string };

/** The kinds of events of one part of the app, such as the recipes. */
export type EventGroup = { key: string; label: string; events: EventChoice[] };

const groupLabels: Record<string, () => string> = {
	recipe: m.notifiers_group_recipe,
	mealPlan: m.notifiers_group_meal_plan,
	shoppingList: m.notifiers_group_shopping_list,
	cookbook: m.notifiers_group_cookbook,
	tag: m.notifiers_group_tag,
	category: m.notifiers_group_category,
	label: m.notifiers_group_label,
	user: m.notifiers_group_user
};

const eventLabels: Record<string, () => string> = {
	created: m.notifiers_event_created,
	updated: m.notifiers_event_updated,
	deleted: m.notifiers_event_deleted,
	signup: m.notifiers_event_signup
};

function split(type: string): [string, string] {
	const dot = type.indexOf('.');
	return dot < 0 ? [type, ''] : [type.slice(0, dot), type.slice(dot + 1)];
}

/**
 * Puts the kinds of events in groups by the part of the app, in the order
 * of the server's list. A kind that this app does not know keeps its name.
 */
export function groupEvents(types: string[]): EventGroup[] {
	const groups: EventGroup[] = [];
	for (const type of types) {
		const [key, what] = split(type);
		let group = groups.find((g) => g.key === key);
		if (!group) {
			group = { key, label: groupLabels[key]?.() ?? key, events: [] };
			groups.push(group);
		}
		group.events.push({ type, label: eventLabels[what]?.() ?? (what || type) });
	}
	return groups;
}

/** Says in a line which kinds of events a notifier gets. */
export function eventSummary(chosen: string[], all: string[]): string {
	const kept = all.filter((t) => chosen.includes(t));
	if (kept.length === 0) return m.notifiers_events_none();
	if (kept.length === all.length) return m.notifiers_events_all();
	return groupEvents(kept)
		.map((g) => `${g.label}: ${g.events.map((e) => e.label.toLowerCase()).join(', ')}`)
		.join('; ');
}
