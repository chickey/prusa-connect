<!--
  The Buddy3D controls over the picture of one camera (ADR-20261126-hkw).
  Over a small picture it shows only a timelapse that is recording. Over a
  full one it shows how the camera is doing, its snapshot, speaker and
  movement controls, and a cog that opens its settings: the picture, the
  card, the device and, until the camera has used its token, how to pair it.
  Over a Buddy3D camera not paired yet it offers to pair one.
-->
<script lang="ts">
  import {
    Alert,
    AlertDescription,
    Badge,
    Button,
    Checkbox,
    ConfirmDialog,
    Field,
    Input,
    Label,
    Select,
    Switch,
    SelectTrigger,
    SelectContent,
    SelectItem,
    Popover,
    PopoverTrigger,
    PopoverContent,
    DetailTabs,
    toast,
  } from '@prusa/connect-ui/primitives';
  import { onDestroy, tick } from 'svelte';
  import { CameraSettingsPanel, cameraTools } from '@prusa/connect-ui/shell';
  import { snapshotIntervals } from './snapshot-intervals';

  import CameraIcon from '@lucide/svelte/icons/camera';
  import MoveIcon from '@lucide/svelte/icons/move';
  import RotateCwIcon from '@lucide/svelte/icons/rotate-cw';
  import sdCard from './assets/sd-card.svg';
  import WifiIcon from '@lucide/svelte/icons/wifi';
  import WifiOffIcon from '@lucide/svelte/icons/wifi-off';
  import TimerIcon from '@lucide/svelte/icons/timer';
  import cog from './assets/slicer-cog.svg';
  import CameraStorage from './camera-storage.svelte';
  import CameraSpeaker from './camera-speaker.svelte';
  import {
    capacity,
    sdStateKey,
    storageOf,
    timelapseReadyOf,
  } from './storage';
  import { cameraProblems, setupBlocked } from './camera-problems';
  import CameraControls from './camera-controls.svelte';
  import CameraInfo from './camera-info.svelte';
  import CameraSettings from './camera-settings.svelte';
  import { held } from './held';
  import { saveFile, sdcardCfg, tar } from './pairing';

  let { camera }: { camera: string } = $props();

  const { store, t, namespace } = held();
  const tools = cameraTools();
  const problemSource = () =>
    cameraProblems(paired, store.status, store.readFailed).map((problem) => ({
      id: problem.id,
      severity: problem.severity,
      message: t(problem.key),
    }));
  const registerProblems = (): (() => void) | undefined => {
    if (!tools) return;
    tools.problemSource = problemSource;
    return () => {
      if (tools.problemSource === problemSource)
        tools.problemSource = undefined;
    };
  };
  const registerCapture = (): (() => void) | undefined => {
    if (!tools) return;
    tools.content = capture;
    return () => {
      if (tools.content === capture) tools.content = undefined;
    };
  };
  onDestroy(store.watch());

  // A camera added a moment ago is not in the declarations read when the tab
  // opened, so they are read again for it.
  $effect(() => {
    if (!store.declares(camera)) void store.loadDeclared();
  });

  const paired = $derived(store.pairedAs(camera));
  const interval = $derived(
    paired?.settings.snapshot_interval === 0
      ? store.status?.snapshot_interval
      : paired?.settings.snapshot_interval,
  );

  $effect(() => {
    if (paired !== undefined && !tools?.overview) store.askOperate(camera);
  });

  // The controls are offered only to a person who may operate the camera,
  // while it is connected to take them.
  const controls = $derived(
    paired?.connected === true && store.mayOperate(camera),
  );
  // The button stays while the camera restarts, disabled, so the person sees
  // the restart where they asked for it.
  const restarts = $derived(
    (controls || store.restarting(camera)) &&
      paired?.features?.includes('CameraReboot') === true,
  );

  const offer = $derived(
    paired === undefined && store.mayConfigure && store.isMine(camera),
  );
  const problem = $derived(store.problemFor === camera ? store.problem : '');
  // A camera added a moment ago is not paired, and a paired one waits for
  // the file on its card. Both say so over the picture, with the way on.
  const unpaired = $derived(
    offer || (paired !== undefined && !paired.bound),
  );

  // The camera answers a picture with a frame later, so the person hears
  // the request went out.
  const takePicture = async (): Promise<void> => {
    if (await store.snapshot(camera))
      toast.success(t('buddy3d.snapshotRequested'));
  };
  const restart = async (): Promise<void> => {
    const back = await store.restart(camera, () =>
      toast.info(t('buddy3d.restartSent')),
    );
    if (back === true) toast.success(t('buddy3d.restartDone'));
    else if (back === false) toast.warning(t('buddy3d.restartLost'));
  };
  const pair = async (): Promise<void> => {
    if (offer && (await store.setUp(camera)) === undefined) return;
    await openSettings('image');
  };

  let setWifi = $state<boolean>(false);
  let ssid = $state('');
  let password = $state('');
  let customTime = $state<boolean>(false);
  let timeServer = $state('');
  // The camera asks a time server on port 123 only, so a port is refused.
  const badTimeServer = $derived(
    customTime && (timeServer.trim() === '' || timeServer.includes(':')),
  );

  const blocked = $derived(setupBlocked(store.status, store.readFailed));

  // The camera reads everything from one local_cfg.tar on its SD card: where
  // to send, the certificate, the Wi-Fi and the token. The archive is made
  // here, so the Wi-Fi password never reaches the server. With no Wi-Fi or
  // time server named, the camera keeps its own. Each download pairs again
  // under a new token, so the 15 minutes start now. The token shown may be
  // one whose time ran out, or one kept from a camera removed under the
  // same name.
  const saveLocalCfg = async (): Promise<void> => {
    const token = await store.setUp(camera);
    if (token === undefined) return;
    const srvCfg = store.status?.srv_cfg ?? '';
    const archive = tar([
      {
        name: 'srv_cfg.txt',
        text: customTime
          ? `${srvCfg}\nNTP_SERVER=${timeServer.trim()}\n`
          : srvCfg,
      },
      { name: 'self-signed.pem', text: await store.certificate() },
      {
        name: 'sdcard_cfg.txt',
        text: setWifi
          ? sdcardCfg(ssid.trim(), password, token)
          : sdcardCfg('', '', token),
      },
    ]);
    saveFile('local_cfg.tar', archive, 'application/x-tar');
  };

  const text = (
    value: string,
    set: (next: string) => void,
    type = 'text',
  ): Record<string, unknown> => ({
    value,
    type,
    autocomplete: 'off',
    oninput: (event: Event & { currentTarget: HTMLInputElement }) => {
      set(event.currentTarget.value);
    },
  });

  const lastFrame = $derived(
    paired?.last_frame === undefined
      ? t('buddy3d.never')
      : new Date(paired.last_frame).toLocaleString(),
  );
  let settingsOpen = $state(false);
  let timelapseOpen = $state(false);
  const dismissTimelapse = (node: HTMLElement): (() => void) => {
    const outside = (event: PointerEvent): void => {
      if (event.target instanceof Node && !node.contains(event.target))
        timelapseOpen = false;
    };
    const escape = (event: KeyboardEvent): void => {
      if (event.key !== 'Escape') return;
      event.preventDefault();
      event.stopPropagation();
      node
        .querySelector<HTMLElement>('[data-part="timelapse-expand"]')
        ?.focus();
      timelapseOpen = false;
    };
    document.addEventListener('pointerdown', outside);
    node.addEventListener('keydown', escape);
    return () => {
      document.removeEventListener('pointerdown', outside);
      node.removeEventListener('keydown', escape);
    };
  };

  let settingsTab = $state('image');
  const leaveFullscreen = async (): Promise<void> => {
    if (document.fullscreenElement !== null) await document.exitFullscreen();
  };
  const openSettings = async (tab: string): Promise<void> => {
    await leaveFullscreen();
    settingsTab = tab;
    settingsOpen = true;
  };
  const storage = $derived(paired ? storageOf(paired) : undefined);
  const has = (feature: string): boolean =>
    paired?.features?.includes(feature) === true;
  const sized = (mb: number): string => capacity(mb, t);
  const capacityText = $derived.by(() => {
    if (storage?.free === undefined) return t('buddy3d.spaceUnknown');
    if (storage.total === undefined)
      return t('buddy3d.freeCapacity', { free: sized(storage.free) });
    return t('buddy3d.freeOfCapacity', {
      free: sized(storage.free),
      total: sized(storage.total),
    });
  });
  const sdState = $derived(t(sdStateKey(paired)));
  const timelapseId = $props.id();
  const timelapseReady = $derived(timelapseReadyOf(paired));
  const timelapseRunning = $derived(
    paired?.status?.timelapse === true && timelapseReady,
  );
  let clock = $state(Date.now());
  const elapsed = $derived.by(() => {
    const since = store.timelapseSince(camera);
    if (since === undefined) return '—';
    const seconds = Math.max(0, Math.floor((clock - since) / 1000));
    const digits = new Intl.NumberFormat(undefined, {
      minimumIntegerDigits: 2,
      useGrouping: false,
    });
    return [
      Math.floor(seconds / 3600),
      Math.floor(seconds / 60) % 60,
      seconds % 60,
    ]
      .map((value) => digits.format(value))
      .join(':');
  });
  $effect(() => {
    if (!timelapseRunning) return;
    const timer = setInterval(() => {
      clock = Date.now();
    }, 1000);
    return () => clearInterval(timer);
  });
  const compactCapacity = $derived.by(() => {
    if (storage?.free === undefined) return '—';
    if (storage.total === undefined)
      return sized(storage.free);
    return t('buddy3d.compactCapacity', {
      free: sized(storage.free),
      total: sized(storage.total),
    });
  });
  const sdLabel = $derived(
    t('buddy3d.sdSummary', { capacity: capacityText, state: sdState }),
  );
  const intervalChoices = $derived(
    snapshotIntervals(
      paired?.settings.snapshot_interval ?? 0,
      store.status?.snapshot_interval,
      t,
    ),
  );
  const intervalText = $derived.by(() => {
    if (interval === 255) return t('buddy3d.intervalOff');
    if (interval === undefined) return '—';
    return t('buddy3d.compactSeconds', { seconds: interval });
  });
</script>

{#snippet sdReading()}
  <span
    class="slicer-icon inline-block size-6 shrink-0 bg-current @max-md/buddy-camera:hidden"
    style:--icon={`url("${sdCard}")`}
    aria-hidden="true"
  ></span>
  <span
    class={[
      'font-medium tabular-nums @max-md/buddy-camera:hidden!',
      storage?.low && 'text-destructive',
    ]}>{capacityText}</span
  >
  <span
    class="hidden flex-col items-start text-xs leading-tight @max-md/buddy-camera:flex"
  >
    <span
      class={['font-medium tabular-nums', storage?.low && 'text-destructive']}
      >{compactCapacity}</span
    ><span class="text-muted-foreground">{t('buddy3d.sdFree')}</span>
  </span>
{/snippet}
{#snippet capture()}
  <svelte:boundary>
    <span data-module={namespace} class="contents">
      {#if paired}<Button
          variant="secondary"
          size="icon-lg"
          class="min-h-touch-target min-w-touch-target camera-glass"
          label={t('buddy3d.snapshot')}
          disabled={store.busy || !paired.connected}
          onclick={() => void takePicture()}
          ><CameraIcon class="size-5" aria-hidden="true" /></Button
        >{/if}
    </span>{#snippet failed()}<span role="status" class="text-xs"
        >{t('buddy3d.actionsUnavailable')}</span
      >{/snippet}
  </svelte:boundary>
{/snippet}

<span class="contents" {@attach registerProblems}>
  {#if paired !== undefined || offer}
    {#if tools?.overview}
      {#if unpaired}
        <p
          data-part="buddy3d-pairing"
          class="absolute start-1/2 top-1/2 max-w-xs -translate-1/2 rounded-sm camera-glass px-3 py-2 text-center text-xs rtl:translate-x-1/2"
        >
          {t(offer ? 'buddy3d.notPairedShort' : 'buddy3d.notSetUpShort')}
        </p>
      {/if}
      {#if timelapseRunning}
        <div
          data-part="camera-overview-status"
          class="pointer-events-auto absolute start-2 top-2 inline-flex items-center camera-glass rounded-sm"
          {@attach timelapseOpen ? dismissTimelapse : undefined}
        >
          <Button
            data-part="timelapse-expand"
            variant="ghost"
            size="compact"
            class="h-8 min-h-0 gap-2 border-0 bg-transparent px-2.5 py-0 text-xs text-foreground"
            title={t(
              store.timelapseSince(camera) === undefined
                ? 'buddy3d.timelapseStartUnknown'
                : 'buddy3d.timelapseElapsedHint',
            )}
            aria-expanded={timelapseOpen}
            onclick={() => {
              timelapseOpen = !timelapseOpen;
              if (timelapseOpen) store.askOperate(camera);
            }}
          >
            <span
              class="timelapse-record size-3 shrink-0 rounded-full"
              aria-hidden="true"
            ></span>
            {#if timelapseOpen}
              {t('buddy3d.timelapseShort')}
            {:else}
              <span class="sr-only">{t('buddy3d.timelapse')}</span>
              <span class="tabular-nums">{elapsed}</span>
            {/if}
          </Button>
          {#if timelapseOpen}
            <div class="flex items-center gap-2 pe-2">
              {#key `${String(paired?.status?.timelapse)} ${store.problem}`}
              <Switch
                id={timelapseId}
                size="md"
                aria-label={t('buddy3d.timelapse')}
                checked={paired?.status?.timelapse === true}
                disabled={!controls ||
                  !has('TimelapseEn') ||
                  paired?.status?.timelapse === undefined ||
                  store.busy}
                onCheckedChange={async (on: boolean) => {
                  const focused = document.activeElement;
                  if (await store.control(camera, { timelapse: on })) {
                    timelapseOpen = false;
                    await tick();
                    // The switch went with the chip, so focus goes back to
                    // the camera rather than to the page.
                    if (
                      !on &&
                      (document.activeElement === document.body ||
                        document.activeElement === focused)
                    )
                      tools.focus();
                  }
                }}
              />
              {/key}
              {#if store.problem && store.problemFor === camera}
                <Alert variant="destructive"
                  ><AlertDescription>{store.problem}</AlertDescription></Alert
                >
              {/if}
            </div>
          {/if}
        </div>
      {/if}
    {:else}
      <div
        class="@container/buddy-camera pointer-events-none absolute inset-0 text-sm"
        data-part="buddy3d"
        {@attach registerCapture}
      >
        <div
          class="camera-reading pointer-events-auto absolute start-2 top-2 flex min-h-touch-target items-center gap-1 camera-glass ps-0 text-xs"
          data-part="camera-reading"
        >
          <span
            class="flex min-h-touch-target items-center justify-center px-2 @max-xs/buddy-camera:hidden"
          >
            {#if paired?.connected}<WifiIcon
                class="size-4 text-success @max-xs/buddy-camera:hidden"
                aria-label={t('buddy3d.connected')}
              />{:else}<WifiOffIcon
                class="size-4 @max-xs/buddy-camera:hidden"
                aria-label={t('buddy3d.offline')}
              />{/if}
          </span><span
            aria-hidden="true"
            class="h-5 w-px shrink-0 bg-foreground/20 @max-xs/buddy-camera:hidden"
          ></span>
          {#key `${String(paired?.settings.snapshot_interval)} ${store.problem}`}
            <Select
              value={String(paired?.settings.snapshot_interval ?? 0)}
              items={intervalChoices}
              disabled={!paired || !store.mayOperate(camera) || store.busy}
              onOpenChange={(open) => {
                if (open) void leaveFullscreen();
              }}
              onValueChange={(next) =>
                void store.saveSettings(camera, {
                  snapshot_interval: Number(next),
                })}
            >
              <SelectTrigger
                size="sm"
                aria-label={t('buddy3d.snapshotInterval')}
                class="min-h-touch-target gap-1 text-xs focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset [&>svg:last-child]:size-4"
              >
                <TimerIcon
                  class="size-4 text-muted-foreground @max-xs/buddy-camera:hidden"
                  aria-hidden="true"
                /><span class="tabular-nums">{intervalText}</span>
              </SelectTrigger>
              <SelectContent
                >{#each intervalChoices as item (item.value)}<SelectItem
                    value={item.value}
                    label={item.label}>{item.label}</SelectItem
                  >{/each}</SelectContent
              >
            </Select>
          {/key}
        </div>
        <div
          class={[
            'camera-status pointer-events-auto absolute end-2 bottom-3 flex items-center gap-2',
            settingsOpen && 'opacity-0',
          ]}
          aria-hidden={settingsOpen}
        >
          <div
            data-part="camera-recording"
            class="inline-flex items-center camera-glass"
          >
            {#if paired && has('TimelapseEn')}
              {#key `${String(paired.status?.timelapse)} ${store.problem}`}
                <Label
                  data-part="timelapse-control"
                  for={timelapseId}
                  class="timelapse-control flex min-h-touch-target min-w-touch-target cursor-pointer items-center gap-3 px-3 text-sm"
                  title={sdState}
                >
                  <span
                    aria-hidden="true"
                    class={[
                      'size-3 shrink-0 rounded-full',
                      paired.status?.timelapse && timelapseReady
                        ? 'timelapse-record'
                        : 'bg-muted-foreground',
                    ]}
                  ></span>
                  {#if !timelapseRunning}
                    <span>{t('buddy3d.timelapseShort')}</span>
                  {/if}
                  {#if timelapseRunning}
                    <span
                      data-part="timelapse-elapsed"
                      class="tabular-nums"
                      title={t(
                        store.timelapseSince(camera) === undefined
                          ? 'buddy3d.timelapseStartUnknown'
                          : 'buddy3d.timelapseElapsedHint',
                      )}>{elapsed}</span
                    >
                  {/if}
                  {#if paired.status?.timelapse === undefined}
                    <Button
                      id={timelapseId}
                      size="icon-md"
                      variant="ghost"
                      label={t('buddy3d.timelapseUnknown')}
                      tabindex={settingsOpen ? -1 : undefined}
                      onclick={() => void openSettings('storage')}
                      ><span class="font-medium">?</span></Button
                    >
                  {:else}
                    <Switch
                      id={timelapseId}
                      size="md"
                      aria-label={t('buddy3d.timelapse')}
                      checked={paired.status.timelapse}
                      disabled={!controls || store.busy}
                      tabindex={settingsOpen ? -1 : undefined}
                      onCheckedChange={async (on: boolean) => {
                        // The {#key} above draws a new switch once the
                        // camera's answer is read, so focus moves to it.
                        const focused =
                          document.activeElement?.id === timelapseId;
                        await store.control(camera, { timelapse: on });
                        await tick();
                        if (focused) document.getElementById(timelapseId)?.focus();
                      }}
                    />
                  {/if}
                </Label>
              {/key}
            {/if}
            {#if paired && has('TimelapseEn')}
              <span
                data-part="recording-divider"
                aria-hidden="true"
                class="h-6 w-px shrink-0 bg-foreground/20"
              ></span>
            {/if}
            {#if paired !== undefined}
              <Button
                variant="ghost"
                size="control"
                class="min-h-touch-target gap-1 px-3 py-1 text-xs @max-md/buddy-camera:px-1"
                aria-label={sdLabel}
                title={sdLabel}
                onclick={() => openSettings('storage')}
                data-part="sd-status"
                tabindex={settingsOpen ? -1 : undefined}
              >
                {@render sdReading()}
              </Button>
            {/if}
          </div>
          <Button
            variant="secondary"
            size="icon-lg"
            class="min-h-touch-target min-w-touch-target camera-glass"
            label={t('buddy3d.cameraSettings')}
            tabindex={settingsOpen ? -1 : undefined}
            onclick={() => openSettings('image')}
          >
            <span
              class="slicer-icon inline-block size-6 shrink-0 bg-current"
              style:--icon={`url("${cog}")`}
              aria-hidden="true"
            ></span>
          </Button>
        </div>

        {#if problem !== ''}<Alert
            variant="destructive"
            class="pointer-events-auto absolute start-3 end-3 top-16 bg-background/95"
            ><AlertDescription>{problem}</AlertDescription></Alert
          >{/if}
        {#if unpaired && !settingsOpen}
          <div
            data-part="buddy3d-pairing"
            class="pointer-events-auto absolute start-1/2 top-1/2 flex max-w-sm -translate-1/2 flex-col items-center gap-3 rounded-md camera-glass p-4 text-center rtl:translate-x-1/2"
          >
            <p>{t(offer ? 'buddy3d.notPaired' : 'buddy3d.notSetUp')}</p>
            <Button size="md" disabled={store.busy} onclick={() => void pair()}
              >{t(offer ? 'buddy3d.setUp' : 'buddy3d.finishSetUp')}</Button
            >
          </div>
        {/if}
        <div
          class="camera-actions pointer-events-auto absolute start-2 bottom-3 flex items-center gap-2"
        >
          {#if has('RotationZ') || has('RotationX')}
            <Popover
              onOpenChange={(open) => {
                if (open) void leaveFullscreen();
              }}
            >
              <PopoverTrigger>
                {#snippet child({ props })}
                  <Button
                    {...props}
                    variant="secondary"
                    size="icon-lg"
                    class="min-h-touch-target min-w-touch-target camera-glass"
                    label={t('buddy3d.cameraControls')}
                    disabled={!controls}
                  >
                    <MoveIcon class="size-4" aria-hidden="true" />
                  </Button>
                {/snippet}
              </PopoverTrigger>
              <PopoverContent
                side="top"
                align="start"
                class="flex max-h-(--bits-popover-content-available-height) w-auto flex-col gap-4 overflow-y-auto camera-glass"
              >
                <div data-module={namespace} class="flex flex-col gap-4">
                  {#if paired && (has('RotationZ') || has('RotationX'))}<CameraControls
                      {paired}
                      {controls}
                      showImage={false}
                    />{/if}
                </div>
              </PopoverContent>
            </Popover>
          {/if}
          {#if paired}<Button
              variant="secondary"
              size="icon-lg"
              class="min-h-touch-target min-w-touch-target camera-glass"
              label={t('buddy3d.rotate')}
              disabled={store.busy || !store.mayConfigure}
              onclick={() => void store.turnPicture(camera)}
              ><RotateCwIcon class="size-4" aria-hidden="true" /></Button
            >{/if}
          {#if paired && has('SpeakerVolume')}<CameraSpeaker
              {paired}
              {controls}
            />{/if}
          {#if !tools}{@render capture()}{/if}
        </div>
      </div>
      <CameraSettingsPanel
        bind:open={settingsOpen}
        title={t('buddy3d.cameraSettings')}
        description={`${camera}
${t('buddy3d.lastFrame', { when: lastFrame })}`}
      >
        {#snippet metadata()}
          {#if paired !== undefined}
            <div
              class="flex flex-wrap items-center justify-between gap-2 text-sm"
            >
              {#if store.restarting(camera)}<Badge variant="secondary"
                  >{t('buddy3d.restarting')}</Badge
                >{:else}<Badge
                  variant={paired.connected ? 'success' : 'secondary'}
                  >{paired.connected
                    ? t('buddy3d.connected')
                    : t('buddy3d.offline')}</Badge
                >{/if}
              <span
                class="flex items-center gap-1 text-muted-foreground"
                aria-label={sdLabel}
                title={sdLabel}>{@render sdReading()}</span
              >
            </div>
          {/if}
        {/snippet}
        <div class="flex flex-col gap-5">
          {#if problem !== ''}<Alert variant="destructive"
              ><AlertDescription>{problem}</AlertDescription></Alert
            >{/if}
          {#if paired !== undefined}
            {#snippet imagePanel()}
              <div
                class="flex flex-col gap-6"
                data-part="camera-image-settings"
              >
                <CameraControls {paired} {controls} showMovement={false} />
                <CameraSettings {paired} {controls} section="image" />
                <div class="flex justify-end border-t border-border/60 pt-5">
                  <Button
                    size="md"
                    disabled={store.busy || !paired.connected}
                    onclick={() => void takePicture()}
                    ><CameraIcon class="size-4" aria-hidden="true" />{t(
                      'buddy3d.snapshot',
                    )}</Button
                  >
                </div>
              </div>
            {/snippet}
            {#snippet storagePanel()}
              <div class="flex flex-col gap-6">
                <CameraStorage {paired} />
                {#if has('TimelapseEn')}
                  <div class="border-t border-border/60 pt-5">
                    <CameraSettings {paired} {controls} section="storage" />
                  </div>
                {/if}
              </div>
            {/snippet}
            {#snippet devicePanel()}
              <div
                class="flex flex-col gap-6"
                data-part="camera-device-settings"
              >
                <CameraInfo {paired} {controls} showStorage={false} />
                {#if has('SpeakerVolume')}
                  <div class="border-t border-border/60 pt-5">
                    <CameraSettings {paired} {controls} section="sound" />
                  </div>
                {/if}
                {#if restarts || store.mayConfigure}
                  <section
                    class="flex flex-col gap-3 border-t border-border/60 pt-5"
                  >
                    <h4 class="text-sm font-medium">
                      {t('buddy3d.deviceActions')}
                    </h4>
                    <div class="flex flex-wrap gap-3">
                      {#if restarts}
                        <ConfirmDialog
                          title={t('buddy3d.restartTitle')}
                          description={t('buddy3d.restartSaid')}
                          confirmLabel={t('buddy3d.restart')}
                          variant="confirm"
                          onConfirm={() => void restart()}
                        >
                          {#snippet trigger({ props })}<Button
                              {...props}
                              variant="secondary"
                              size="md"
                              disabled={store.busy ||
                                store.restarting(camera)}
                              >{t(
                                store.restarting(camera)
                                  ? 'buddy3d.restarting'
                                  : 'buddy3d.restart',
                              )}</Button
                            >{/snippet}
                        </ConfirmDialog>
                      {/if}
                      {#if store.mayConfigure}<Button
                          variant="ghost"
                          size="md"
                          disabled={store.busy}
                          onclick={() => void store.forget(camera)}
                          >{t('buddy3d.forget')}</Button
                        >{/if}
                    </div>
                  </section>
                {/if}
              </div>
            {/snippet}
            <DetailTabs
              segmented
              active={settingsTab}
              onChange={(tab: string) => (settingsTab = tab)}
              tabs={[
                {
                  id: 'image',
                  label: t('buddy3d.imageTab'),
                  panel: imagePanel,
                },
                {
                  id: 'storage',
                  label: t('buddy3d.sdCard'),
                  panel: storagePanel,
                },
                {
                  id: 'device',
                  label: t('buddy3d.deviceTab'),
                  panel: devicePanel,
                },
              ]}
            />
            {#if paired.problem}<p class="text-destructive">
                {paired.problem}
              </p>{/if}
            {#if !paired.bound && paired.token !== undefined}
              <section
                class="flex flex-col gap-3 rounded-md border p-4"
                data-part="setup"
              >
                <h3 class="font-medium">
                  {t('buddy3d.setupTitle', { name: camera })}
                </h3>
                <p>{t('buddy3d.instructions')}</p>
                <div class="flex flex-col gap-2">
                  <Label class="flex w-fit items-center gap-2 font-normal">
                    <Checkbox bind:checked={setWifi} />
                    {t('buddy3d.setWifi')}
                  </Label>
                  {#if setWifi}
                    <div class="grid gap-3 sm:grid-cols-2">
                      <Field
                        label={t('buddy3d.ssid')}
                        control={Input}
                        controlProps={text(ssid, (next) => (ssid = next))}
                      />
                      <Field
                        label={t('buddy3d.password')}
                        control={Input}
                        controlProps={text(
                          password,
                          (next) => (password = next),
                          'password',
                        )}
                      />
                    </div>
                  {/if}
                </div>
                <div class="flex flex-col gap-2">
                  <Label class="flex w-fit items-center gap-2 font-normal">
                    <Checkbox bind:checked={customTime} />
                    {t('buddy3d.customTime')}
                  </Label>
                  {#if customTime}
                    <Field
                      class="max-w-xs"
                      label={t('buddy3d.timeServer')}
                      control={Input}
                      description={t('buddy3d.timeServerSaid')}
                      controlProps={{
                        ...text(timeServer, (next) => (timeServer = next)),
                        placeholder: '192.168.1.1',
                      }}
                    />
                  {/if}
                </div>
                <div>
                  <Button
                    size="sm"
                    disabled={(setWifi && ssid.trim() === '') ||
                      !store.status?.srv_cfg ||
                      badTimeServer ||
                      store.busy}
                    onclick={() => void saveLocalCfg()}
                  >
                    {t('buddy3d.saveLocalCfg')}
                  </Button>
                  {#if blocked}<p class="text-destructive" data-part="blocked">
                      {t(blocked.key)}. {t('buddy3d.check.incomplete')}
                    </p>{/if}
                </div>
                <p class="text-muted-foreground">
                  {t('buddy3d.tokenShown', { token: paired.token })}
                </p>
              </section>
            {/if}
          {:else}
            <form
              class="flex flex-col gap-3"
              onsubmit={(event) => {
                event.preventDefault();
                void store.setUp(camera);
              }}
            >
              <p class="text-muted-foreground">{t('buddy3d.offer')}</p>
              <div>
                <Button type="submit" size="sm" disabled={store.busy}>
                  {t('buddy3d.setUp')}
                </Button>
              </div>
            </form>
          {/if}
        </div>
      </CameraSettingsPanel>
    {/if}
  {/if}
</span>

<style>
  [data-part='camera-overview-status'] :global([data-part='timelapse-expand']) {
    block-size: calc(var(--spacing) * 11);
    padding-inline: calc(var(--spacing) * 4);
  }

  /* The interval sits in the glass of the reading, so the trigger draws no
     field of its own. A scoped rule outranks the field the trigger paints. */
  .camera-reading :global([data-slot='select-trigger']) {
    border: 0;
    background-color: transparent;
    padding-inline: calc(var(--spacing) * 2);
  }
  .camera-reading :global([data-slot='select-trigger']:hover) {
    background-color: color-mix(in oklch, var(--foreground) 10%, transparent);
  }
  @container buddy-camera (width < 20rem) {
    .camera-reading :global([data-slot='select-trigger']) {
      padding-inline: var(--spacing);
    }
  }

  @container buddy-camera (width < 32rem) {
    .camera-reading {
      inset-block-start: calc(100% + var(--spacing) * 2);
    }
    .camera-status {
      inset-block-start: calc(
        100% + var(--spacing-camera-mobile-row) * 2 + var(--spacing) * 2
      );
      inset-block-end: auto;
    }
    .camera-reading {
      inset-inline-start: 0;
    }
    .camera-status {
      inset-inline-end: 0;
      gap: var(--spacing);
    }
    .camera-status :global(.timelapse-control) {
      padding-inline: calc(var(--spacing) * 2);
      gap: calc(var(--spacing) * 2);
    }
    .camera-actions {
      inset-block-start: calc(
        100% + var(--spacing-camera-mobile-row) + var(--spacing) * 2
      );
      inset-block-end: auto;
      inset-inline-start: 0;
      gap: calc(var(--spacing) * 2);
    }
  }
  .timelapse-record {
    background: var(--destructive);
    animation: timelapse-record var(--duration-camera-record) ease-in-out
      infinite;
  }
  @keyframes timelapse-record {
    0%,
    100% {
      opacity: 1;
    }
    50% {
      opacity: 0.35;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .timelapse-record {
      animation: none;
    }
  }
  .slicer-icon {
    mask: var(--icon) center / contain no-repeat;
  }
</style>
