/**
 * Formats a number of seconds as "1 hr 5 min" in the given locale.
 * Seconds show only below one minute.
 */
export function formatDuration(seconds: number, locale: string): string {
	const unit = (value: number, name: 'day' | 'hour' | 'minute' | 'second') =>
		new Intl.NumberFormat(locale, { style: 'unit', unit: name, unitDisplay: 'short' }).format(
			value
		);
	if (seconds < 60) return unit(Math.max(0, Math.round(seconds)), 'second');
	const minutes = Math.round(seconds / 60);
	const parts: string[] = [];
	const days = Math.floor(minutes / 1440);
	const hours = Math.floor((minutes % 1440) / 60);
	if (days) parts.push(unit(days, 'day'));
	if (hours) parts.push(unit(hours, 'hour'));
	if (minutes % 60) parts.push(unit(minutes % 60, 'minute'));
	return parts.join(' ');
}

/** The time to show: the cook's own text, or the seconds when there is no text. */
export function timeText(text: string, seconds: number | undefined, locale: string): string {
	if (text) return text;
	return seconds ? formatDuration(seconds, locale) : '';
}
