<!--
  One camera's picture: its still frame and, once a person presses play, its
  live view over it. Play sits in the middle of the picture while the camera
  can stream, and stop in a corner while it does. The Cameras tab, the
  printer's Now tab, the dashboard's camera tile and the printer list's camera
  view all draw a camera this way.
-->
<script lang="ts">
  import PlayIcon from '@lucide/svelte/icons/play';
  import SquareIcon from '@lucide/svelte/icons/square';
  import type { Snippet } from 'svelte';

  import type { Camera } from '../../data';
  import { t } from '../../i18n';
  import { AspectRatio, Button } from '../../primitives';
  import type { CameraPictures, CameraWatch } from './types';
  import WebrtcView from './webrtc-view.svelte';
  import { cameraTools } from './camera-tools.svelte';
  import { turnClasses } from './turn';
  const tools = cameraTools();

  let {
    camera,
    pictures,
    alt,
    watch,
    view,
    playing = $bindable(false),
    class: className,
    children,
    edgeControls = false,
    actions,
  }: {
    camera: Camera;
    pictures: CameraPictures;
    /** What a screen reader says the picture is. */
    alt: string;
    watch?: CameraWatch | undefined;
    /** A module's own live view of the camera, drawn in place of the core's. */
    view?: Snippet<[Camera]> | undefined;
    /** Whether the live view runs. A stream runs only while somebody asked for it. */
    playing?: boolean;
    class?: string | undefined;
    /** Drawn over the picture, such as a badge. */
    children?: Snippet;
    /** Keeps playback controls at the edge in the camera workspace. */
    edgeControls?: boolean;
    actions?: Snippet | undefined;
  } = $props();

  // The last still that loaded. Each one is fetched off screen first, so a
  // camera with no frame yet never shows a broken picture and its alt text.
  let still = $state<string | undefined>(undefined);
  // Derived, so a new pictures object with the same address probes nothing.
  const wanted = $derived(pictures.still);
  const emptyStill = $derived(pictures.stillIsEmpty);
  // The camera whose still last loaded. A camera that showed one and no
  // longer does has lost its feed, which is a problem. A camera that never
  // showed one may only have none yet, so the store is asked what it answered.
  let shown: string | undefined;
  $effect(() => {
    const next = wanted;
    if (next === undefined || !camera.serving) {
      still = undefined;

      return;
    }
    // The still is hidden under a playing live view, so it waits for stop.
    if (live) return;
    // An answer belongs to this run: a newer still, a live view or the
    // picture going away makes it no news.
    let current = true;
    const probe = new Image();
    probe.onload = () => {
      shown = camera.name;
      still = next;
      if (tools) tools.pictureFailed = false;
    };
    // An img reads the empty answer (204) as a failed load, but a camera with
    // no still source, such as one that only streams, or one that has sent
    // nothing yet, is not at fault. So a failed still is asked about, and only
    // a different answer is a problem to report.
    probe.onerror = () => {
      still = undefined;
      const empty = emptyStill;
      if (shown === camera.name || empty === undefined) {
        if (tools) tools.pictureFailed = true;

        return;
      }
      const settle = (isEmpty: boolean): void => {
        if (current && tools) tools.pictureFailed = !isEmpty;
      };
      empty().then(settle, () => {
        settle(false);
      });
    };
    probe.src = next;

    return () => {
      current = false;
      probe.onload = null;
      probe.onerror = null;
    };
  });

  // A module's own view says nothing of whether the camera has anything to
  // show, so it is offered once the camera sent a picture.
  const livable = $derived(
    (view !== undefined && still !== undefined) ||
      pictures.live !== undefined ||
      (camera.watch && watch !== undefined),
  );
  const live = $derived(livable && playing && camera.serving);
  // Whether the last live view did not start, which the picture says until
  // it is played again.
  let stalled = $state(false);
  let confirmed = $state(false);
  $effect(() => {
    if (!camera.serving) {
      playing = false;
      confirmed = false;
    }
  });
  // A live view that plays shows the camera works, so a still that did not
  // load is no problem while it does. The probe runs again when it stops.
  const confirm = (): void => {
    confirmed = true;
    if (tools) tools.pictureFailed = false;
  };
  const fail = (): void => {
    playing = false;
    stalled = true;
    if (tools) tools.liveFailed = true;
  };

  const toggle = (): void => {
    stalled = false;
    if (tools) tools.liveFailed = false;
    confirmed = false;
    playing = !playing;
  };
</script>

{#snippet playback()}
  {#if live}
    <Button
      data-camera-playback=""
      variant="secondary"
      size="icon-md"
      class={edgeControls
        ? 'camera-glass min-h-touch-target w-auto min-w-touch-target gap-2 px-3'
        : 'absolute bottom-2 left-2 z-10'}
      label={t('printerDetailCameras.stop', { camera: camera.name })}
      aria-pressed="true"
      onclick={toggle}
    >
      <SquareIcon aria-hidden="true" />
      {#if edgeControls}<span data-camera-playback-label=""
          >{t('printerCameras.liveStop')}</span
        >{/if}
    </Button>
  {:else if livable}
    <Button
      data-camera-playback=""
      variant="secondary"
      size="icon-lg"
      class={edgeControls
        ? 'camera-glass min-h-touch-target w-auto min-w-touch-target gap-2 px-3'
        : 'absolute top-1/2 left-1/2 z-10 -translate-1/2 shadow-md'}
      label={t('printerDetailCameras.play', { camera: camera.name })}
      aria-pressed="false"
      onclick={toggle}
    >
      <PlayIcon aria-hidden="true" />
      {#if edgeControls}<span data-camera-playback-label=""
          >{t('printerCameras.liveStart')}</span
        >{/if}
    </Button>
  {/if}
{/snippet}

<AspectRatio
  ratio={16 / 9}
  class={['relative overflow-hidden bg-muted', className]}
>
  <!-- The words sit under the pictures, so they show until a picture loads
       over them. A playing live view sits over the still frame: a camera
       that pushes a picture every half minute has an empty stream until its
       next one, and the last still shows through. -->
  {#if still === undefined || !camera.serving}
    <p
      class="absolute inset-0 flex items-center justify-center p-4 text-center text-sm text-muted-foreground"
    >
      {#if !camera.serving}
        {t('printerDetailCameras.notRunningNote')}
      {:else if pictures.still === undefined && !livable}
        {t('printerDetailCameras.none')}
      {:else}
        {t('printerDetailCameras.noPicture')}
      {/if}
    </p>
  {/if}
  {#if camera.serving}
    <!-- The camera does not turn its picture, so the browser turns the still
         and every live view by the rotation its settings name. -->
    <div class="@container-size absolute inset-0">
      <div data-part="camera-turn" class={turnClasses(camera.rotation)}>
        {#if still !== undefined}
          <img
            src={still}
            alt={live ? '' : alt}
            class="absolute inset-0 size-full object-contain"
          />
        {/if}
        {#if live && view !== undefined}
          <div class="absolute inset-0">
            {@render view(camera)}
          </div>
        {:else if live && pictures.live !== undefined}
          <img
            src={pictures.live}
            {alt}
            class="absolute inset-0 size-full object-contain"
            onload={confirm}
            onerror={fail}
          />
        {:else if live && watch !== undefined}
          <WebrtcView
            camera={camera.name}
            label={alt}
            {watch}
            onFail={fail}
            onPlaying={confirm}
          />
        {/if}
      </div>
    </div>
    {#if edgeControls}
      <div
        data-camera-dock=""
        class="absolute start-1/2 bottom-3 z-20 flex -translate-x-1/2 items-center gap-2 rtl:translate-x-1/2"
      >
        {@render playback()}
        {@render actions?.()}
      </div>
    {:else}{@render playback()}{/if}
  {/if}
  {#if edgeControls && live && view === undefined}
    <span
      data-part="camera-live-state"
      role="status"
      class="absolute start-2 top-2 rounded-sm bg-background/90 px-3 py-1 text-xs"
      >{confirmed
        ? t('printerDetailCameras.live')
        : t('printerCameras.connecting')}</span
    >
  {/if}
  {#if stalled}
    <p
      class="absolute inset-x-0 bottom-0 bg-background/80 px-3 py-2 text-sm text-destructive"
    >
      {t('printerDetailCameras.liveFailed')}
    </p>
  {/if}
  {@render children?.()}
</AspectRatio>
