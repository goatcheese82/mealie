import createClient from 'openapi-fetch';
import type { paths } from './schema';

/** Typed client for the Mealie API. Types come from the server's OpenAPI spec. */
export const api = createClient<paths>({ baseUrl: '' });
