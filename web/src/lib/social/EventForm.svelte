<script lang="ts">
	import { untrack } from 'svelte';
	import { api } from '#lib/api/client.js';
	import { problemMessage } from '#lib/api/problem.js';
	import Alert from '#lib/components/ui/alert.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Field from '#lib/components/ui/field.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { ENTRY_TYPES, type EntryType } from '#lib/planner/entries.js';
	import { typeLabel } from '#lib/planner/labels.js';
	import { changedTime, dayValue, happenedAt, type TimelineEvent } from './marks.js';

	type Props = {
		/** The recipe of a new entry. */
		recipeId: string;
		/** The entry to change. Leave it out for "I made this". */
		event?: TimelineEvent;
		onsaved: (saved: TimelineEvent) => void | Promise<void>;
		oncancel: () => void;
	};
	let { recipeId, event, onsaved, oncancel }: Props = $props();

	// The form keeps its own values. A new entry of the list does not reset them.
	const start = untrack(() => event);
	const kind = start?.kind === 'note' ? 'note' : 'made';
	const today = dayValue(new Date());
	let day = $state(start ? dayValue(new Date(start.happenedAt)) : today);
	let meal = $state<string>(start?.meal ?? '');
	let message = $state(start?.message ?? '');
	let busy = $state(false);
	let error = $state('');

	async function save(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		const now = new Date();
		const at = start ? changedTime(day, start.happenedAt, now) : happenedAt(day, now);
		if (!at || day > dayValue(now)) {
			error = m.made_error_day();
			return;
		}
		if (kind === 'note' && message.trim() === '') {
			error = m.made_error_note();
			return;
		}
		busy = true;
		const body = { meal: (meal || undefined) as EntryType | undefined, message, happenedAt: at };
		const result = await (
			start
				? api.PUT('/api/v1/timeline/{id}', { params: { path: { id: start.id } }, body })
				: api.POST('/api/v1/recipes/{id}/timeline', {
						params: { path: { id: recipeId } },
						body: { kind, ...body }
					})
		).catch(() => undefined);
		busy = false;
		if (result?.data) await onsaved(result.data);
		else error = problemMessage(result?.error, m.error_generic());
	}
</script>

<!-- A change in the form takes an old error away. -->
<form
	class="grid gap-4 rounded-lg border bg-muted/30 p-4"
	onsubmit={save}
	oninput={() => (error = '')}
	novalidate
>
	<div class="grid gap-4 sm:grid-cols-2">
		<Field label={m.made_day()} type="date" bind:value={day} max={today} required />
		{#if kind === 'made'}
			<Select label={m.made_meal()} bind:value={meal}>
				<option value="">{m.made_meal_none()}</option>
				{#each ENTRY_TYPES as type (type)}
					<option value={type}>{typeLabel[type]()}</option>
				{/each}
			</Select>
		{/if}
	</div>
	<Textarea
		label={kind === 'made' ? m.made_note() : m.made_note_text()}
		hint={kind === 'made' ? m.made_note_hint() : undefined}
		bind:value={message}
		rows={2}
		maxlength={2000}
	/>
	{#if error}<Alert tone="error">{error}</Alert>{/if}
	<div class="flex flex-wrap gap-2">
		<Button type="submit" disabled={busy}>{m.data_save()}</Button>
		<Button variant="outline" onclick={oncancel}>{m.cancel()}</Button>
	</div>
</form>
