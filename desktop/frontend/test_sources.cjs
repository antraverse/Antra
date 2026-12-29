/* Sources screen (src/lib/sources.ts, views/Sources/Sources.svelte, components/sources/Compare.svelte): every source in
   Settings' order is listed, live state is never guessed (loading, error and unknown stay apart, a new status word is not
   green), "in your settings" follows Auto/Custom exactly, the Antra-GO rows all have copy, and the screen is wired into
   the router, the sidebar and Settings > About. Run: node test_sources.cjs (from frontend) */
const fs = require('fs'), path = require('path'), vm = require('vm'), esbuild = require('esbuild');
const out = esbuild.buildSync({ entryPoints: [path.join(__dirname, 'src/lib/sources.ts')], bundle: true, format: 'cjs', platform: 'node', write: false,
  absWorkingDir: __dirname, logLevel: 'silent' });
const g = { module: { exports: {} }, console, Object, Array, JSON, Number, String, Intl, RegExp };
g.exports = g.module.exports;
vm.runInNewContext(out.outputFiles[0].text, g, {});
const S = g.module.exports;
const src = (p) => fs.readFileSync(path.join(__dirname, 'src', p), 'utf8');
const strings = JSON.parse(src('locales/en/sources.json'));
let fail = 0, n = 0;
const ok = (l, c, d) => { n++; if (!c) { fail++; console.log('FAIL', l, d === undefined ? '' : JSON.stringify(d)); } };
const by = (id) => S.SOURCES.find((s) => s.id === id);

// the list is Settings' list (lib/sourceOrder CUSTOM_SOURCES = Go's format.Sources)
const order = src('lib/sourceOrder.ts').match(/CUSTOM_SOURCES = \[([^\]]+)\]/)[1].match(/'(\w+)'/g).map((x) => x.slice(1, -1));
ok('every Settings source is listed once, in Settings order', JSON.stringify(S.SOURCES.map((s) => s.id)) === JSON.stringify(order), S.SOURCES.map((s) => s.id));
ok('Soulseek runs on this computer: no web probe', !by('soulseek').probe);
ok('gateway sources are the five the gateway serves', JSON.stringify(S.SOURCES.filter((s) => s.kind === 'gateway').map((s) => s.id)) === '["tidal","qobuz","amazon","deezer","apple"]');
const goStatus = fs.readFileSync(path.join(__dirname, '../app_status.go'), 'utf8');
ok('direct probe labels match Go directHosts', S.SOURCES.filter((s) => s.kind === 'direct' && s.id !== 'soulseek').every((s) => s.probe && goStatus.includes(`Label: "${s.probe}"`)));

// quality text
ok('hi-res text', S.qualityText(by('qobuz').best) === 'FLAC · 24-bit / 192 kHz', S.qualityText(by('qobuz').best));
ok('16-bit with rate', S.qualityText(by('deezer').best) === 'FLAC · 16-bit / 44.1 kHz');
ok('bit depth without a known rate says "up to"', S.qualityText(by('apple').best) === 'ALAC · up to 24-bit');
ok('lossy codec alone', S.qualityText(by('youtube').best) === 'Opus' && by('youtube').best.lossless === false);

// in your settings
ok('unknown prefs = not known yet', S.useOf(null, 'tidal') === null);
ok('auto: on unless skipped', S.useOf({ source_mode: 'auto', disabled_sources: ['tidal'] }, 'tidal').on === false && S.useOf({ disabled_sources: ['tidal'] }, 'qobuz').on === true);
ok('auto: no rank', S.useOf({}, 'qobuz').rank === null);
const custom = { source_mode: 'custom', source_order: ['qobuz', 'bogus', 'deezer', 'qobuz'], disabled_sources: ['qobuz'] };
ok('custom: rank from the cleaned order, skip list ignored', S.useOf(custom, 'qobuz').on && S.useOf(custom, 'qobuz').rank === 1 && S.useOf(custom, 'deezer').rank === 2);
ok('custom: not chosen = off', S.useOf(custom, 'tidal').on === false && S.useOf(custom, 'tidal').rank === null);
ok('jump goes to the row that changes it', S.settingFor(custom) === 'sources#source_order' && S.settingFor({}) === 'sources#disabled_sources' && S.settingFor(null) === 'sources#disabled_sources');
const ss = src('components/settings/SourceOrder.svelte');
ok('both jump targets exist in Settings', ss.includes('data-key="source_order"') && ss.includes('data-key="disabled_sources"'));
ok('ordinals', ['1st', '2nd', '3rd', '4th', '11th', '22nd'].join() === [1, 2, 3, 4, 11, 22].map(S.ordinal).join());

// live state
const tidal = by('tidal'), yt = by('youtube');
ok('gateway: loading before the first answer', S.liveOf(tidal, undefined) === 'loading');
ok('gateway: an error is not a state guess', S.liveOf(tidal, { err: 'x', services: { tidal: { status: 'operational' } } }) === 'error');
ok('gateway: down stays down', S.liveOf(tidal, { services: { tidal: { status: 'down' } } }) === 'down');
ok('gateway: not on the page = unknown', S.liveOf(tidal, { services: {} }) === 'unknown');
ok('status words map', S.levelOf('operational') === 'ok' && S.levelOf('degraded') === 'slow' && S.levelOf('partial_outage') === 'slow' && S.levelOf('major_outage') === 'down');
ok('restocking is its own state, never green', S.levelOf('restocking') === 'restocking'
  && S.liveOf(tidal, { services: { tidal: { status: 'restocking' } } }) === 'restocking'
  && S.working(['restocking', 'ok']).ok === 1);
ok('a new status word is unknown, never green', S.levelOf('maintenance') === 'unknown' && S.levelOf(undefined) === 'unknown' && S.levelOf('') === 'unknown');
ok('direct: not checked until asked', S.liveOf(yt, undefined, undefined) === 'unchecked');
ok('direct: checking', S.liveOf(yt, undefined, null) === 'loading');
ok('direct: probe ok / failed / missing', S.liveOf(yt, undefined, [{ label: 'YouTube Music', stage: 'ok' }]) === 'ok'
  && S.liveOf(yt, undefined, [{ label: 'YouTube Music', stage: 'tls' }]) === 'down' && S.liveOf(yt, undefined, []) === 'unknown');
ok('working counts only ok', JSON.stringify(S.working(['ok', 'down', 'unknown', 'ok', 'slow'])) === '{"ok":2,"total":5}');
ok('uptime text', S.uptimeText(99.86) === '99.9%' && S.uptimeText(100) === '100%' && S.uptimeText(1.25) === '1.3%' && S.uptimeText(undefined) === '' && S.uptimeText(NaN) === '');
for (const st of ['loading', 'ok', 'slow', 'down', 'unknown', 'error', 'unchecked']) ok(`live word for ${st}`, typeof strings.live[st] === 'string');

// Antra or Antra-GO
ok('every compare row has label, free and go copy', S.COMPARE_ROWS.every((r) => ['label', 'free', 'go'].every((k) => typeof strings.compare[r]?.[k] === 'string' && strings.compare[r][k].length)));
ok('pools and status tabs are live, not "coming"', /served first/.test(strings.compare.pools.go) && !/coming|rolling out/.test(JSON.stringify(strings.compare)));
ok('no uptime promise for Antra-GO', /not guaranteed/.test(strings.compare.busy.go) && !/guarantee/i.test(JSON.stringify(strings).replace('not guaranteed', '')));
ok('no Tidal promise anywhere in the copy', !/tidal/i.test(JSON.stringify(strings)));

// wiring
const comp = src('components/sources/Compare.svelte'), view = src('views/Sources/Sources.svelte');
ok('compare links out only through COMPARE_URL with OpenExternal', comp.includes('OpenExternal(COMPARE_URL)') && !/https?:\/\//.test(comp));
ok('status page link through lib/links', view.includes('OpenExternal(STATUS_URL)') && !/https?:\/\//.test(view));
ok('the view shows the compare card and the live checks', view.includes('<Compare') && view.includes('SourceHealth()') && view.includes('GatewayStatus()') && view.includes('DiagnoseNetwork()'));
ok('tables have captions and row headers', view.includes('<caption') && view.includes('scope="row"') && comp.includes('<caption') && comp.includes('scope="row"'));
ok('motion has a reduced fallback', /prefers-reduced-motion: reduce/.test(view) && /data-motion='still'/.test(view));
ok('routed and lazily loaded', src('lib/route.ts').includes("'sources'") && src('lib/views.ts').includes("sources: () => import('../views/Sources/Sources.svelte')") && src('App.svelte').includes("$route.name === 'sources'"));
ok('in the sidebar with its label and icon', src('components/shell/Sidebar.svelte').includes("['sources', 'shell.nav.sources', 'server']") && JSON.parse(src('locales/en/shell.json')).nav.sources === 'Sources' && src('lib/icons.ts').includes('"server":'));
ok('Settings > About opens the comparison', src('views/Settings/About.svelte').includes("go('sources', 'compare')"));

console.log(fail ? `sources: ${fail} of ${n} FAILED` : `sources: ${n}/${n} ok`);
process.exit(fail ? 1 : 0);
