/** Settings maturity tags. Omit when stable. */
export type SettingMaturity = 'new' | 'beta' | 'wip' | 'dev';

/** Public-facing tags (Settings chrome / try-feature counts). `dev` stays internal. */
export type SettingMaturityPublic = 'new' | 'beta' | 'wip';

/** Section headers use `tag` (full label); nested/sub settings use `dot`. */
export type SettingMaturityVariant = 'tag' | 'dot';

export const settingMaturityLabel: Record<SettingMaturity, string> = {
	new: 'New',
	beta: 'Beta',
	wip: 'WIP',
	dev: 'Dev',
};

export const settingMaturityHint: Record<SettingMaturity, string> = {
	new: 'Recently added',
	beta: 'Usable, still settling',
	wip: 'Work in progress',
	dev: 'Development builds only',
};

/** Dot / tag fill — same palette for both variants. */
export const settingMaturityDotClass: Record<SettingMaturity, string> = {
	new: 'bg-primary-500',
	beta: 'bg-secondary-500',
	wip: 'bg-tertiary-500',
	dev: 'bg-warning-500',
};

export const settingMaturityTagClass: Record<SettingMaturity, string> = {
	new: 'border-primary-500/40 text-primary-700-300',
	beta: 'border-secondary-500/40 text-secondary-700-300',
	wip: 'border-tertiary-500/40 text-tertiary-700-300',
	dev: 'border-warning-500/40 text-warning-700-300',
};
