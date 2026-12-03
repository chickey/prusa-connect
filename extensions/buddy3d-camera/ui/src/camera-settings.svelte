<!--
  The Settings tab of a Buddy3D camera. The module keeps how often it sends a
  picture and which stream it runs, and tells the camera each time it
  connects. The camera keeps its timelapse and its speaker volume itself, so
  those change only while it is connected.
-->
<script lang="ts">
  import {
    CopyField,
    Label,
    Switch,
  } from '@prusa/connect-ui/primitives';

  import type { PairedCamera, Stream } from './api';
  import Choice from './choice.svelte';
  import { held } from './held';
  import { snapshotIntervals } from './snapshot-intervals';
  import VolumeSlider from './volume-slider.svelte';

  let {
    paired,
    controls,
    section = 'all',
  }: {
    paired: PairedCamera;
    controls: boolean;
    section?: 'all' | 'image' | 'storage' | 'sound';
  } = $props();

  const { store, t } = held();

  const has = (feature: string): boolean =>
    paired.features?.includes(feature) === true;
  const mayChange = $derived(store.mayOperate(paired.name) && !store.busy);
  const live = $derived(controls && !store.busy);

  const chosen = $derived(paired.settings.snapshot_interval);
  const intervals = $derived(
    snapshotIntervals(chosen, store.status?.snapshot_interval, t),
  );

  const stream = $derived<Stream>(paired.settings.stream ?? 'webrtc');
  const streams = $derived<readonly { value: Stream; label: string }[]>([
    { value: 'webrtc', label: t('buddy3d.streamWebRTC') },
    ...(has('RtspStream') || stream === 'rtsp'
      ? [{ value: 'rtsp' as const, label: t('buddy3d.streamRTSP') }]
      : []),
    { value: 'off', label: t('buddy3d.streamOff') },
  ]);
  const rtspURL = $derived(
    paired.status?.rtsp ??
      (paired.status?.address ? `rtsp://${paired.status.address}/live` : ''),
  );

  const TIMELAPSE_INTERVALS = [5, 10, 15, 30, 60, 300];
  const timelapseIntervals = $derived(
    [
      ...new Set([
        ...TIMELAPSE_INTERVALS,
        paired.status?.timelapse_interval ?? 5,
      ]),
    ]
      .sort((a, b) => a - b)
      .map((seconds) => ({
        value: String(seconds),
        label: t('buddy3d.seconds', { seconds }),
      })),
  );
</script>

<div class="flex flex-col gap-4" data-part="settings">
  {#if section === 'all' || section === 'image'}
    <dl class="grid max-w-md grid-cols-2 gap-x-4 gap-y-4">
      <Choice
        stretch
        label={t('buddy3d.interval')}
        value={String(chosen)}
        items={intervals}
        disabled={!mayChange}
        onchange={(next) =>
          void store.saveSettings(paired.name, {
            snapshot_interval: Number(next),
          })}
      />
      <Choice
        stretch
        label={t('buddy3d.stream')}
        value={stream}
        items={streams}
        disabled={!mayChange}
        onchange={(next) => {
          const picked = streams.find((option) => option.value === next);
          if (picked !== undefined)
            void store.saveSettings(paired.name, { stream: picked.value });
        }}
      />
    </dl>
    {#if stream === 'webrtc'}
      <p class="text-muted-foreground">{t('buddy3d.streamWebRTCSaid')}</p>
    {:else if stream === 'rtsp'}
      <p class="text-muted-foreground">{t('buddy3d.streamRTSPSaid')}</p>
      {#if rtspURL !== ''}
        <CopyField
          class="max-w-md"
          label={t('buddy3d.rtspURL')}
          value={rtspURL}
        />
      {/if}
    {:else}
      <p class="text-muted-foreground">{t('buddy3d.streamOffSaid')}</p>
    {/if}
  {/if}
  {#if (section === 'all' || section === 'storage') && has('TimelapseEn')}
    <section class="flex flex-col gap-2" data-part="timelapse">
      {#if paired.status?.timelapse === undefined}<p
          class="text-muted-foreground"
        >
          {t('buddy3d.timelapseUnknown')}
        </p>{:else}
        <Label class="flex w-fit items-center gap-3 font-normal">
          <Switch
            checked={paired.status.timelapse}
            disabled={!live}
            onCheckedChange={(on: boolean) =>
              void store.control(paired.name, { timelapse: on })}
          />
          {t('buddy3d.timelapse')}
        </Label>
      {/if}
      {#if paired.status?.timelapse && has('TimelapseInterval')}
        <dl class="grid max-w-md grid-cols-2 gap-x-4 gap-y-4">
          <Choice
            stretch
            label={t('buddy3d.timelapseInterval')}
            value={String(paired.status.timelapse_interval ?? '')}
            items={timelapseIntervals}
            disabled={!live}
            onchange={(next) =>
              void store.control(paired.name, {
                timelapse_interval: Number(next),
              })}
          />
        </dl>
      {/if}
    </section>
  {/if}

  {#if (section === 'all' || section === 'sound') && has('SpeakerVolume')}
    <section class="max-w-md">
      <VolumeSlider {paired} {controls} />
    </section>
  {/if}
</div>
