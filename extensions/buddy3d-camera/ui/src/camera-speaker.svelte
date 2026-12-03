<script lang="ts">
  import {
    Button,
    Popover,
    PopoverTrigger,
    PopoverContent,
  } from '@prusa/connect-ui/primitives';
  import Volume2Icon from '@lucide/svelte/icons/volume-2';
  import type { PairedCamera } from './api';
  import { held } from './held';
  import VolumeSlider from './volume-slider.svelte';

  let { paired, controls }: { paired: PairedCamera; controls: boolean } =
    $props();
  const { t, namespace } = held();
</script>

<Popover
  onOpenChange={async (open) => {
    if (open && document.fullscreenElement !== null)
      await document.exitFullscreen();
  }}
>
  <PopoverTrigger>
    {#snippet child({ props })}
      <Button
        {...props}
        variant="secondary"
        size="icon-lg"
        class="min-h-touch-target min-w-touch-target camera-glass"
        data-part="camera-speaker"
        label={t('buddy3d.volume')}
        disabled={!controls}
      >
        <Volume2Icon class="size-5" aria-hidden="true" />
      </Button>
    {/snippet}
  </PopoverTrigger>
  <PopoverContent
    side="top"
    align="start"
    class="max-h-(--bits-popover-content-available-height) w-72 overflow-y-auto camera-glass"
  >
    <div data-module={namespace}>
      <VolumeSlider {paired} {controls} />
    </div>
  </PopoverContent>
</Popover>
