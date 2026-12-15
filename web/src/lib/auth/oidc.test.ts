import { describe, expect, it } from 'vitest';
import { oidcErrorMessage, oidcStartUrl } from './oidc.js';

describe('oidcStartUrl', () => {
	it('keeps a page of the app', () => {
		expect(oidcStartUrl('/recipes?tag=soup')).toBe(
			'/api/v1/auth/oidc/start?redirect=%2Frecipes%3Ftag%3Dsoup'
		);
	});
	it('drops another site', () => {
		expect(oidcStartUrl('//evil.example')).toBe('/api/v1/auth/oidc/start?redirect=%2F');
		expect(oidcStartUrl(null)).toBe('/api/v1/auth/oidc/start?redirect=%2F');
	});
});

describe('oidcErrorMessage', () => {
	it('names the problem', () => {
		expect(oidcErrorMessage(null, 'Authentik')).toBe('');
		expect(oidcErrorMessage('oidc_denied', 'Authentik')).toContain('Authentik');
		expect(oidcErrorMessage('something_new', 'Authentik')).toBe(
			oidcErrorMessage('oidc_failed', 'Authentik')
		);
	});
});
