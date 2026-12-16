<script lang="ts">
	import Monitor from '@lucide/svelte/icons/monitor';
	import Moon from '@lucide/svelte/icons/moon';
	import Sun from '@lucide/svelte/icons/sun';
	import { m } from '#lib/paraglide/messages.js';
	import { cn } from '#lib/utils.js';
	import { setTheme, theme } from './theme.svelte.js';
	import type { ThemeChoice } from './theme.js';

	type Props = {
		/** Icons only, for the bar at the top of a page. The names stay for screen readers. */
		compact?: boolean;
		/** On the wine bar, where the colours of the page do not fit. */
		onBar?: boolean;
		class?: string;
	};
	let { compact = false, onBar = false, class: className }: Props = $props();

	const name = $props.id();
	const options = [
		{ value: 'system', label: m.theme_system, icon: Monitor },
		{ value: 'light', label: m.theme_light, icon: Sun },
		{ value: 'dark', label: m.theme_dark, icon: Moon }
	] satisfies { value: ThemeChoice; label: () => string; icon: typeof Sun }[];
</script>

<fieldset
	class={cn(
		'flex w-fit flex-wrap gap-0.5 rounded-lg border p-0.5',
		onBar ? 'border-sidebar-border' : 'border-input bg-card',
		className
	)}
>
	<legend class="sr-only">{m.theme_label()}</legend>
	{#each options as option (option.value)}
		{@const Icon = option.icon}
		<label
			title={compact ? option.label() : undefined}
			class={cn(
				'flex cursor-pointer items-center gap-2 rounded-md text-sm has-focus-visible:ring-2',
				compact ? 'size-7 justify-center' : 'h-8 px-3',
				onBar
					? 'text-sidebar-foreground hover:bg-sidebar-accent has-checked:bg-sidebar-accent has-checked:text-sidebar-accent-foreground has-focus-visible:ring-sidebar-ring'
					: 'hover:bg-accent has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-ring'
			)}
		>
			<input
				type="radio"
				{name}
				value={option.value}
				checked={theme.choice === option.value}
				onchange={() => setTheme(option.value)}
				class="sr-only"
			/>
			<Icon class="size-4" aria-hidden="true" />
			<span class={compact ? 'sr-only' : ''}>{option.label()}</span>
		</label>
	{/each}
</fieldset>
