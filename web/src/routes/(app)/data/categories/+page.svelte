<script lang="ts">
	import OrganizerList from '#lib/data/OrganizerList.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<OrganizerList
	kind="categories"
	title={m.data_categories()}
	addLabel={m.data_add_category()}
	user={data.user}
/>
