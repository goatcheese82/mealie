# Contributing

This is a hard fork of Mealie, rewritten in Go and SvelteKit. Changes come in as pull requests to `mealie-next`.

1. Make a branch from `mealie-next`.
2. Read the section of `server/README.md` for the feature that you change, and keep it true.
3. After a change to a migration, a query or an API operation, run `make generate` in `server/` and commit the results.
4. Run the checks: `make check` in `server/`, and `npm run lint`, `npm run check` and `npm test` in `web/`.
5. Open the pull request. Give it a Conventional Commits title, and tell what changes for the people who use the app.

## Writing Style
This guidance applies to all contributor prose. It includes pull request titles, pull request bodies, and commit messages.

**Human authors**: Write naturally. Use short-to-medium sentences, active voice, and direct language. Assume that the reader knows the codebase.

**LLM authors**: Use [ASD-STE100 Simplified Technical English](https://www.asd-ste100.org/) for all text. Use this practical subset:

- Use words from the STE approved-vocabulary dictionary. Technical names that are not in the dictionary can be used as-is (for example `mealie-next`, `make check`, or `internal/safehttp`).
- Use one word for one meaning. Do not vary synonyms for style.
- Use active voice only. Do not use passive constructions.
- Use present or simple past tense. Do not use `-ing` gerunds or participles as nouns.
- Limit procedures to 20 words per sentence. Limit descriptions to 25 words per sentence.
- Put one instruction in each sentence.
- Do not use idioms, metaphors, or hedging.
- Never write transient comments or comments that document point-in-time intent (e.g. notes about what changed, why an edit was made, or what was there before).
- Write comments that document what the code does only when the code is not self-documenting.

The goal is text that each reviewer can understand in one read.

### UI Text
New or changed strings in `web/messages/en-us.json` are what users read, so they follow their own rules. The guidance above applies to contributor prose, not to UI text.

- Write what a person would naturally say on that screen. Read the string out loud in context.
- Text written with an LLM is fine, but it should not sound like it. Avoid filler, marketing tone, and over-explaining.
- Match the existing app. Reuse an existing string when one fits, and use the same terms the rest of the app uses for the same thing.
- Match the capitalization of similar elements.

### Tooltips and Hover
Tooltips and controls that only appear on hover don't work on touch screens, or need an awkward tap to reveal. Never make them the only way to use a feature or see a piece of information.

They're fine as extras. For example, a tooltip can name an icon button or show the full text of a value that's cut off, as long as the user can get to the same thing without hovering.

## License
By contributing, you agree that your contributions will be licensed under the AGPL-3.0 license of the project.
