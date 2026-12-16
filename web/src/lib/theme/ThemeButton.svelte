<script lang="ts">
	import Monitor from '@lucide/svelte/icons/monitor';
	import Moon from '@lucide/svelte/icons/moon';
	import Sun from '@lucide/svelte/icons/sun';
	import { m } from '#lib/paraglide/messages.js';
	import { setTheme, theme } from './theme.svelte.js';
	import { nextThemeChoice } from './theme.js';

	// One small button for the bar of the app, where three would not fit. It steps through
	// the choices. The Profile page has the switch with a name on each choice.
	const names = { system: m.theme_system, light: m.theme_light, dark: m.theme_dark };
	const icons = { system: Monitor, light: Sun, dark: Moon };
	const Icon = $derived(icons[theme.choice]);
	const label = $derived(m.theme_button({ name: names[theme.choice]() }));
</script>

<button
	type="button"
	aria-label={label}
	title={label}
	class="flex size-8 items-center justify-center rounded-md outline-none hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring"
	onclick={() => setTheme(nextThemeChoice(theme.choice))}
>
	<Icon class="size-4" aria-hidden="true" />
</button>
