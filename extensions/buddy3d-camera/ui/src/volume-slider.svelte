<!--
  The camera's speaker volume. The speaker button's popover and the Device tab
  of the settings both draw this one, so the two sliders look the same.
-->
<script lang="ts">
  import { Label, Slider } from '@prusa/connect-ui/primitives';

  import type { PairedCamera } from './api';
  import { held } from './held';

  let { paired, controls }: { paired: PairedCamera; controls: boolean } =
    $props();
  const { store, t } = held();
  // What the person is dragging to, until the camera's answer is read back.
  // A refresh during the drag replaces `paired` and must not move the thumb.
  let editing = $state<number | undefined>();
  const draft = $derived(editing ?? paired.status?.volume ?? 50);
  const commit = async (volume: number): Promise<void> => {
    await store.control(paired.name, { volume });
    editing = undefined;
  };
</script>

<div class="flex flex-col gap-4" data-part="camera-volume">
  <Label class="font-medium">{t('buddy3d.volume')}</Label>
  <div class="flex min-h-touch-target items-center gap-3">
    <Slider
      type="single"
      value={draft}
      min={5}
      max={100}
      step={5}
      class="min-h-touch-target min-w-24 flex-1"
      aria-label={t('buddy3d.volume')}
      disabled={!controls || store.busy}
      onValueChange={(value: number) => (editing = value)}
      onValueCommit={(value: number) => void commit(value)}
    />
    <span class="w-10 text-end text-sm tabular-nums">{draft}%</span>
  </div>
  <p class="text-xs text-muted-foreground">
    {t('buddy3d.muteUnavailable')}
  </p>
</div>
