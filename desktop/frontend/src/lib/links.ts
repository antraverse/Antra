// The one support link of the free app (the public Antra app's own) (test_public_clean.cjs allows patreon links only here).
export const PATREON_URL = 'https://patreon.com/AntraVerse';
// The community links of the title strip and the sidebar (Star on GitHub, Patreon, Telegram, Discord). Only here may
// these hosts appear (test_public_clean.cjs); Telegram and Discord are the v2 app's own invites.
export const GITHUB_URL = 'https://github.com/antraverse/Antra';
// Where people with a Patreon key learn that keys unlock the separate Antra GO app (the README's comparison).
export const COMPARE_URL = `${GITHUB_URL}#antra-or-antra-go`;
// Antraverse's home page: the landing page for every Antra app (owner 2026-12-31).
export const WEBSITE_URL = 'https://antraverse.app/';
export const TELEGRAM_URL = 'https://t.me/antraaverse';
export const DISCORD_URL = 'https://discord.gg/gAJ3QymUta';
export const COMMUNITY = [
  { id: 'github', url: GITHUB_URL, icon: 'star' },
  { id: 'patreon', url: PATREON_URL, icon: 'heart' },
  { id: 'telegram', url: TELEGRAM_URL, icon: 'send' },
  { id: 'discord', url: DISCORD_URL, icon: 'messages-square' },
] as const;
// The public status page (one row per music service, with an Antra tab and an Antra-GO tab). Go reads its status.json.
export const STATUS_URL = 'https://status.anandserver.cfd/';
