<!--
  The How to tab on this module's page under Settings, Extensions: what a
  camera needs, and each step from adding it to its first picture. A settings
  pane takes no props, and the host draws it with no heading, so the pane
  names itself.
-->
<script lang="ts">
  import {
    CopyButton,
    Input,
    Label,
    SettingsPane,
  } from '@prusa/connect-ui/primitives';
  import { onDestroy } from 'svelte';

  import CircleCheckIcon from '@lucide/svelte/icons/circle-check';
  import CircleXIcon from '@lucide/svelte/icons/circle-x';

  import { setupChecks } from './camera-problems';
  import { held } from './held';

  const { store, t } = held();
  const addressId = $props.id();
  onDestroy(store.watch());

  const checks = $derived(
    store.status === undefined ? [] : setupChecks(store.status),
  );
  const address = $derived(
    !store.status?.address
      ? undefined
      : `${store.status.address}:${String(store.status.port)}`,
  );
</script>

<SettingsPane title={t('howTo.title')} edged>
  <div
    class="grid max-w-3xl gap-section-gap p-panel-padding-mobile @lg/pane:p-panel-padding"
    data-part="how-to"
  >
    <p class="text-body">{t('howTo.intro')}</p>

    {#if store.status !== undefined}
      <section class="text-body grid gap-3" data-part="setup">
        <h3 class="font-medium">{t('buddy3d.check.title')}</h3>
        <ul class="flex flex-col gap-1.5">
          {#each checks as check (check.id)}
            <li class="flex gap-2" data-check={check.id} data-ok={check.ok}>
              {#if check.ok}<CircleCheckIcon
                  class="size-4 shrink-0 text-success"
                  aria-hidden="true"
                />{:else}<CircleXIcon
                  class="size-4 shrink-0 text-destructive"
                  aria-hidden="true"
                />{/if}
              <div>
                <p>
                  <span class="sr-only"
                    >{t(
                      check.ok ? 'buddy3d.checkPassed' : 'buddy3d.checkFailed',
                    )}</span
                  >{t(check.key, check.values)}
                </p>
                {#if check.fix}<p class="text-destructive">
                    {t(check.fix)}
                  </p>
                  {#if check.id === 'listening' && store.status.problem}<p
                      class="text-muted-foreground"
                    >
                      {store.status.problem}
                    </p>{/if}{:else if check.hint}<p
                    class="text-muted-foreground"
                  >
                    {t(check.hint)}
                  </p>{/if}
              </div>
            </li>
          {/each}
        </ul>
        {#if store.status.problem && checks.every((check) => check.ok)}<p
            class="text-destructive"
          >
            {store.status.problem}
          </p>{/if}
      </section>
    {/if}

    <section class="grid gap-3" data-part="needs">
      <h3 class="font-medium">{t('howTo.needs.title')}</h3>
      <ul class="text-body grid list-disc gap-2 ps-5 text-muted-foreground">
        <li>{t('howTo.needs.firmware')}</li>
        <li>{t('howTo.needs.card')}</li>
        <li>
          {t('howTo.needs.network')}
          {#if address !== undefined}
            <div class="mt-2 flex max-w-xs flex-col gap-2">
              <Label for={addressId}>{t('howTo.address')}</Label>
              <div class="flex gap-2">
                <Input
                  id={addressId}
                  readonly
                  value={address}
                  class="font-mono"
                  onfocus={(event: FocusEvent) => {
                    (event.currentTarget as HTMLInputElement).select();
                  }}
                />
                <CopyButton value={address} size="icon-lg" />
              </div>
            </div>
          {/if}
        </li>
        <li>{t('howTo.needs.port')}</li>
        <li>{t('howTo.needs.time')}</li>
      </ul>
    </section>

    <section class="grid gap-3" data-part="steps">
      <h3 class="font-medium">{t('howTo.steps.title')}</h3>
      <ol class="text-body grid list-decimal gap-2 ps-5 text-muted-foreground">
        <li>{t('howTo.steps.add')}</li>
        <li>{t('howTo.steps.pair')}</li>
        <li>{t('howTo.steps.wifi')}</li>
        <li>{t('howTo.steps.timeServer')}</li>
        <li>{t('howTo.steps.download')}</li>
        <li>{t('howTo.steps.card')}</li>
        <li>{t('howTo.steps.start')}</li>
      </ol>
    </section>

    <section class="grid gap-3" data-part="after">
      <h3 class="font-medium">{t('howTo.after.title')}</h3>
      <ul class="text-body grid list-disc gap-2 ps-5 text-muted-foreground">
        <li>{t('howTo.after.picture')}</li>
        <li>{t('howTo.after.settings')}</li>
        <li>{t('howTo.after.live')}</li>
        <li>{t('howTo.after.operate')}</li>
      </ul>
    </section>

    <section class="grid gap-3" data-part="trouble">
      <h3 class="font-medium">{t('howTo.trouble.title')}</h3>
      <ul class="text-body grid list-disc gap-2 ps-5 text-muted-foreground">
        <li>{t('howTo.trouble.token')}</li>
        <li>{t('howTo.trouble.time')}</li>
        <li>{t('howTo.trouble.live')}</li>
      </ul>
    </section>
  </div>
</SettingsPane>
