# Mealie web UI (SvelteKit)

The Svelte 5 UI for the Go server in `../server`. It builds to a static single-page app, and the Go binary embeds it.

## Develop

Start the Go server first (see `../server/README.md`), then:

```sh
npm install
npm run dev
```

Vite sends `/api` requests to `http://localhost:9000`. Set `MEALIE_API_URL` to use another server.

## Scripts

| Script                 | Use                                                                 |
| ---------------------- | ------------------------------------------------------------------- |
| `npm run build`        | Build into `../server/internal/web/dist` for the Go binary to embed |
| `npm run check`        | Type check                                                          |
| `npm run lint`         | Prettier and ESLint                                                 |
| `npm test`             | Unit tests (Vitest)                                                 |
| `npm run i18n`         | Compile `messages/` into `src/lib/paraglide`. `npm install` runs it |
| `npm run generate:api` | Regenerate `src/lib/api/schema.d.ts` from `../server/openapi.json`  |

## Conventions

- **API calls:** use the typed client in `src/lib/api/client.ts`. Do not edit `schema.d.ts`; it comes from the server's OpenAPI spec.
- **Components:** shadcn-svelte is set up in `components.json`. Add a component with `npx shadcn-svelte@latest add button`. The code goes into `src/lib/components/ui`, and we own it.
- **Text:** every string a user reads goes in `messages/en-us.json` and is used as `m.key()` from `#lib/paraglide/messages.js`.
- **Colours:** the tokens are in `src/routes/layout.css`, made from the Tapboox palette, for a light and a dark theme. Use the token classes (`bg-card`, `text-muted-foreground`, `text-link`, `text-success`, `bg-destructive`), not a fixed colour such as `text-red-600`, so that both themes stay right. Keep text at a contrast of 4.5:1 or more.
- **Theme:** `src/lib/theme` holds the choice of a person: the same as the device, light or dark. It is kept in the browser. The script in `src/app.html` sets it before the first paint.
