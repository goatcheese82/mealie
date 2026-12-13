<script lang="ts">
	import { api } from '#lib/api/client.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { m } from '#lib/paraglide/messages.js';

	type Props = {
		title: string;
		description: string;
		/** Runs the seed and returns the message to show, or undefined on failure. */
		seed: (locale: string) => Promise<string | undefined>;
	};
	let { title, description, seed }: Props = $props();

	let locales = $state<{ code: string; name: string }[]>([]);
	let locale = $state('en-US');
	let busy = $state(false);
	let result = $state<{ tone: 'success' | 'error'; text: string } | null>(null);

	$effect(() => {
		void api.GET('/api/v1/seeds/locales').then(({ data }) => (locales = data ?? []));
	});

	async function run() {
		busy = true;
		const text = await seed(locale);
		busy = false;
		result = text ? { tone: 'success', text } : { tone: 'error', text: m.error_generic() };
	}
</script>

<Card {title} {description}>
	<div class="flex flex-wrap items-end gap-3">
		<Select label={m.seed_language()} bind:value={locale} class="max-w-full min-w-56">
			{#each locales as l (l.code)}
				<option value={l.code}>{l.name}</option>
			{/each}
		</Select>
		<Button onclick={run} disabled={busy}>{title}</Button>
	</div>
	{#if result}
		<div class="mt-3"><Alert tone={result.tone}>{result.text}</Alert></div>
	{/if}
</Card>
