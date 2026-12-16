import type { components } from '#lib/api/schema.js';
import { m } from '#lib/paraglide/messages.js';

export type SettingsChange = components['schemas']['RecipeSettingsChangeIn'];

/** The most recipes that one change can name. */
export const MAX_BULK = 500;

/** The most recipes that one export file can have. */
export const MAX_EXPORT = 100;

/** What a setting becomes: '' keeps it as it is. */
export type SettingChoice = '' | 'on' | 'off';

/** The settings that the page can change, the same as the recipe editor. */
export const BULK_SETTINGS = [
	{ key: 'public', label: m.recipe_setting_public },
	{ key: 'showNutrition', label: m.recipe_setting_show_nutrition },
	{ key: 'showAssets', label: m.recipe_setting_show_assets },
	{ key: 'locked', label: m.recipe_setting_locked }
] as const satisfies readonly { key: keyof SettingsChange; label: () => string }[];

export type BulkSettingKey = (typeof BULK_SETTINGS)[number]['key'];

export const keepAll = (): Record<BulkSettingKey, SettingChoice> => ({
	public: '',
	showNutrition: '',
	showAssets: '',
	locked: ''
});

/** The settings part of the request body. A setting to keep is not in it. */
export function settingsChange(choices: Record<BulkSettingKey, SettingChoice>): SettingsChange {
	const out: SettingsChange = {};
	for (const { key } of BULK_SETTINGS) {
		if (choices[key] !== '') out[key] = choices[key] === 'on';
	}
	return out;
}

/** The address of the export file of the recipes. */
export function exportHref(ids: string[]): string {
	const q = new URLSearchParams();
	for (const id of ids) q.append('ids', id);
	return `/api/v1/recipes/bulk/export?${q.toString()}`;
}
