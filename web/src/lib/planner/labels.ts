import { m } from '#lib/paraglide/messages.js';
import type { EntryType } from './entries.js';
import { WEEKDAYS, type Weekday } from './week.js';

/** The name of each meal for a person to read. */
export const typeLabel: Record<EntryType, () => string> = {
	breakfast: m.planner_type_breakfast,
	lunch: m.planner_type_lunch,
	dinner: m.planner_type_dinner,
	side: m.planner_type_side,
	snack: m.planner_type_snack,
	drink: m.planner_type_drink,
	dessert: m.planner_type_dessert
};

const dayNames = [m.day_0, m.day_1, m.day_2, m.day_3, m.day_4, m.day_5, m.day_6];

/** The name of a weekday for a person to read. */
export function weekdayLabel(day: Weekday): string {
	return dayNames[WEEKDAYS.indexOf(day)]();
}
