<!--
  The Control tab of a Buddy3D camera: the turn pad, the infrared mode and
  the video quality, each only on a camera that said it has it. The pad turns
  the picture as the person sees it, also on a picture the core turns.
-->
<script lang="ts">
  import { Button } from '@prusa/connect-ui/primitives';
  import ChevronUpIcon from '@lucide/svelte/icons/chevron-up';
  import CameraIcon from '@lucide/svelte/icons/camera';

  import type { Direction, PairedCamera, Quality } from './api';
  import Choice from './choice.svelte';
  import { held } from './held';
  import { cameraTurn } from './image-rotation';

  let {
    paired,
    controls,
    showMovement = true,
    showImage = true,
  }: {
    paired: PairedCamera;
    controls: boolean;
    showMovement?: boolean;
    showImage?: boolean;
  } = $props();

  const { store, t } = held();

  const has = (feature: string): boolean =>
    paired.features?.includes(feature) === true;

  /** The steps the pad turns by, in degrees. */
  const STEPS = [1, 5, 10, 15, 30, 45, 90];
  let step = $state('10');
  const steps = STEPS.map((degrees) => ({
    value: String(degrees),
    label: t('buddy3d.degrees', { degrees }),
  }));

  const pad: readonly {
    direction: Direction;
    key: string;
    rotation: string;
    optical: string;
    place: string;
  }[] = [
    {
      direction: 'up',
      key: 'buddy3d.turnUp',
      rotation: '',
      optical: 'arrow-up',
      place: 'col-start-2 row-start-1',
    },
    {
      direction: 'left',
      key: 'buddy3d.turnLeft',
      rotation: '-rotate-90',
      optical: 'arrow-left',
      place: 'col-start-1 row-start-2',
    },
    {
      direction: 'right',
      key: 'buddy3d.turnRight',
      rotation: 'rotate-90',
      optical: 'arrow-right',
      place: 'col-start-3 row-start-2',
    },
    {
      direction: 'down',
      key: 'buddy3d.turnDown',
      rotation: 'rotate-180',
      optical: 'arrow-down',
      place: 'col-start-2 row-start-3',
    },
  ];
  const rotation = $derived(store.rotation(paired.name));
  // A button shows when the camera can make the turn it sends, which on a
  // picture turned by a quarter is the other axis.
  const turns = $derived(
    pad.filter(({ direction }) => {
      const sent = cameraTurn(direction, rotation);

      return sent === 'left' || sent === 'right'
        ? has('RotationZ')
        : has('RotationX');
    }),
  );
  let requested = $state<Direction | undefined>();
  let announcement = $state('');
  const turn = async (direction: Direction): Promise<void> => {
    if (!controls || store.busy) return;
    requested = direction;
    announcement = '';
    const accepted = await store.control(paired.name, {
      move: {
        direction: cameraTurn(direction, rotation),
        angle: Number(step),
      },
    });
    if (accepted) announcement = t('buddy3d.moveRequested');
    requested = undefined;
  };
  const onkeydown = (event: KeyboardEvent): void => {
    if (event.repeat) {
      if (
        [
          'Enter',
          ' ',
          'ArrowUp',
          'ArrowDown',
          'ArrowLeft',
          'ArrowRight',
        ].includes(event.key)
      )
        event.preventDefault();
      return;
    }
    const keys: Partial<Record<string, Direction>> = {
      ArrowUp: 'up',
      ArrowDown: 'down',
      ArrowLeft: 'left',
      ArrowRight: 'right',
    };
    const direction = keys[event.key];
    const allowed = turns.find((option) => option.direction === direction);
    if (allowed === undefined || !controls || store.busy) return;
    event.preventDefault();
    void turn(allowed.direction);
  };

  const modes = [
    { value: 'auto', label: t('buddy3d.modeAuto') },
    { value: 'day', label: t('buddy3d.modeDay') },
    { value: 'night', label: t('buddy3d.modeNight') },
  ] as const;
  const qualities: readonly { value: Quality; label: string }[] = [
    { value: 'sd', label: t('buddy3d.qualitySD') },
    { value: 'hd', label: t('buddy3d.qualityHD') },
    { value: 'fhd', label: t('buddy3d.qualityFHD') },
  ];
</script>

<div class="flex flex-wrap gap-8" data-part="controls">
  {#if showMovement && turns.length > 0}
    <section class="flex flex-col gap-3" aria-label={t('buddy3d.turn')}>
      <h4 class="font-medium">{t('buddy3d.turn')}</h4>
      <div
        class="camera-pad relative grid size-60 grid-cols-3 grid-rows-3 place-items-center rounded-full border border-foreground/15 bg-background/30 p-3 shadow-inner select-none"
        role="group"
        aria-label={t('buddy3d.turn')}
      >
        <div
          class="pointer-events-none col-start-2 row-start-2 flex size-12 items-center justify-center text-control-on"
          aria-hidden="true"
        >
          <CameraIcon class="size-6" />
        </div>
        {#each turns as option (option.direction)}
          <Button
            size="icon-lg"
            radius="full"
            variant="ghost"
            class={[
              option.place,
              'relative z-10 min-h-touch-target min-w-touch-target bg-foreground/10 text-foreground ring-1 ring-foreground/10 transition-colors ring-inset hover:bg-control-on/20 hover:text-control-on active:bg-control-on/30 active:text-control-on',
              requested === option.direction &&
                'bg-control-on/25 text-control-on',
            ]}
            disabled={!controls || store.busy}
            label={t(option.key)}
            {onkeydown}
            onclick={() => void turn(option.direction)}
          >
            <span
              class="pointer-events-none absolute start-1/2 top-1/2 inline-flex -translate-1/2 rtl:translate-x-1/2"
              aria-hidden="true"
            >
              <span class={['camera-arrow inline-flex', option.optical]}>
                <ChevronUpIcon class={['size-8', option.rotation]} />
              </span>
            </span>
          </Button>
        {/each}
      </div>
      <span role="status" class="sr-only">{announcement}</span>
      <dl
        class="grid max-w-md grid-cols-2 items-center gap-x-4 gap-y-1 border-t border-foreground/10 pt-3 [&_[data-slot=select-trigger]]:min-h-touch-target [&>dd]:justify-self-end"
      >
        <Choice
          label={t('buddy3d.step')}
          value={step}
          items={steps}
          disabled={!controls}
          onchange={(next: string) => (step = next)}
        />
      </dl>
    </section>
  {/if}

  {#if showImage && (has('IrMode') || has('VideoQuality'))}
    <dl
      class={[
        'grid h-fit max-w-md grid-cols-2 gap-x-4',
        showMovement ? 'gap-y-2' : 'w-full gap-y-4',
      ]}
    >
      {#if has('IrMode')}
        <Choice
          stretch={!showMovement}
          label={t('buddy3d.mode')}
          value={paired.status?.mode ?? ''}
          items={modes}
          disabled={!controls || store.busy}
          onchange={(next) => {
            const mode = modes.find((option) => option.value === next);
            if (mode !== undefined)
              void store.control(paired.name, { mode: mode.value });
          }}
        />
      {/if}
      {#if has('VideoQuality')}
        <Choice
          stretch={!showMovement}
          label={t('buddy3d.quality')}
          value={paired.status?.video_quality ?? ''}
          items={qualities}
          disabled={!controls || store.busy}
          onchange={(next) => {
            const quality = qualities.find((option) => option.value === next);
            if (quality !== undefined)
              void store.control(paired.name, { video_quality: quality.value });
          }}
        />
      {/if}
    </dl>
  {/if}

  {#if turns.length === 0 && !has('IrMode') && !has('VideoQuality')}
    <p class="text-muted-foreground">{t('buddy3d.noControls')}</p>
  {/if}
</div>

<style>
  .camera-arrow {
    --camera-arrow-distance: var(--spacing-camera-arrow-offset);
  }
  .arrow-up {
    translate: 0 calc(-1 * var(--camera-arrow-distance));
  }
  .arrow-down {
    translate: 0 var(--camera-arrow-distance);
  }
  .arrow-left {
    translate: calc(-1 * var(--camera-arrow-distance)) 0;
  }
  .arrow-right {
    translate: var(--camera-arrow-distance) 0;
  }
  @media (prefers-reduced-motion: no-preference) {
    .camera-arrow {
      transition: translate var(--duration-camera-arrow)
        var(--ease-camera-arrow);
    }
    .camera-pad
      :global(button:enabled:active:not(:focus-visible) .camera-arrow) {
      --camera-arrow-distance: calc(
        var(--spacing-camera-arrow-offset) + var(--spacing-camera-arrow-press)
      );
      transition-duration: 0s;
    }
  }
</style>
