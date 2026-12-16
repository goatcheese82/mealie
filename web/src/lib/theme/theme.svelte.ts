import { isDark, parseThemeChoice, themeStorageKey, type ThemeChoice } from './theme.js';

const darkQuery = '(prefers-color-scheme: dark)';

function stored(): ThemeChoice {
	try {
		return parseThemeChoice(localStorage.getItem(themeStorageKey));
	} catch {
		// There is no storage during the build, and a browser can turn it off.
		return 'system';
	}
}

/** The theme that the person picked, shared by every page. */
export const theme = $state<{ choice: ThemeChoice }>({ choice: stored() });

function apply() {
	const dark = isDark(theme.choice, window.matchMedia(darkQuery).matches);
	document.documentElement.classList.toggle('dark', dark);
}

/** Picks a theme, shows it and remembers it in this browser. */
export function setTheme(choice: ThemeChoice) {
	theme.choice = choice;
	apply();
	try {
		if (choice === 'system') localStorage.removeItem(themeStorageKey);
		else localStorage.setItem(themeStorageKey, choice);
	} catch {
		// Without storage the choice lasts until the page closes.
	}
}

/**
 * Keeps the page in step with the device and with other tabs. Call it from an effect in
 * the root layout: it returns the function that stops it.
 */
export function watchTheme(): () => void {
	const media = window.matchMedia(darkQuery);
	const onStorage = (e: StorageEvent) => {
		if (e.key !== null && e.key !== themeStorageKey) return;
		theme.choice = stored();
		apply();
	};
	apply();
	media.addEventListener('change', apply);
	window.addEventListener('storage', onStorage);
	return () => {
		media.removeEventListener('change', apply);
		window.removeEventListener('storage', onStorage);
	};
}
