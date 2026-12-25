import type { components } from '#lib/api/schema.js';
import { m } from '#lib/paraglide/messages.js';

export type TodoLink = components['schemas']['TodoLinkOut'];
export type TodoList = components['schemas']['TodoListOut'];

/**
 * Says why the sign-in at Microsoft did not work. The server sends the
 * browser back to the page with the reason in `?error=`.
 */
export function connectErrorText(code: string | null): string {
	switch (code) {
		case null:
		case '':
			return '';
		case 'session':
			return m.mstodo_error_session();
		case 'state':
			return m.mstodo_error_state();
		case 'denied':
			return m.mstodo_error_denied();
		case 'refused':
			return m.mstodo_error_refused();
		case 'unreachable':
			return m.mstodo_error_unreachable();
		default:
			return m.mstodo_error_failed();
	}
}

/** Says what is wrong with a link, or nothing when its last check worked. */
export function linkProblemText(link: Pick<TodoLink, 'problem' | 'detail'>): string {
	if (link.problem === 'list_gone') return m.mstodo_problem_list_gone();
	if (link.problem === 'failed') return m.mstodo_problem_failed({ detail: link.detail }).trim();
	return '';
}

/**
 * The lists of Microsoft To Do that a new link can use: a list has one
 * link at most.
 */
export function freeTodoLists(lists: TodoList[]): TodoList[] {
	return lists.filter((l) => !l.linked);
}
