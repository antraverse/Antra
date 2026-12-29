<script lang="ts">
  // Settings > Sources & sync: the Soulseek switch, its live state (Go SoulseekStatus, polled while shown and on)
  // and the account. The password is only sent to Go, never read back.
  import { onDestroy } from 'svelte';
  import { CATALOG } from '../../lib/settingsCatalog';
  import { SoulseekStatus, SetSoulseekAccount, OpenSoulseekWeb } from '../../lib/api';
  import { toast } from '../../lib/toast';
  import { t } from '../../lib/i18n';
  import Row from './Row.svelte';
  import Switch from '../ui/Switch.svelte';
  import Field from '../ui/Field.svelte';

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  let { prefs, saved, set }: { prefs: Record<string, any>; saved: Record<string, number>; set: (k: string, v: unknown) => void } = $props();
  const row = CATALOG.find((r) => r.key === 'soulseek_enabled')!;

  type Status = { state: string; detail: string; user: string; web_url: string; web_user: string; web_pass: string };
  let st = $state<Status | null>(null);
  let user = $state('');
  let pass = $state('');
  let busy = $state(false);
  let timer: ReturnType<typeof setInterval> | undefined;

  async function poll() { try { st = (await SoulseekStatus()) as Status; } catch { /* keep the last */ } }
  $effect(() => {
    clearInterval(timer);
    void poll();
    if (prefs.soulseek_enabled) timer = setInterval(poll, 2000);
  });
  onDestroy(() => clearInterval(timer));

  const line = $derived.by(() => {
    if (!prefs.soulseek_enabled || !st) return t('settings.slsk_off');
    if (st.state === 'off') return t('settings.slsk_idle');
    return t(`settings.slsk_${st.state}`, { user: st.user, detail: st.detail });
  });

  async function saveAccount() {
    busy = true;
    try { await SetSoulseekAccount(user, pass); pass = ''; toast(t('settings.slsk_saved')); await poll(); }
    catch (e) { toast(t('settings.slsk_save_failed', { why: String(e) }), { tone: 'error' }); }
    finally { busy = false; }
  }
</script>

<div class="jump" data-key="soulseek_enabled">
  <Row label={row.label} help={row.help} saved={saved.soulseek_enabled}>
    <Switch label={prefs.soulseek_enabled ? t('settings.on') : t('settings.off')} name={row.label} checked={!!prefs.soulseek_enabled} onchange={(v) => set('soulseek_enabled', v)} />
    <p class="t-12 ink-3" class:bad={st?.state === 'error'} role="status">{t('settings.slsk_state')}: {line}</p>
    {#if prefs.soulseek_enabled && st?.state === 'ready' && st.web_url}
      <div class="web">
        <button class="btn quiet" onclick={() => void OpenSoulseekWeb().catch(() => {})}>{t('settings.slsk_web')}</button>
        <span class="t-12 ink-3">{t('settings.slsk_web_help', { user: st.web_user, pass: st.web_pass })}</span>
      </div>
    {/if}
  </Row>
</div>

{#if prefs.soulseek_enabled}
  <div class="jump" data-key="soulseek_account">
    <Row label={t('settings.slsk_account')} help={t('settings.slsk_account_help')}>
      <div class="acct">
        <Field label={t('settings.slsk_user')} bind:value={user} placeholder={st?.user ?? ''} />
        <Field label={t('settings.slsk_pass')} type="password" bind:value={pass} />
        <button class="btn quiet" disabled={busy} onclick={saveAccount}>{t('settings.slsk_save')}</button>
      </div>
    </Row>
  </div>
{/if}

<style>
  .jump { border-radius: 22px; scroll-margin: 24px; }
  .bad { color: var(--negative); }
  .web { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
  .acct { display: flex; gap: 12px; align-items: flex-end; flex-wrap: wrap; }
</style>
