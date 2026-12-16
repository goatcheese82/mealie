/** What a person picked: follow the device, or always light or dark. */
export const themeChoices = ['system', 'light', 'dark'] as const;
export type ThemeChoice = (typeof themeChoices)[number];

/** The localStorage key. The script in app.html reads the same key before the first paint. */
export const themeStorageKey = 'mealie-theme';

/** Reads a stored value. Anything that is not a choice means "system". */
export function parseThemeChoice(value: string | null | undefined): ThemeChoice {
	return themeChoices.find((choice) => choice === value) ?? 'system';
}

/** Says if the page is dark for a choice and for what the device prefers. */
export function isDark(choice: ThemeChoice, systemDark: boolean): boolean {
	return choice === 'dark' || (choice === 'system' && systemDark);
}
