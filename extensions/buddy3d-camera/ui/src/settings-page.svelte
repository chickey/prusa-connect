<script lang="ts">
  import CameraIcon from '@lucide/svelte/icons/camera';
  import PencilIcon from '@lucide/svelte/icons/pencil';
  import {
    Alert,
    AlertDescription,
    Badge,
    Button,
    ListingToolbar,
    ListingSearch,
    Input,
    viewModes,
  } from '@prusa/connect-ui/primitives';
  import { onDestroy, tick } from 'svelte';
  import { printerHref } from '@prusa/connect-ui/shell';
  import type { PairedCamera } from './api';
  import { held } from './held';
  import { snapshotIntervals } from './snapshot-intervals';
  import buddyImage from './assets/buddy3d.webp';
  import coreImage from './assets/buddy3d-core-one.webp';

  const { store, t, host } = held();
  onDestroy(store.watch());
  let view = $state('rows');
  let query = $state('');
  let unassignedOnly = $state(false);
  const renameId = $props.id();
  let renaming = $state<string | undefined>(undefined);
  let draftName = $state('');
  $effect(() => {
    for (const camera of store.cameras) {
      if (camera.features?.includes('CameraName'))
        store.askOperate(camera.name);
    }
  });
  const startRename = async (camera: PairedCamera): Promise<void> => {
    draftName = camera.status?.name ?? camera.name;
    renaming = camera.name;
    await tick();
    const input = document.getElementById(renameId);
    if (input instanceof HTMLInputElement) {
      input.focus();
      input.select();
    }
  };
  const finishRename = async (): Promise<void> => {
    const name = renaming;
    renaming = undefined;
    await tick();
    if (name)
      document
        .querySelector<HTMLElement>(
          `[data-camera="${CSS.escape(name)}"] [data-rename-camera]`,
        )
        ?.focus();
  };
  const saveName = async (camera: string): Promise<void> => {
    if (await store.control(camera, { name: draftName.trim() }))
      await finishRename();
  };
  const printerOf = (camera: PairedCamera): string => camera.printer;
  const printerName = (id: string): string =>
    host.fleet.device(id)?.name ?? t('buddy3d.printerUnavailable');
  const imageOf = (camera: PairedCamera): string | undefined => {
    if (camera.model === 'Buddy3D CORE One') return coreImage;
    if (camera.model === 'Buddy3D') return buddyImage;
    return undefined;
  };
  const unassigned = $derived(
    store.cameras.filter((camera) => !printerOf(camera)).length,
  );
  const cameras = $derived(
    store.cameras.filter((camera) => {
      const printer = printerOf(camera);
      return (
        (!unassignedOnly || !printer) &&
        `${camera.name} ${camera.status?.name ?? ''} ${printer ? printerName(printer) : ''}`
          .toLocaleLowerCase()
          .includes(query.toLocaleLowerCase().trim())
      );
    }),
  );
  const when = (value: string | undefined): string =>
    value === undefined ? t('buddy3d.never') : new Date(value).toLocaleString();
  const clear = (): void => {
    query = '';
    unassignedOnly = false;
  };
</script>

<div class="@container/cameras flex flex-col gap-4">
  {#if store.status !== undefined}
    <section
      class="flex flex-wrap items-center gap-2 text-sm text-muted-foreground"
      data-part="server"
    >
      <p>
        {t('buddy3d.address', {
          address: `${store.status.address}:${String(store.status.port)}`,
        })}
      </p>
      <Badge variant={store.status.listening ? 'success' : 'destructive'}
        >{t(
          store.status.listening ? 'buddy3d.listening' : 'buddy3d.notListening',
        )}</Badge
      >
      {#if store.status.problem}<p class="text-destructive">
          {store.status.problem}
        </p>{/if}
    </section>
  {/if}
  {#if store.problem !== ''}<Alert variant="destructive"
      ><AlertDescription>{store.problem}</AlertDescription></Alert
    >{/if}
  {#if !store.loaded}<p class="text-sm text-muted-foreground" role="status">
      {t('buddy3d.loadingCameras')}
    </p>
  {:else if store.cameras.length === 0 && !store.readFailed}<p
      class="text-sm text-muted-foreground"
    >
      {t('buddy3d.noneAnywhere')}
    </p>
  {:else if store.cameras.length > 0}
    <div class="flex flex-wrap items-center gap-2 text-sm">
      <span class="font-medium"
        >{t('buddy3d.cameraCount', { count: store.cameras.length })}</span
      >
      {#if unassigned > 0}<Badge variant="secondary"
          >{t('buddy3d.unassignedCount', { count: unassigned })}</Badge
        >{/if}
    </div>
    <ListingToolbar
      filtersActive={query !== '' || unassignedOnly}
      onClearFilters={clear}
      toggles={[
        {
          id: 'unassigned',
          label: t('buddy3d.unassignedOnly'),
          pressed: unassignedOnly,
          onPressedChange: (next: boolean) => {
            unassignedOnly = next;
          },
        },
      ]}
      view={{
        value: view,
        onValueChange: (next: string) => {
          view = next;
        },
        options: viewModes(['rows', 'cards']),
        label: t('buddy3d.cameraList'),
      }}
    >
      {#snippet search()}<ListingSearch
          value={query}
          onValue={(next: string) => {
            query = next;
          }}
          label={t('buddy3d.searchCameras')}
          placeholder={t('buddy3d.searchPlaceholder')}
        />{/snippet}
    </ListingToolbar>
    <div
      class={view === 'cards' ? 'camera-cards gap-3' : 'flex flex-col gap-2'}
      data-part="camera-list"
      data-view={view}
    >
      {#each cameras as camera (camera.name)}
        {@const printer = printerOf(camera)}
        {@const image = imageOf(camera)}
        {@const canPreview =
          camera.connected &&
          camera.bound &&
          !camera.problem &&
          !store.readFailed &&
          store.status?.ready === true &&
          store.status.listening &&
          !store.status.problem &&
          printer !== '' &&
          printer === camera.printer &&
          host.fleet.device(printer) !== undefined}
        {@const canRename =
          camera.connected &&
          camera.bound &&
          !camera.problem &&
          !store.readFailed &&
          store.status?.ready === true &&
          store.status.listening &&
          !store.status.problem &&
          store.mayOperate(camera.name) &&
          camera.features?.includes('CameraName') === true}
        <section
          class={[
            'rounded-card border border-border bg-card text-card-foreground',
            view === 'cards' ? 'flex flex-col' : 'flex flex-row flex-wrap',
          ]}
          data-part="camera"
          data-camera={camera.name}
        >
          <div
            class={[
              'rounded-card flex shrink-0 items-center justify-center overflow-hidden',
              view === 'cards' ? 'm-4 mb-0 h-64' : 'm-3 h-40 w-40',
            ]}
          >
            {#if image}<img
                src={image}
                alt={camera.model ?? ''}
                class="size-full object-contain"
                loading="lazy"
              />{:else}<CameraIcon
                class="size-10 text-muted-foreground"
                aria-label={t('buddy3d.modelUnknown')}
              />{/if}
          </div>
          <div class="flex min-w-0 flex-1 basis-64 flex-col gap-3 p-4">
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="min-w-0">
                {#if renaming === camera.name}
                  <form
                    class="flex max-w-full flex-wrap items-center gap-2"
                    aria-label={t('buddy3d.renameCamera', {
                      name: camera.status?.name ?? camera.name,
                    })}
                    onsubmit={(event) => {
                      event.preventDefault();
                      if (
                        canRename &&
                        draftName.trim() &&
                        draftName.trim() !== camera.status?.name &&
                        !store.busy
                      )
                        void saveName(camera.name);
                    }}
                  >
                    <Input
                      id={renameId}
                      class="w-64 max-w-full"
                      size="sm"
                      aria-label={t('buddy3d.name')}
                      onkeydown={(event: KeyboardEvent) => {
                        if (event.key === 'Escape' && !store.busy) {
                          event.preventDefault();
                          void finishRename();
                        }
                      }}
                      maxlength={32}
                      value={draftName}
                      disabled={store.busy || !canRename}
                      oninput={(
                        event: Event & { currentTarget: HTMLInputElement },
                      ) => {
                        draftName = event.currentTarget.value;
                      }}
                    />
                    <Button
                      type="submit"
                      size="sm"
                      variant="secondary"
                      pending={store.busy}
                      disabled={!canRename ||
                        !draftName.trim() ||
                        draftName.trim() === camera.status?.name}
                      >{t('buddy3d.rename')}</Button
                    >
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      disabled={store.busy}
                      onclick={() => {
                        void finishRename();
                      }}>{t('buddy3d.cancelRename')}</Button
                    >
                  </form>
                {:else}
                  <div class="flex flex-wrap items-center gap-2">
                    <h3 class="text-sm font-semibold break-words">
                      {#if canPreview}
                        <a
                          href={`${printerHref(printer, 'cameras')}#camera-${encodeURIComponent(camera.name)}`}
                          class="rounded-sm text-primary underline underline-offset-4 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                          >{camera.status?.name ?? camera.name}</a
                        >
                      {:else}
                        {camera.status?.name ?? camera.name}
                      {/if}
                    </h3>
                    {#if canRename}<Button
                        size="icon-sm"
                        variant="ghost"
                        data-rename-camera=""
                        label={t('buddy3d.renameCamera', {
                          name: camera.status?.name ?? camera.name,
                        })}
                        disabled={store.busy}
                        onclick={() => {
                          void startRename(camera);
                        }}><PencilIcon class="size-4" /></Button
                      >{/if}
                  </div>
                {/if}
                <p class="mt-2 text-xs text-muted-foreground">
                  {camera.model ?? t('buddy3d.modelUnknown')}
                </p>
              </div>
              <Badge variant={camera.connected ? 'success' : 'secondary'}
                >{t(
                  camera.connected ? 'buddy3d.connected' : 'buddy3d.offline',
                )}</Badge
              >
            </div>
            <div
              class="flex flex-wrap items-center gap-2 text-sm"
              data-part="assignment"
            >
              <span class="text-muted-foreground">{t('buddy3d.assigned')}</span>
              {#if printer}
                <span class="min-w-0 font-medium break-words"
                  >{printerName(printer)}</span
                >
              {:else}
                <Badge variant="secondary">{t('buddy3d.unassigned')}</Badge>
              {/if}
            </div>
            <div
              class="flex flex-wrap gap-x-5 gap-y-1 border-t border-border pt-3 text-xs text-muted-foreground"
            >
              <p>{t('buddy3d.lastFrame', { when: when(camera.last_frame) })}</p>
              {#if camera.status?.firmware}<p>
                  {t('buddy3d.firmware')}: {camera.status.firmware}
                </p>{/if}
              <p>
                {t('buddy3d.snapshotInterval')}: {snapshotIntervals(
                  camera.settings.snapshot_interval,
                  store.status?.snapshot_interval,
                  t,
                ).find(
                  (option) =>
                    option.value === String(camera.settings.snapshot_interval),
                )?.label}
              </p>
              {#if camera.status?.temperature !== undefined}<p>
                  {t('buddy3d.temperature')}: {t('buddy3d.celsius', {
                    degrees: Math.round(camera.status.temperature),
                  })}{#if !camera.connected}
                    · {t('buddy3d.lastReported')}{/if}
                </p>{/if}
            </div>
            {#if camera.problem}<p class="text-sm text-destructive">
                {camera.problem}
              </p>{/if}
            {#if store.orphaned(camera.name)}
              <div
                class="flex flex-wrap items-center gap-3 border-t border-border pt-3 text-sm"
                data-part="orphaned"
              >
                <p class="text-muted-foreground">{t('buddy3d.orphaned')}</p>
                {#if store.mayConfigure}<Button
                    size="sm"
                    variant="secondary"
                    disabled={store.busy}
                    onclick={() => void store.forget(camera.name)}
                    >{t('buddy3d.forget')}</Button
                  >{/if}
              </div>
            {/if}
          </div>
        </section>
      {/each}
    </div>
    {#if cameras.length === 0}<p class="text-sm text-muted-foreground">
        {t('buddy3d.noMatches')}
      </p>
      <Button variant="link" onclick={clear}>{t('buddy3d.clearFilters')}</Button
      >{/if}
  {/if}
</div>

<style>
  .camera-cards {
    display: grid;
    grid-template-columns: repeat(
      auto-fill,
      minmax(min(100%, calc(var(--spacing) * 112)), 1fr)
    );
  }
</style>
