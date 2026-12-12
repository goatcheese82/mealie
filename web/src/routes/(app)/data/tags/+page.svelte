<script lang="ts">
	import OrganizerList from '#lib/data/OrganizerList.svelte';
	import { m } from '#lib/paraglide/messages.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<OrganizerList kind="tags" title={m.data_tags()} addLabel={m.data_add_tag()} user={data.user} />
