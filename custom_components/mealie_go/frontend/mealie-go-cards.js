/*
 * Dashboard cards of the Mealie (Go) integration for Home Assistant.
 *
 * mealie-go-recipe-card     the recipes of one meal of today
 * mealie-go-meal-plan-card  the meal plan of the next days
 *
 * The file has no build step and no dependencies. All text of a recipe goes
 * into the page as text, never as HTML.
 */

const MEALS = ['breakfast', 'lunch', 'dinner', 'side', 'snack', 'drink', 'dessert'];

const TEXT = {
	breakfast: 'Breakfast',
	lunch: 'Lunch',
	dinner: 'Dinner',
	side: 'Side',
	snack: 'Snack',
	drink: 'Drink',
	dessert: 'Dessert',
	today: 'Today',
	tomorrow: 'Tomorrow',
	thisWeek: 'All week',
	ingredients: 'Ingredients',
	steps: 'Steps',
	notes: 'Notes',
	note: 'Note',
	servings: 'servings',
	serving: 'serving',
	prep: 'Prep',
	cook: 'Cook',
	total: 'Total',
	batches: 'batches',
	open: 'Open in Mealie',
	nothingMeal: 'Nothing planned.',
	nothingDay: 'Nothing planned',
	nothingPlan: 'The meal plan is empty for these days.',
	loading: 'Loading the recipe…',
	failed: 'The recipe did not load.',
	retry: 'Try again',
	noEntity: 'Choose an entity of the Mealie integration.',
	missing: (id) => `The entity ${id} is not available.`,
	wrongRecipeEntity: 'Choose a sensor of a meal, such as “Dinner today”.',
	wrongPlanEntity: 'Choose the sensor “Meals today”.',
	edit: 'Edit',
	done: 'Done',
	add: 'Add',
	addMeal: 'Add a meal',
	changeMeal: 'Change the meal',
	meal: 'Meal',
	day: 'Day',
	recipe: 'Recipe',
	searchRecipes: 'Search the recipes',
	noRecipes: 'No recipe has these words.',
	otherRecipe: 'Take the recipe off',
	title: 'Title',
	titlePlaceholder: 'Such as Leftovers. Optional with a recipe',
	batchesLabel: 'Batches',
	wholeWeek: 'For the whole week',
	save: 'Save',
	cancel: 'Cancel',
	remove: 'Remove',
	keep: 'Keep',
	removeQuestion: 'Remove this meal from the plan?',
	random: 'Pick for me',
	needDay: 'Choose a day.',
	needRecipeOrTitle: 'Choose a recipe or write a title.',
	failedSave: 'The plan did not change. Try again.'
};

/** Makes an element. Children that are text go in as text nodes. */
function h(tag, props, ...children) {
	const el = document.createElement(tag);
	for (const [key, value] of Object.entries(props || {})) {
		if (value === undefined || value === null || value === false) continue;
		if (key === 'class') el.className = value;
		else if (key.startsWith('on')) el.addEventListener(key.slice(2), value);
		else if (key === 'checked' || key === 'hidden') el[key] = value;
		else el.setAttribute(key, value === true ? '' : value);
	}
	for (const child of children.flat(Infinity)) {
		if (child === undefined || child === null || child === false || child === '') continue;
		el.append(child);
	}
	return el;
}

function icon(name) {
	return h('ha-icon', { icon: name, 'aria-hidden': 'true' });
}

function mealName(hass, meal) {
	const key = `component.mealie_go.selector.meal.options.${meal}`;
	return (hass && hass.localize && hass.localize(key)) || TEXT[meal] || meal;
}

/** Reads a day such as 2026-12-16 as a date of the browser. */
function parseDay(text) {
	const [y, m, d] = String(text).split('-').map(Number);
	return new Date(y, m - 1, d);
}

function dayLabel(hass, day, today) {
	const date = parseDay(day);
	const distance = Math.round((date - parseDay(today)) / 86400000);
	const language = (hass && hass.locale && hass.locale.language) || undefined;
	let text;
	try {
		text = new Intl.DateTimeFormat(language, {
			weekday: 'long',
			month: 'short',
			day: 'numeric'
		}).format(date);
	} catch {
		text = date.toDateString();
	}
	if (distance === 0) return { name: TEXT.today, date: text };
	if (distance === 1) return { name: TEXT.tomorrow, date: text };
	return { name: text, date: '' };
}

/*
 * The images need the sign-in of Home Assistant, which an <img> cannot send.
 * So the card reads each image with the token of the person and shows the
 * bytes. The newest images stay in memory.
 */
const IMAGE_LIMIT = 80;
const images = new Map();

function loadImage(hass, path) {
	if (images.has(path)) {
		const found = images.get(path);
		images.delete(path);
		images.set(path, found);
		return found;
	}
	const promise = hass
		.fetchWithAuth(path)
		.then((response) => {
			if (!response.ok) throw new Error(`HTTP ${response.status}`);
			return response.blob();
		})
		.then((blob) => URL.createObjectURL(blob));
	promise.catch(() => images.delete(path));
	images.set(path, promise);
	if (images.size > IMAGE_LIMIT) {
		const [oldest, old] = images.entries().next().value;
		images.delete(oldest);
		old.then((url) => URL.revokeObjectURL(url)).catch(() => {});
	}
	return promise;
}

/** An image that takes its place at once and shows when the bytes are here. */
function image(hass, path, cls, alt) {
	const img = h('img', { class: cls, alt: alt || '', loading: 'lazy' });
	const box = h('div', { class: `${cls}-box` }, img);
	if (path && hass) {
		loadImage(hass, path)
			.then((url) => {
				img.src = url;
				box.classList.add('loaded');
			})
			.catch(() => box.classList.add('failed'));
	} else {
		box.classList.add('failed');
	}
	return box;
}

function servingsText(recipe) {
	if (recipe.yield) return recipe.yield;
	if (!recipe.servings) return '';
	return `${recipe.servings} ${recipe.servings === 1 ? TEXT.serving : TEXT.servings}`;
}

function times(recipe) {
	const parts = [];
	if (recipe.total_time) parts.push([TEXT.total, recipe.total_time]);
	else {
		if (recipe.prep_time) parts.push([TEXT.prep, recipe.prep_time]);
		if (recipe.cook_time) parts.push([TEXT.cook, recipe.cook_time]);
	}
	return parts;
}

/** The line below the name of a recipe: time, servings, batches. */
function meta(recipe, scale) {
	const chips = [];
	for (const [label, value] of times(recipe)) {
		chips.push(h('span', { class: 'chip' }, icon('mdi:clock-outline'), `${label} ${value}`));
	}
	const servings = servingsText(recipe);
	if (servings)
		chips.push(h('span', { class: 'chip' }, icon('mdi:account-group-outline'), servings));
	if (scale && scale !== 1) {
		chips.push(h('span', { class: 'chip' }, icon('mdi:scale-balance'), `${scale} ${TEXT.batches}`));
	}
	return chips.length ? h('div', { class: 'meta' }, chips) : null;
}

/**
 * The ingredients, steps and notes of a recipe.
 *
 * `done` is a Set that keeps the ingredients that the cook ticked off.
 */
function recipeBody(recipe, options, done) {
	const parts = [];
	if (options.description && recipe.description) {
		parts.push(h('p', { class: 'description' }, recipe.description));
	}
	const ingredients = recipe.ingredients || [];
	if (options.ingredients && ingredients.length) {
		const list = h('ul', { class: 'ingredients' });
		const section = h('section', null, h('h3', null, TEXT.ingredients), list);
		ingredients.forEach((line, index) => {
			if (line.title) list.append(h('li', { class: 'group' }, line.title));
			if (!line.text) return;
			const key = `${recipe.id}:${index}`;
			const box = h('input', {
				type: 'checkbox',
				checked: done.has(key),
				onchange: (event) => {
					if (event.target.checked) done.add(key);
					else done.delete(key);
				}
			});
			list.append(h('li', null, h('label', null, box, h('span', null, line.text))));
		});
		parts.push(section);
	}
	const steps = recipe.instructions || [];
	if (options.instructions && steps.length) {
		const list = h('ol', { class: 'steps' });
		const section = h('section', null, h('h3', null, TEXT.steps), list);
		steps.forEach((step) => {
			if (step.title) list.append(h('li', { class: 'group' }, step.title));
			list.append(
				h(
					'li',
					{ class: 'step' },
					step.summary ? h('strong', null, step.summary) : null,
					h('span', null, step.text)
				)
			);
		});
		parts.push(section);
	}
	const notes = recipe.notes || [];
	if (options.notes && notes.length) {
		parts.push(
			h(
				'section',
				null,
				h('h3', null, TEXT.notes),
				notes.map((note) =>
					h(
						'p',
						{ class: 'recipe-note' },
						note.title ? h('strong', null, `${note.title}. `) : null,
						note.text
					)
				)
			)
		);
	}
	if (recipe.url) {
		parts.push(
			h(
				'a',
				{ class: 'open', href: recipe.url, target: '_blank', rel: 'noopener noreferrer' },
				TEXT.open,
				icon('mdi:open-in-new')
			)
		);
	}
	return parts;
}

const STYLE = `
	:host { display: block; }
	[hidden] { display: none !important; }
	ha-card { overflow: hidden; }
	.header {
		padding: 16px 16px 0;
		font-size: var(--ha-card-header-font-size, 24px);
		line-height: 1.25;
		color: var(--ha-card-header-color, var(--primary-text-color));
	}
	.content { padding: 16px; }
	.message { color: var(--secondary-text-color); margin: 0; }
	.warning { color: var(--error-color); margin: 0; }
	h2 { font-size: 1.35rem; line-height: 1.25; font-weight: 500; margin: 0; }
	h3 {
		font-size: 0.8rem; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase;
		color: var(--secondary-text-color); margin: 20px 0 8px;
	}
	p { margin: 8px 0 0; line-height: 1.5; }
	.eyebrow {
		font-size: 0.75rem; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase;
		color: var(--primary-color);
	}
	.hero-box {
		aspect-ratio: 16 / 9; background: var(--secondary-background-color);
		margin: -16px -16px 16px;
	}
	.header + .content .hero-box { margin-top: 0; }
	.hero-box.failed { display: none; }
	.hero { width: 100%; height: 100%; object-fit: cover; display: block; opacity: 0; transition: opacity 0.2s; }
	.loaded .hero, .loaded .thumb { opacity: 1; }
	.meta { display: flex; flex-wrap: wrap; gap: 6px 14px; margin-top: 8px; color: var(--secondary-text-color); font-size: 0.9rem; }
	.chip { display: inline-flex; align-items: center; gap: 4px; }
	.chip ha-icon { --mdc-icon-size: 18px; }
	.entry-note {
		margin-top: 12px; padding: 10px 12px; border-radius: 8px; line-height: 1.4;
		background: color-mix(in srgb, var(--primary-color) 12%, transparent);
		display: flex; gap: 8px; align-items: flex-start;
	}
	.entry-note ha-icon { --mdc-icon-size: 20px; color: var(--primary-color); flex: none; }
	.description { color: var(--secondary-text-color); }
	ul, ol { list-style: none; margin: 0; padding: 0; }
	.ingredients li { border-bottom: 1px solid var(--divider-color); }
	.ingredients li:last-child { border-bottom: 0; }
	.ingredients label { display: flex; gap: 12px; align-items: flex-start; padding: 10px 0; cursor: pointer; line-height: 1.4; }
	.ingredients input { width: 20px; height: 20px; margin: 1px 0 0; flex: none; accent-color: var(--primary-color); }
	.ingredients input:checked + span { text-decoration: line-through; color: var(--secondary-text-color); }
	li.group { font-weight: 600; padding: 12px 0 4px; border-bottom: 0; }
	.steps { counter-reset: step; }
	.step { counter-increment: step; display: grid; grid-template-columns: 28px 1fr; column-gap: 12px; padding: 8px 0; line-height: 1.5; }
	.step::before {
		content: counter(step); grid-row: 1 / span 2; width: 28px; height: 28px; border-radius: 50%;
		display: grid; place-items: center; font-size: 0.85rem; font-weight: 600;
		background: var(--primary-color); color: var(--text-primary-color, #fff);
	}
	.step > * { grid-column: 2; white-space: pre-wrap; overflow-wrap: anywhere; }
	.recipe-note { white-space: pre-wrap; }
	a.open {
		display: inline-flex; align-items: center; gap: 6px; margin-top: 16px; min-height: 40px;
		color: var(--primary-color); text-decoration: none; font-weight: 500;
	}
	a.open ha-icon { --mdc-icon-size: 18px; }
	.entry + .entry { margin-top: 16px; padding-top: 16px; border-top: 1px solid var(--divider-color); }
	button.more {
		all: unset; box-sizing: border-box; cursor: pointer; display: flex; align-items: center; gap: 12px;
		width: 100%; min-height: 48px;
	}
	button:focus-visible { outline: 2px solid var(--primary-color); outline-offset: 2px; border-radius: 8px; }
	.grow { flex: 1; min-width: 0; }
	.chevron { color: var(--secondary-text-color); transition: transform 0.15s; flex: none; }
	[aria-expanded="true"] .chevron { transform: rotate(180deg); }

	.day + .day, .week + .day { margin-top: 16px; padding-top: 12px; border-top: 1px solid var(--divider-color); }
	.day-name { display: flex; align-items: baseline; gap: 8px; margin-bottom: 4px; }
	.day-name strong { font-size: 1rem; font-weight: 600; }
	.day-name span { color: var(--secondary-text-color); font-size: 0.85rem; }
	.today .day-name strong { color: var(--primary-color); }
	.row { display: flex; align-items: center; gap: 12px; min-height: 56px; padding: 4px 0; }
	button.row-main {
		all: unset; box-sizing: border-box; cursor: pointer; display: flex; align-items: center; gap: 12px;
		flex: 1; min-width: 0; min-height: 56px;
	}
	.thumb-box {
		width: 48px; height: 48px; border-radius: 8px; overflow: hidden; flex: none;
		background: var(--secondary-background-color); display: grid; place-items: center;
		color: var(--secondary-text-color);
	}
	.thumb { width: 100%; height: 100%; object-fit: cover; display: block; opacity: 0; transition: opacity 0.2s; }
	.thumb-box.failed .thumb { display: none; }
	.row-name { display: block; line-height: 1.3; overflow-wrap: anywhere; }
	.row-note { display: block; color: var(--secondary-text-color); font-size: 0.85rem; line-height: 1.3; }
	.empty-day { color: var(--secondary-text-color); margin: 4px 0 0; }
	.detail { padding: 4px 0 8px 60px; }
	.detail.no-images { padding-left: 0; }
	@media (max-width: 480px) { .detail { padding-left: 0; } }
	.detail h3:first-child { margin-top: 8px; }
	.detail .hero-box { margin: 8px 0 12px; border-radius: 8px; overflow: hidden; }
	.detail button.retry {
		all: unset; cursor: pointer; color: var(--primary-color); font-weight: 500; min-height: 40px;
		display: inline-flex; align-items: center; margin-left: 8px;
	}

	.bar { display: flex; align-items: center; gap: 8px; padding: 8px 8px 0 16px; min-height: 48px; }
	.bar-title {
		flex: 1; min-width: 0; font-size: var(--ha-card-header-font-size, 24px); line-height: 1.25;
		color: var(--ha-card-header-color, var(--primary-text-color));
	}
	.bar + .content { padding-top: 8px; }
	button.text {
		all: unset; box-sizing: border-box; cursor: pointer; display: inline-flex; align-items: center; gap: 6px;
		min-height: 40px; padding: 0 12px; border-radius: 20px; color: var(--primary-color); font-weight: 500;
		white-space: nowrap;
	}
	button.text ha-icon { --mdc-icon-size: 18px; }
	button.text.danger { color: var(--error-color); }
	button.primary {
		all: unset; box-sizing: border-box; cursor: pointer; display: inline-flex; align-items: center;
		min-height: 40px; padding: 0 24px; border-radius: 20px; font-weight: 500;
		background: var(--primary-color); color: var(--text-primary-color, #fff);
	}
	button.icon-button {
		all: unset; box-sizing: border-box; cursor: pointer; width: 44px; height: 44px; flex: none;
		display: grid; place-items: center; border-radius: 50%; color: var(--secondary-text-color);
	}
	button.icon-button ha-icon { --mdc-icon-size: 20px; }
	button:disabled { opacity: 0.5; cursor: default; }
	.day-name { align-items: center; min-height: 40px; }
	.day-name .add { margin-left: auto; }
	form.edit {
		display: grid; grid-template-columns: 1fr 1fr; gap: 12px; margin: 4px 0 12px; padding: 12px;
		border-radius: 12px; background: var(--secondary-background-color);
	}
	.form-title, .field.wide, form.edit .warning, .form-actions { grid-column: 1 / -1; }
	.field { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
	.field > span { font-size: 0.8rem; font-weight: 500; color: var(--secondary-text-color); }
	form.edit input, form.edit select {
		font: inherit; color: var(--primary-text-color); background: var(--card-background-color);
		border: 1px solid var(--divider-color); border-radius: 8px; padding: 0 12px; min-height: 44px;
		box-sizing: border-box; width: 100%; min-width: 0;
	}
	.field.check { flex-direction: row; align-items: center; gap: 10px; min-height: 44px; cursor: pointer; }
	.field.check > span { font-size: inherit; font-weight: inherit; color: var(--primary-text-color); }
	form.edit input[type="checkbox"] {
		width: 20px; height: 20px; min-height: 0; padding: 0; flex: none; accent-color: var(--primary-color);
	}
	.results { max-height: 300px; overflow-y: auto; }
	.results:not(:empty) { margin-top: 4px; }
	.results .message { padding: 8px 4px; }
	button.result {
		all: unset; box-sizing: border-box; cursor: pointer; display: flex; align-items: center; gap: 12px;
		width: 100%; min-height: 52px; padding: 4px; border-radius: 8px; line-height: 1.3;
	}
	.result .thumb-box, .chosen .thumb-box { width: 40px; height: 40px; }
	.chosen {
		display: flex; align-items: center; gap: 12px; min-height: 52px; box-sizing: border-box;
		padding: 4px 0 4px 8px; border: 1px solid var(--divider-color); border-radius: 8px;
		background: var(--card-background-color); line-height: 1.3;
	}
	.form-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; }
	@media (max-width: 480px) { form.edit { margin-left: -4px; margin-right: -4px; } }
`;

function baseCard(title, ...content) {
	return h(
		'ha-card',
		null,
		title ? h('div', { class: 'header' }, title) : null,
		h('div', { class: 'content' }, content)
	);
}

function entityOptions(hass, test) {
	return Object.keys((hass && hass.states) || {}).filter((id) => {
		const state = hass.states[id];
		return id.startsWith('sensor.') && state.attributes && test(state.attributes);
	});
}

const isMeal = (attributes) => 'config_entry_id' in attributes && MEALS.includes(attributes.meal);
const isPlan = (attributes) => 'config_entry_id' in attributes && Array.isArray(attributes.days);

class MealieGoCard extends HTMLElement {
	constructor() {
		super();
		this.attachShadow({ mode: 'open' });
		this._done = new Set();
		this._open = new Set();
		this._shown = undefined;
	}

	set hass(hass) {
		this._hass = hass;
		if (!this._config) return;
		const state = hass.states[this._config.entity];
		// Home Assistant gives a new object only after the state or an attribute changed.
		if (state === this._shown && this.shadowRoot.childElementCount) return;
		// An open form keeps what the person typed. The card draws again when it closes.
		if (this._form && this.shadowRoot.childElementCount) return;
		this._shown = state;
		this._render();
	}

	setConfig(config) {
		if (!config || typeof config !== 'object') throw new Error('The card has no configuration.');
		this._config = this.readConfig(config);
		this._shown = undefined;
		if (this._hass) this.hass = this._hass;
	}

	_render() {
		const root = this.shadowRoot;
		const state = this._shown;
		let card;
		if (!this._config.entity)
			card = baseCard(this._config.title, h('p', { class: 'warning' }, TEXT.noEntity));
		else if (!state || state.state === 'unavailable') {
			card = baseCard(
				this._config.title,
				h('p', { class: 'warning' }, TEXT.missing(this._config.entity))
			);
		} else card = this.renderCard(state);
		root.replaceChildren(h('style', null, STYLE), card);
	}

	getCardSize() {
		return 6;
	}

	getGridOptions() {
		return { columns: 12, min_columns: 6, rows: 'auto' };
	}
}

/** The recipes of one meal of today, with ingredients and steps. */
class MealieGoRecipeCard extends MealieGoCard {
	static getStubConfig(hass) {
		const found = entityOptions(hass, isMeal);
		return {
			entity: found.find((id) => hass.states[id].attributes.meal === 'dinner') || found[0] || ''
		};
	}

	static getConfigForm() {
		return {
			schema: [
				{
					name: 'entity',
					required: true,
					selector: { entity: { domain: 'sensor', integration: 'mealie_go' } }
				},
				{ name: 'title', selector: { text: {} } },
				{
					type: 'grid',
					name: '',
					schema: [
						{ name: 'hide_image', selector: { boolean: {} } },
						{ name: 'hide_description', selector: { boolean: {} } },
						{ name: 'hide_ingredients', selector: { boolean: {} } },
						{ name: 'hide_instructions', selector: { boolean: {} } },
						{ name: 'hide_notes', selector: { boolean: {} } }
					]
				}
			],
			computeLabel: (field) =>
				({
					entity: 'Meal (a sensor such as “Dinner today”)',
					title: 'Title (optional)',
					hide_image: 'Hide the picture',
					hide_description: 'Hide the description',
					hide_ingredients: 'Hide the ingredients',
					hide_instructions: 'Hide the steps',
					hide_notes: 'Hide the notes'
				})[field.name]
		};
	}

	readConfig(config) {
		return { ...config };
	}

	renderCard(state) {
		const config = this._config;
		const attributes = state.attributes;
		if (!isMeal(attributes))
			return baseCard(config.title, h('p', { class: 'warning' }, TEXT.wrongRecipeEntity));

		const meal = mealName(this._hass, attributes.meal);
		const entries = attributes.entries || [];
		if (!entries.length) {
			return baseCard(
				config.title,
				h('div', { class: 'eyebrow' }, `${meal} · ${TEXT.today}`),
				h('p', { class: 'message' }, TEXT.nothingMeal)
			);
		}
		const options = {
			description: !config.hide_description,
			ingredients: !config.hide_ingredients,
			instructions: !config.hide_instructions,
			notes: !config.hide_notes
		};
		const first = entries.findIndex((entry) => entry.recipe);
		const blocks = entries.map((entry, index) => {
			const recipe = entry.recipe;
			const note = entry.note
				? h(
						'div',
						{ class: 'entry-note' },
						icon('mdi:note-text-outline'),
						h('span', null, entry.note)
					)
				: null;
			const eyebrow = h(
				'div',
				{ class: 'eyebrow' },
				index === 0 ? `${meal} · ${TEXT.today}` : meal
			);
			if (!recipe) {
				return h('div', { class: 'entry' }, eyebrow, h('h2', null, entry.name), note);
			}
			// The first recipe is open. The next ones open with a tap, so the card stays short.
			if (index !== first && index !== 0) {
				const open = this._open.has(entry.id);
				const body = h(
					'div',
					{ hidden: !open },
					meta(recipe, entry.scale),
					note,
					recipeBody(recipe, options, this._done)
				);
				const button = h(
					'button',
					{
						class: 'more',
						type: 'button',
						'aria-expanded': String(open),
						onclick: () => {
							const now = !this._open.has(entry.id);
							if (now) this._open.add(entry.id);
							else this._open.delete(entry.id);
							button.setAttribute('aria-expanded', String(now));
							body.hidden = !now;
						}
					},
					h('span', { class: 'grow' }, eyebrow, h('h2', null, entry.name)),
					h('ha-icon', { class: 'chevron', icon: 'mdi:chevron-down', 'aria-hidden': 'true' })
				);
				return h('div', { class: 'entry' }, button, body);
			}
			const path = config.hide_image ? null : recipe.image_large || recipe.image;
			return h(
				'div',
				{ class: 'entry' },
				path ? image(this._hass, path, 'hero', recipe.name) : null,
				eyebrow,
				h('h2', null, entry.name),
				entry.title && entry.title !== recipe.name
					? h('p', { class: 'message' }, recipe.name)
					: null,
				meta(recipe, entry.scale),
				note,
				recipeBody(recipe, options, this._done)
			);
		});
		return baseCard(config.title, blocks);
	}
}

/** What a form starts with, for an entry of the plan or for a new one. */
function formValues(entry) {
	return {
		day: entry.day,
		meal: entry.meal,
		whole_week: Boolean(entry.whole_week),
		recipe: entry.recipe
			? { id: entry.recipe.id, name: entry.recipe.name, image: entry.recipe.image }
			: null,
		title: entry.title || '',
		note: entry.note || '',
		scale: entry.scale || 1
	};
}

/**
 * The meal plan of the next days. A tap on a recipe shows it.
 * "Edit" shows the controls that add, change and remove meals.
 */
class MealieGoMealPlanCard extends MealieGoCard {
	constructor() {
		super();
		this._recipes = new Map();
		this._editing = false;
		// The open form: { mode: 'add' | 'edit', anchor, id, values }.
		// The card does not draw again while a form is open, so the text of the person stays.
		this._form = null;
	}

	static getStubConfig(hass) {
		return { entity: entityOptions(hass, isPlan)[0] || '', days: 7 };
	}

	static getConfigForm() {
		return {
			schema: [
				{
					name: 'entity',
					required: true,
					selector: { entity: { domain: 'sensor', integration: 'mealie_go' } }
				},
				{ name: 'title', selector: { text: {} } },
				{ name: 'days', selector: { number: { min: 1, max: 7, mode: 'slider' } } },
				{
					name: 'meals',
					selector: {
						select: {
							multiple: true,
							mode: 'list',
							options: MEALS.map((meal) => ({ value: meal, label: TEXT[meal] }))
						}
					}
				},
				{
					type: 'grid',
					name: '',
					schema: [
						{ name: 'hide_images', selector: { boolean: {} } },
						{ name: 'hide_empty_days', selector: { boolean: {} } },
						{ name: 'read_only', selector: { boolean: {} } }
					]
				}
			],
			computeLabel: (field) =>
				({
					entity: 'Meal plan (the sensor “Meals today”)',
					title: 'Title (optional)',
					days: 'Days',
					meals: 'Meals (none chosen shows all)',
					hide_images: 'Hide the pictures',
					hide_empty_days: 'Hide the days without a plan',
					read_only: 'No editing'
				})[field.name]
		};
	}

	readConfig(config) {
		const days = Math.min(7, Math.max(1, Number(config.days) || 7));
		return { ...config, days };
	}

	_wanted(entry) {
		const meals = this._config.meals;
		return !Array.isArray(meals) || !meals.length || meals.includes(entry.meal);
	}

	/** Calls an action of the integration for the household of the sensor. */
	_call(service, data, response = true) {
		return this._hass
			.callWS({
				type: 'call_service',
				domain: 'mealie_go',
				service,
				service_data: { config_entry_id: this._shown.attributes.config_entry_id, ...data },
				return_response: response
			})
			.then((result) => (result && result.response) || {});
	}

	_loadRecipe(entry) {
		const key = `${entry.recipe.id}:${entry.scale}`;
		if (!this._recipes.has(key)) {
			const promise = this._call('get_recipe', {
				recipe: entry.recipe.id,
				scale: entry.scale || 1
			}).then((response) => response.recipe);
			promise.catch(() => this._recipes.delete(key));
			this._recipes.set(key, promise);
		}
		return this._recipes.get(key);
	}

	_fillDetail(detail, entry) {
		detail.replaceChildren(h('p', { class: 'message' }, TEXT.loading));
		this._loadRecipe(entry).then(
			(recipe) => {
				const options = { description: true, ingredients: true, instructions: true, notes: true };
				const path = this._config.hide_images ? null : recipe.image_large;
				detail.replaceChildren(
					...[path ? image(this._hass, path, 'hero', recipe.name) : null, meta(recipe, entry.scale)]
						.concat(recipeBody(recipe, options, this._done))
						.filter(Boolean)
				);
			},
			() => {
				detail.replaceChildren(
					h(
						'p',
						{ class: 'warning' },
						TEXT.failed,
						h(
							'button',
							{ class: 'retry', type: 'button', onclick: () => this._fillDetail(detail, entry) },
							TEXT.retry
						)
					)
				);
			}
		);
	}

	_thumb(recipe) {
		if (this._config.hide_images) return null;
		return recipe && recipe.image
			? image(this._hass, recipe.image, 'thumb', '')
			: h('div', { class: 'thumb-box' }, icon('mdi:silverware-fork-knife'));
	}

	_openForm(form) {
		this._form = form;
		this._render();
	}

	_closeForm() {
		this._form = null;
		this._shown = this._hass.states[this._config.entity];
		this._render();
	}

	/** The form of the entry or of the new meal in this._form. */
	_formElement() {
		const form = this._form;
		const v = form.values;
		const failure = (err) => (err && err.message) || TEXT.failedSave;
		const field = (label, control, cls) =>
			h('label', { class: cls ? `field ${cls}` : 'field' }, h('span', null, label), control);

		const error = h('p', { class: 'warning', role: 'alert', hidden: true });
		const setError = (text) => {
			error.textContent = text || '';
			error.hidden = !text;
		};

		const meal = h(
			'select',
			{ onchange: (event) => (v.meal = event.target.value) },
			MEALS.map((name) => {
				const option = h('option', { value: name }, mealName(this._hass, name));
				option.selected = name === v.meal;
				return option;
			})
		);
		const day = h('input', {
			type: 'date',
			value: v.day,
			required: true,
			onchange: (event) => (v.day = event.target.value)
		});

		const batches = field(
			TEXT.batchesLabel,
			h('input', {
				type: 'number',
				min: '0.25',
				max: '100',
				step: '0.25',
				inputmode: 'decimal',
				value: String(v.scale),
				onchange: (event) => (v.scale = event.target.value)
			})
		);

		// The recipe: a search field with its results, or the recipe that is chosen.
		const picker = h('div', { class: 'picker' });
		const results = h('ul', { class: 'results' });
		let sequence = 0;
		let timer;
		const search = (text) => {
			const mine = ++sequence;
			this._call('find_recipes', { query: text, limit: 8 }).then(
				(response) => {
					if (mine !== sequence || this._form !== form) return;
					const found = response.recipes || [];
					results.replaceChildren(
						...(found.length
							? found.map((recipe) =>
									h(
										'li',
										null,
										h(
											'button',
											{
												type: 'button',
												class: 'result',
												onclick: () => {
													v.recipe = { id: recipe.id, name: recipe.name, image: recipe.image };
													drawPicker();
												}
											},
											this._thumb(recipe),
											h('span', { class: 'grow' }, recipe.name)
										)
									)
								)
							: [h('li', { class: 'message' }, TEXT.noRecipes)])
					);
				},
				(err) => {
					if (mine === sequence) setError(failure(err));
				}
			);
		};
		const drawPicker = (focus) => {
			sequence++;
			clearTimeout(timer);
			results.replaceChildren();
			batches.hidden = !v.recipe;
			if (v.recipe) {
				picker.replaceChildren(
					h(
						'div',
						{ class: 'chosen' },
						this._thumb(v.recipe),
						h('span', { class: 'grow' }, v.recipe.name),
						h(
							'button',
							{
								type: 'button',
								class: 'icon-button',
								'aria-label': TEXT.otherRecipe,
								onclick: () => {
									v.recipe = null;
									drawPicker(true);
								}
							},
							icon('mdi:close')
						)
					)
				);
				return;
			}
			const input = h('input', {
				type: 'search',
				placeholder: TEXT.searchRecipes,
				autocomplete: 'off',
				'aria-label': TEXT.recipe,
				onfocus: () => {
					if (!results.childElementCount) search(input.value);
				},
				oninput: () => {
					clearTimeout(timer);
					timer = setTimeout(() => search(input.value), 250);
				}
			});
			picker.replaceChildren(input, results);
			if (focus) input.focus();
		};
		drawPicker();

		const title = h('input', {
			type: 'text',
			maxlength: '256',
			value: v.title,
			placeholder: TEXT.titlePlaceholder,
			oninput: (event) => (v.title = event.target.value)
		});
		const note = h('input', {
			type: 'text',
			maxlength: '2000',
			value: v.note,
			oninput: (event) => (v.note = event.target.value)
		});
		const week = h('input', {
			type: 'checkbox',
			checked: v.whole_week,
			onchange: (event) => (v.whole_week = event.target.checked)
		});

		const actions = h('div', { class: 'form-actions' });
		const element = h(
			'form',
			{
				class: 'edit',
				onsubmit: (event) => {
					event.preventDefault();
					const text = v.title.trim();
					if (!v.day) return setError(TEXT.needDay);
					if (!v.recipe && !text) return setError(TEXT.needRecipeOrTitle);
					const data = {
						day: v.day,
						meal: v.meal,
						whole_week: v.whole_week,
						title: text,
						note: v.note,
						scale: (v.recipe && Number(v.scale)) || 1
					};
					if (form.mode === 'edit') {
						return run(
							this._call('update_meal', {
								...data,
								meal_id: form.id,
								recipe: v.recipe ? v.recipe.id : ''
							})
						);
					}
					return run(this._call('add_meal', v.recipe ? { ...data, recipe: v.recipe.id } : data));
				}
			},
			h('strong', { class: 'form-title' }, form.mode === 'edit' ? TEXT.changeMeal : TEXT.addMeal),
			field(TEXT.meal, meal),
			field(TEXT.day, day),
			h('div', { class: 'field wide' }, h('span', null, TEXT.recipe), picker),
			field(TEXT.title, title, 'wide'),
			field(TEXT.note, note, 'wide'),
			batches,
			h('label', { class: 'field check' }, week, h('span', null, TEXT.wholeWeek)),
			error,
			actions
		);
		const run = (promise) => {
			setError('');
			for (const button of element.querySelectorAll('button')) button.disabled = true;
			promise.then(
				() => this._closeForm(),
				(err) => {
					for (const button of element.querySelectorAll('button')) button.disabled = false;
					setError(failure(err));
				}
			);
		};
		const text = (label, onclick, cls) =>
			h('button', { type: 'button', class: cls ? `text ${cls}` : 'text', onclick }, label);
		const drawActions = (asking) => {
			if (asking) {
				actions.replaceChildren(
					h('span', { class: 'grow' }, TEXT.removeQuestion),
					text(
						TEXT.remove,
						() => run(this._call('remove_meal', { meal_id: form.id }, false)),
						'danger'
					),
					text(TEXT.keep, () => drawActions(false))
				);
				return;
			}
			actions.replaceChildren(
				h('button', { type: 'submit', class: 'primary' }, TEXT.save),
				text(TEXT.cancel, () => this._closeForm()),
				h('span', { class: 'grow' }),
				form.mode === 'edit'
					? text(TEXT.remove, () => drawActions(true), 'danger')
					: text([icon('mdi:dice-5-outline'), TEXT.random], () =>
							run(
								this._call('add_random_meal', {
									day: v.day,
									meal: v.meal,
									whole_week: v.whole_week
								})
							)
						)
			);
		};
		drawActions(false);
		return element;
	}

	_row(entry) {
		const recipe = entry.recipe;
		const form = this._form;
		const text = h(
			'span',
			{ class: 'grow' },
			h('span', { class: 'eyebrow' }, mealName(this._hass, entry.meal)),
			h('span', { class: 'row-name' }, entry.name),
			entry.note ? h('span', { class: 'row-note' }, entry.note) : null
		);
		const pencil = this._editing
			? h(
					'button',
					{
						type: 'button',
						class: 'icon-button',
						'aria-label': `${TEXT.changeMeal}: ${entry.name}`,
						onclick: () => this._openForm({ mode: 'edit', id: entry.id, values: formValues(entry) })
					},
					icon('mdi:pencil')
				)
			: null;
		const below = form && form.mode === 'edit' && form.id === entry.id ? this._formElement() : null;
		if (!recipe) {
			return [h('div', { class: 'row' }, this._thumb(null), text, pencil), below];
		}

		const open = this._open.has(entry.id) && !below;
		const detail = h('div', {
			class: this._config.hide_images ? 'detail no-images' : 'detail',
			hidden: !open
		});
		if (open) this._fillDetail(detail, entry);
		const main = h(
			'button',
			{
				class: 'row-main',
				type: 'button',
				'aria-expanded': String(open),
				onclick: () => {
					const now = detail.hidden;
					if (now) {
						this._open.add(entry.id);
						this._fillDetail(detail, entry);
					} else this._open.delete(entry.id);
					main.setAttribute('aria-expanded', String(now));
					detail.hidden = !now;
				}
			},
			this._thumb(recipe),
			text,
			h('ha-icon', { class: 'chevron', icon: 'mdi:chevron-down', 'aria-hidden': 'true' })
		);
		return [h('div', { class: 'row' }, main, pencil), below || detail];
	}

	renderCard(state) {
		const config = this._config;
		const attributes = state.attributes;
		if (!isPlan(attributes))
			return baseCard(config.title, h('p', { class: 'warning' }, TEXT.wrongPlanEntity));

		const form = this._form;
		const blocks = [];
		const week = (attributes.week_entries || []).filter((entry) => this._wanted(entry));
		if (week.length) {
			blocks.push(
				h(
					'div',
					{ class: 'week' },
					h('div', { class: 'day-name' }, h('strong', null, TEXT.thisWeek)),
					week.map((entry) => this._row(entry))
				)
			);
		}
		const firstMeal =
			Array.isArray(config.meals) && config.meals.length ? config.meals[0] : 'dinner';
		for (const day of attributes.days.slice(0, config.days)) {
			const entries = day.entries.filter((entry) => this._wanted(entry));
			if (!entries.length && config.hide_empty_days && !this._editing) continue;
			const label = dayLabel(this._hass, day.day, attributes.day);
			const adding = form && form.mode === 'add' && form.anchor === day.day;
			const add =
				this._editing && !adding
					? h(
							'button',
							{
								type: 'button',
								class: 'text add',
								'aria-label': `${TEXT.addMeal}: ${label.name}`,
								onclick: () =>
									this._openForm({
										mode: 'add',
										anchor: day.day,
										values: formValues({ day: day.day, meal: firstMeal })
									})
							},
							icon('mdi:plus'),
							TEXT.add
						)
					: null;
			blocks.push(
				h(
					'div',
					{ class: day.day === attributes.day ? 'day today' : 'day' },
					h(
						'div',
						{ class: 'day-name' },
						h('strong', null, label.name),
						label.date ? h('span', null, label.date) : null,
						add
					),
					adding ? this._formElement() : null,
					entries.length
						? entries.map((entry) => this._row(entry))
						: adding
							? null
							: h('p', { class: 'empty-day' }, TEXT.nothingDay)
				)
			);
		}
		if (!blocks.length) blocks.push(h('p', { class: 'message' }, TEXT.nothingPlan));

		const toggle = config.read_only
			? null
			: h(
					'button',
					{
						type: 'button',
						class: 'text',
						'aria-pressed': String(this._editing),
						onclick: () => {
							this._editing = !this._editing;
							this._closeForm();
						}
					},
					icon(this._editing ? 'mdi:check' : 'mdi:pencil'),
					this._editing ? TEXT.done : TEXT.edit
				);
		const bar =
			config.title || toggle
				? h('div', { class: 'bar' }, h('div', { class: 'bar-title' }, config.title || ''), toggle)
				: null;
		return h('ha-card', null, bar, h('div', { class: 'content' }, blocks));
	}
}

if (!customElements.get('mealie-go-recipe-card')) {
	customElements.define('mealie-go-recipe-card', MealieGoRecipeCard);
	customElements.define('mealie-go-meal-plan-card', MealieGoMealPlanCard);
	window.customCards = window.customCards || [];
	window.customCards.push(
		{
			type: 'mealie-go-recipe-card',
			name: 'Mealie: recipe of the day',
			description: 'The recipe of a meal of today, with its picture, ingredients and steps.',
			preview: true
		},
		{
			type: 'mealie-go-meal-plan-card',
			name: 'Mealie: meal plan',
			description: 'The meal plan of the next days. A tap on a meal shows its recipe.',
			preview: true
		}
	);
}
