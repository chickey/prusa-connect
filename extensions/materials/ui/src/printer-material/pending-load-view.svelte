<script lang="ts">
  import type { Translate } from '@prusa/connect-ui/i18n';
  import {
    Alert,
    AlertTitle,
    Button,
    FaultAlert,
  } from '@prusa/connect-ui/primitives';
  import { faultText } from '../faults';

  let {
    t,
    label,
    phase,
    writing = false,
    refusal,
    fault,
    onclose,
    onconfirm,
  }: {
    t: Translate;
    label: string;
    phase: 'waiting' | 'check' | 'discarded';
    writing?: boolean;
    refusal?: string | undefined;
    fault?: unknown;
    onclose: () => void;
    onconfirm: () => void;
  } = $props();
</script>

<div class="grid gap-3 p-3">
  <p class="text-sm font-medium">{label}</p>
  <p role="status" class="text-sm text-muted-foreground">
    {t(`materials.load.${phase}`)}
  </p>
  {#if refusal}
    <Alert variant="destructive"><AlertTitle>{refusal}</AlertTitle></Alert>
  {:else if fault !== undefined}
    <FaultAlert fault={faultText(fault, t)} />
  {/if}
  <div class="flex justify-end gap-2">
    <Button size="sm" variant="ghost" disabled={writing} onclick={onclose}
      >{t('primitives.cancel')}</Button
    >
    {#if phase === 'check'}
      <Button size="sm" disabled={writing} onclick={onconfirm}
        >{t('materials.load.confirm')}</Button
      >
    {/if}
  </div>
</div>
