import MarkdownIt from 'markdown-it';

// html is off: markdown-it escapes any HTML in the text, and it only makes
// links with safe schemes. The output is safe to put in the page.
const md = new MarkdownIt({ html: false, linkify: true, breaks: true });

// Links in a recipe open in a new tab, and do not tell the site where they came from.
const renderLink =
	md.renderer.rules.link_open ??
	((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options));
md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
	tokens[idx].attrSet('target', '_blank');
	tokens[idx].attrSet('rel', 'noopener noreferrer');
	return renderLink(tokens, idx, options, env, self);
};

/** Turns Markdown that a user wrote into safe HTML. */
export function renderMarkdown(text: string): string {
	return md.render(text);
}

const entities: Record<string, string> = {
	'&amp;': '&',
	'&lt;': '<',
	'&gt;': '>',
	'&quot;': '"',
	'&#39;': "'"
};

/** The text of Markdown without its formatting, for a short preview. */
export function markdownText(text: string): string {
	return md
		.render(text)
		.replace(/<[^>]+>/g, '')
		.replace(/&(?:amp|lt|gt|quot|#39);/g, (e) => entities[e])
		.replace(/\s+/g, ' ')
		.trim();
}
