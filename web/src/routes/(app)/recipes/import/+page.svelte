<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import { buttonVariants } from '#lib/components/ui/button-variants.js';
	import Button from '#lib/components/ui/button.svelte';
	import Card from '#lib/components/ui/card.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import {
		IMPORT_KEY,
		parseImportChoices,
		startURL,
		tooBig,
		type ImportMode,
		type ImportWarning,
		type RecipeImport
	} from '#lib/recipes/import.js';
	import { cn } from '#lib/utils.js';

	const warningText: Record<ImportWarning, () => string> = {
		no_recipe_data: m.import_warning_no_recipe_data,
		image_failed: m.import_warning_image_failed
	};
	const modes: { mode: ImportMode; label: () => string }[] = [
		{ mode: 'url', label: m.import_from_url },
		{ mode: 'text', label: m.import_from_text }
	];

	function stored(): string | null {
		// A browser can refuse storage. The page then starts with the choices off.
		try {
			return localStorage.getItem(IMPORT_KEY);
		} catch {
			return null;
		}
	}

	let mode = $state<ImportMode>('url');
	// A link can open this page with the address filled in.
	let url = $state(startURL(page.url.searchParams));
	let text = $state('');
	let textURL = $state('');
	let choices = $state(parseImportChoices(stored()));
	let busy = $state(false);
	let error = $state('');
	// An import that worked, but not completely. A complete one opens the recipe.
	let partial = $state<RecipeImport | undefined>();

	$effect(() => {
		const snapshot = JSON.stringify(choices);
		try {
			localStorage.setItem(IMPORT_KEY, snapshot);
		} catch {
			// The import works without the stored choices.
		}
	});

	async function run(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (mode === 'text' && tooBig(text)) {
			error = m.import_text_too_big();
			return;
		}
		busy = true;
		error = '';
		partial = undefined;
		const options = { importTags: choices.importTags, importCategories: choices.importCategories };
		const result = await (
			mode === 'url'
				? api.POST('/api/v1/recipes/import/url', { body: { url: url.trim(), ...options } })
				: api.POST('/api/v1/recipes/import/html', {
						body: { data: text, url: textURL.trim() || undefined, ...options }
					})
		).catch(() => undefined);
		busy = false;
		if (!result?.data) {
			error = problemMessage(result?.error, m.error_generic());
			return;
		}
		if (result.data.warnings.length === 0) {
			await goto(resolve('/(app)/recipe/[slug]', { slug: result.data.recipe.slug }));
			return;
		}
		partial = result.data;
	}
</script>

<svelte:head><title>{m.import_title()} · {m.app_name()}</title></svelte:head>

<div>
	<h1 class="text-3xl font-semibold tracking-tight">{m.import_title()}</h1>
	<p class="mt-1 text-sm text-muted-foreground">{m.import_intro()}</p>
</div>

<Card>
	<form class="grid gap-4" onsubmit={run}>
		<div role="group" aria-label={m.import_mode()} class="flex flex-wrap gap-1">
			{#each modes as choice (choice.mode)}
				<button
					type="button"
					aria-pressed={mode === choice.mode}
					class={cn(
						'rounded-md px-3 py-1.5 text-sm hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
						mode === choice.mode && 'bg-accent font-medium'
					)}
					onclick={() => (mode = choice.mode)}
				>
					{choice.label()}
				</button>
			{/each}
		</div>

		{#if mode === 'url'}
			<Field
				label={m.import_url()}
				hint={m.import_url_hint()}
				bind:value={url}
				inputmode="url"
				autocapitalize="off"
				autocomplete="off"
				spellcheck="false"
				maxlength={4096}
				required
			/>
		{:else}
			<Textarea
				label={m.import_text()}
				hint={m.import_text_hint()}
				bind:value={text}
				rows={10}
				spellcheck="false"
				class="font-mono"
				required
			/>
			<Field
				label={m.import_text_url()}
				bind:value={textURL}
				inputmode="url"
				autocapitalize="off"
				autocomplete="off"
				spellcheck="false"
				maxlength={2048}
			/>
		{/if}

		<div class="grid gap-2">
			<Checkbox label={m.import_tags()} bind:checked={choices.importTags} />
			<Checkbox label={m.import_categories()} bind:checked={choices.importCategories} />
		</div>

		{#if error}<Alert tone="error">{error}</Alert>{/if}

		<div class="flex flex-wrap items-center gap-3">
			<Button type="submit" disabled={busy}>{m.import_submit()}</Button>
			<a href={resolve('/(app)/recipes')} class={buttonVariants({ variant: 'outline' })}>
				{m.cancel()}
			</a>
			<!-- The text is always in the page, so a screen reader hears when it changes. -->
			<p class="text-sm text-muted-foreground" role="status">{busy ? m.import_busy() : ''}</p>
		</div>
	</form>
</Card>

{#if partial}
	<Card title={m.import_done({ name: partial.recipe.name })}>
		<ul class="grid list-disc gap-1 pl-5 text-sm">
			{#each partial.warnings as warning (warning)}
				<li>{warningText[warning]()}</li>
			{/each}
		</ul>
		<div class="mt-4 flex flex-wrap gap-3">
			<a
				href={resolve('/(app)/recipe/[slug]/edit', { slug: partial.recipe.slug })}
				class={buttonVariants()}
			>
				{m.import_edit()}
			</a>
			<a
				href={resolve('/(app)/recipe/[slug]', { slug: partial.recipe.slug })}
				class={buttonVariants({ variant: 'outline' })}
			>
				{m.import_open()}
			</a>
		</div>
	</Card>
{/if}
