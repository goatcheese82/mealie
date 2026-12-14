<script lang="ts">
	import MultiPicker from '#lib/components/ui/multi-picker.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import { buildFilter, isEmpty } from '#lib/planner/rule-filter.js';
	import type { Option } from './draft.js';
	import { searchCategories, searchTags, searchTools } from './lookups.js';

	/**
	 * The fields for a recipe filter: tags, categories and tools, or the
	 * filter as text. The form that uses them keeps the values.
	 */
	type Props = {
		tags: Option[];
		categories: Option[];
		tools: Option[];
		/** True when the person writes the filter as text. */
		asText: boolean;
		text: string;
	};
	let {
		tags = $bindable(),
		categories = $bindable(),
		tools = $bindable(),
		asText = $bindable(),
		text = $bindable()
	}: Props = $props();

	const ids = (list: Option[]) => list.map((o) => o.id);

	// The text starts with what the pickers have, so a person can add to it.
	function toggle(on: boolean) {
		const parts = { tagIds: ids(tags), categoryIds: ids(categories), toolIds: ids(tools) };
		if (on && !isEmpty(parts)) text = buildFilter(parts);
	}
</script>

{#if asText}
	<Textarea
		label={m.planner_rule_filter()}
		hint={m.planner_rule_filter_hint()}
		bind:value={text}
		rows={3}
		maxlength={2000}
		spellcheck="false"
		class="[&_textarea]:font-mono"
	/>
{:else}
	<MultiPicker label={m.planner_rule_tags()} bind:values={tags} search={searchTags} />
	<MultiPicker
		label={m.planner_rule_categories()}
		bind:values={categories}
		search={searchCategories}
	/>
	<MultiPicker label={m.planner_rule_tools()} bind:values={tools} search={searchTools} />
{/if}
<label class="flex items-center gap-2 text-sm">
	<input
		type="checkbox"
		class="size-4 accent-primary"
		bind:checked={asText}
		onchange={(e) => toggle(e.currentTarget.checked)}
	/>
	{m.planner_rule_as_text()}
</label>
