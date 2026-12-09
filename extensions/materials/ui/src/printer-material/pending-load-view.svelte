<script lang="ts">
  import type { Translate } from '@prusa/connect-ui/i18n';
  import {
    Alert,
    AlertDescription,
    Button,
    FaultAlert,
  } from '@prusa/connect-ui/primitives';
  import { faultText } from '../faults';

  let {
    t,
    label,
    phase,
    writing = false,
    reason,
    fault,
    ondismiss,
  }: {
    t: Translate;
    label: string;
    phase: 'waiting' | 'discarded';
    writing?: boolean;
    /** Why the module discarded the choice. */
    reason?: string | undefined;
    fault?: unknown;
    ondismiss: () => void;
  } = $props();
</script>

<div class="grid gap-3 p-3">
  <p class="text-sm font-medium">{label}</p>
  <p role="status" class="text-sm text-muted-foreground">
    {t(`materials.load.${phase}`)}
  </p>
  {#if reason}
    <Alert variant="destructive"
      ><AlertDescription>{reason}</AlertDescription></Alert
    >
  {/if}
  {#if fault !== undefined}
    <FaultAlert fault={faultText(fault, t)} />
  {/if}
  <div class="flex justify-end gap-2">
    <Button
      size="sm"
      variant={phase === 'waiting' ? 'ghost' : 'default'}
      disabled={writing}
      onclick={ondismiss}
      >{phase === 'waiting'
        ? t('materials.load.cancel')
        : t('materials.load.again')}</Button
    >
  </div>
</div>
