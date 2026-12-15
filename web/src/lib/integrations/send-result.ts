import type { components } from '#lib/api/schema.js';
import { m } from '#lib/paraglide/messages.js';

export type SendResult = components['schemas']['SendResultOut'];

/** Says in a sentence why an address did not take the data. */
export function problemText(problem: string, status: number): string {
	if (problem === 'blocked') return m.send_problem_blocked();
	if (problem === 'status') return m.send_problem_status({ status });
	return m.send_problem_unreachable();
}
