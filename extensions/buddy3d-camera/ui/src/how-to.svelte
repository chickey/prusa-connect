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

  import { held } from './held';

  const { store, t } = held();
  const addressId = $props.id();
  onDestroy(store.watch());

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
        <li>{t('howTo.trouble.listening')}</li>
        <li>{t('howTo.trouble.live')}</li>
      </ul>
    </section>
  </div>
</SettingsPane>
