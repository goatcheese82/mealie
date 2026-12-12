# Mealie web UI (SvelteKit)

The Svelte 5 UI for the Go server in `../server`. It builds to a static single-page app, and the Go binary embeds it.

## Develop

Start the Go server first (see `../server/README.md`), then:

```sh
pnpm install
pnpm dev
```

Vite sends `/api` requests to `http://localhost:9000`. Set `MEALIE_API_URL` to use another server.

## Scripts

| Script              | Use                                                                  |
| ------------------- | -------------------------------------------------------------------- |
| `pnpm build`        | Build into `../server/internal/web/dist` for the Go binary to embed  |
| `pnpm check`        | Type check                                                           |
| `pnpm lint`         | Prettier and ESLint                                                  |
| `pnpm test`         | Unit tests (Vitest)                                                  |
| `pnpm i18n`         | Compile `messages/` into `src/lib/paraglide`. `pnpm install` runs it |
| `pnpm generate:api` | Regenerate `src/lib/api/schema.d.ts` from `../server/openapi.json`   |

## Conventions

- **API calls:** use the typed client in `src/lib/api/client.ts`. Do not edit `schema.d.ts`; it comes from the server's OpenAPI spec.
- **Components:** shadcn-svelte is set up in `components.json`. Add a component with `pnpm dlx shadcn-svelte@latest add button`. The code goes into `src/lib/components/ui`, and we own it.
- **Text:** every string a user reads goes in `messages/en-us.json` and is used as `m.key()` from `#lib/paraglide/messages.js`.
