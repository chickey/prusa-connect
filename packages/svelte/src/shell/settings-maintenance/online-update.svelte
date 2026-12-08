<script lang="ts">
  import ClockIcon from '@lucide/svelte/icons/clock';

  import {
    PAIRING_NEEDED_FAULT,
    servedByPortal,
    UPGRADE_SERVER_LIMITED_FAULT,
  } from '../../data';
  import {
    describeFault,
    formatBytes,
    formatDateTime,
    formatDuration,
    t,
  } from '../../i18n';
  import {
    Alert,
    AlertDescription,
    AlertTitle,
    Badge,
    Button,
    Collapsible,
    CollapsibleContent,
    CollapsibleTrigger,
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
    FaultAlert,
    Separator,
    SettingsPane,
    Skeleton,
  } from '../../primitives';
  import { PortalPairingWizard } from '../portal-pairing';
  import ReleaseNotes from './release-notes.svelte';
  import type { UpgradeRelease } from '../../data';
  import type { MaintenanceSource } from './types';

  let { source }: { source: MaintenanceSource } = $props();

  // The clock the wait is counted on. It ticks only while the update server
  // asks this server to wait.
  let now = $state(Date.now());

  const working = $derived(source.busy !== undefined);
  // The server stages nothing while an update is under way. Its release is
  // marked as staged and the others wait until it is finished.
  const underWay = $derived(
    source.upgrade !== undefined &&
      !['committed', 'rolled-back', 'failed-before-swap'].includes(
        source.upgrade.state,
      ),
  );
  const limited = $derived(
    source.releaseError?.code === UPGRADE_SERVER_LIMITED_FAULT,
  );
  const waitSeconds = $derived(
    source.releaseRetryAt === undefined
      ? 0
      : Math.max(0, Math.ceil((source.releaseRetryAt - now) / 1000)),
  );
  // formatDuration drops the seconds of a longer wait. Rounding up to the
  // minute keeps the shown time from ending before the real one.
  const shownWait = $derived(
    waitSeconds < 60 ? waitSeconds : Math.ceil(waitSeconds / 60) * 60,
  );
  // The pairing panel above already says what to do, so the release list
  // only points at it instead of repeating the refusal.
  const unpaired = $derived(
    source.releaseError?.code === PAIRING_NEEDED_FAULT &&
      source.portal !== undefined,
  );
  // Notes can run long, so a release shows a button and the notes open in
  // a dialog. One dialog serves every release.
  let notesOf = $state<UpgradeRelease>();
  // The download of a release can take a while, and the update it starts is
  // drawn only once it is verified. Until then the pressed button says so.
  let staging = $state<string>();
  const stage = async (release: UpgradeRelease) => {
    staging = release.version;
    try {
      await source.stage(release);
    } finally {
      staging = undefined;
    }
  };
  const headingId = $props.id();
  const portalHeadingId = `${headingId}-portal`;
  // A server that is not paired shows one line and a button. The pairing
  // steps open on that button, and stay open for every later phase.
  let pairingOpen = $state(false);
  const pairingFolded = $derived(
    !pairingOpen &&
      (source.portal?.phase === 'intro' || source.portal?.phase === 'loading'),
  );
  // With core.upgrade.release_repository set, a pairing does not move the
  // updates. The page then offers no pairing, and for a pairing that exists
  // it says the configured repository is read.
  const configured = $derived(
    source.version?.update_portal === false
      ? source.version.update_repository
      : undefined,
  );
  const portalHidden = $derived(
    configured !== undefined && source.portal !== undefined && pairingFolded,
  );
  // Where the releases come from: the Beta Portal while this server is
  // paired with it, its access is not suspended and a pairing moves the
  // updates there. GitHub otherwise.
  // The version names the repository; the pairing state is followed live.
  const releaseSource = $derived.by(() => {
    const version = source.version;
    if (version?.update_repository === undefined) {
      return {
        kind: 'unknown',
        title: t('settingsMaintenance.source.title'),
        body: t('settingsMaintenance.releases.description'),
      } as const;
    }
    if (
      version.update_portal === true &&
      servedByPortal(source.portal?.status)
    ) {
      return {
        kind: 'portal',
        title: t('settingsMaintenance.source.portal.title'),
        body: t('settingsMaintenance.source.portal.body'),
        badge: t('settingsMaintenance.source.portal.badge'),
      } as const;
    }

    return {
      kind: 'github',
      title: t('settingsMaintenance.source.github.title'),
      body: t('settingsMaintenance.source.github.body', {
        repository: version.update_repository,
      }),
      badge: t('settingsMaintenance.source.github.badge'),
    } as const;
  });
  const releaseFault = $derived(
    source.releaseError === undefined || limited || unpaired
      ? undefined
      : describeFault(source.releaseError),
  );

  $effect(() => {
    const until = source.releaseRetryAt;
    if (until === undefined) return;
    now = Date.now();
    const timer = setInterval(() => {
      now = Date.now();
      if (now >= until) clearInterval(timer);
    }, 1000);

    return () => {
      clearInterval(timer);
    };
  });
</script>

<SettingsPane class="w-full" title={t('settingsMaintenance.online.heading')}>
  <div
    class="flex flex-col gap-section-gap p-panel-padding-mobile @lg/pane:p-panel-padding"
  >
    <!-- The releases stand under the source they come from. While the server
         is paired that is the Beta Portal, so the GitHub section is not drawn. -->
    {#if releaseSource.kind !== 'portal'}
      <section
        class="flex flex-col gap-section-gap"
        aria-labelledby={headingId}
        data-part="release-source"
        data-source={releaseSource.kind}
      >
        {@render sourceHeading(
          headingId,
          releaseSource.title,
          releaseSource.body,
          releaseSource.kind === 'github' ? releaseSource.badge : undefined,
          'outline',
        )}
        {@render releaseList()}
      </section>

      {#if !portalHidden}<Separator />{/if}
    {/if}

    {#if portalHidden}
      <!-- Nothing to pair for: the configuration names the repository. -->
    {:else if source.portal === undefined}
      <p class="text-body text-muted-foreground">
        {t('settingsMaintenance.delivery.unavailable')}
      </p>
    {:else}
      <section
        class="flex flex-col gap-section-gap"
        aria-labelledby={portalHeadingId}
        data-part="portal-source"
      >
        {@render sourceHeading(
          portalHeadingId,
          t('settingsMaintenance.source.portal.title'),
          configured === undefined
            ? t('settingsMaintenance.source.portal.body')
            : t('settingsMaintenance.source.portal.overridden', {
                repository: configured,
              }),
          t('settingsMaintenance.source.portal.badge'),
          'info',
        )}
        {#if releaseSource.kind === 'portal'}
          {@render releaseList()}
        {/if}
        {#if pairingFolded}
          <div
            class="flex flex-wrap items-center gap-3"
            data-part="portal-unpaired"
          >
            <p class="text-body text-muted-foreground">
              {t('settingsMaintenance.source.portal.unpaired')}
            </p>
            <Button
              size="sm"
              variant="secondary"
              disabled={source.portal.phase === 'loading'}
              onclick={() => {
                pairingOpen = true;
              }}
            >
              {t('settingsMaintenance.source.portal.pair')}
            </Button>
          </div>
        {:else}
          <PortalPairingWizard pairing={source.portal} />
        {/if}
      </section>
    {/if}
  </div>
</SettingsPane>

{#snippet releaseList()}
  {#if source.releaseLoading}
    <div class="flex flex-col gap-2" aria-busy="true">
      <Skeleton class="h-20 w-full" />
      <Skeleton class="h-20 w-full" />
    </div>
  {:else if limited}
    <div class="flex flex-col gap-3" data-part="release-limited">
      <Alert variant="warning">
        <ClockIcon aria-hidden="true" />
        <AlertTitle>{t('settingsMaintenance.releases.limited')}</AlertTitle>
        <AlertDescription>
          {waitSeconds > 0
            ? t('settingsMaintenance.releases.limitedWait', {
                wait: formatDuration(shownWait),
              })
            : t('settingsMaintenance.releases.limitedOver')}
        </AlertDescription>
      </Alert>
      <Button
        class="self-start"
        variant="secondary"
        disabled={working || waitSeconds > 0}
        onclick={() => void source.refreshReleases()}
      >
        {t('settingsMaintenance.releases.retry')}
      </Button>
    </div>
  {:else if unpaired}
    <p class="text-body text-muted-foreground" data-part="release-unpaired">
      {t('settingsMaintenance.releases.unpaired')}
    </p>
  {:else if releaseFault}
    <div class="flex flex-col gap-3">
      <FaultAlert fault={releaseFault} />
      <Button
        class="self-start"
        variant="secondary"
        disabled={working}
        onclick={() => void source.refreshReleases()}
      >
        {t('settingsMaintenance.releases.retry')}
      </Button>
    </div>
  {:else if source.releases.length === 0}
    <p class="text-body text-muted-foreground">
      {t('settingsMaintenance.releases.empty')}
    </p>
  {:else}
    {@const [newest, ...older] = source.releases}
    <div class="flex flex-col gap-3" data-part="releases">
      {#if newest}{@render releaseEntry(newest)}{/if}
      {#if older.length > 0}
        <!-- A staged release among the older ones is shown, not folded away. -->
        <Collapsible
          data-part="older-releases"
          open={underWay &&
            older.some(
              (release) => release.version === source.upgrade?.to_version,
            )}
        >
          <CollapsibleTrigger variant="inline">
            {t('settingsMaintenance.releases.older', { count: older.length })}
          </CollapsibleTrigger>
          <CollapsibleContent>
            <div class="divide-y divide-border pt-3">
              {#each older as release (release.version)}
                <div class="py-3 first:pt-0 last:pb-0">
                  {@render releaseEntry(release)}
                </div>
              {/each}
            </div>
          </CollapsibleContent>
        </Collapsible>
      {/if}
    </div>
  {/if}
{/snippet}

{#snippet releaseEntry(release: UpgradeRelease)}
  <!-- Every release has the same two buttons, so each is described by the
       name of its release. The text of the button stays its name. -->
  {@const nameId = `${headingId}-release-${release.version}`}
  <article>
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h4 id={nameId} class="text-body font-medium">{release.name}</h4>
        <p class="text-caption text-muted-foreground">
          {formatDateTime(release.published_at)}
          · {formatBytes(release.binary.size)}
        </p>
      </div>
      <Button
        size="sm"
        aria-describedby={nameId}
        disabled={working || underWay}
        onclick={() => void stage(release)}
      >
        {#if staging === release.version}
          {t('settingsMaintenance.action.staging')}
        {:else if underWay && source.upgrade?.to_version === release.version}
          {t('settingsMaintenance.action.staged')}
        {:else}
          {t('settingsMaintenance.action.stage')}
        {/if}
      </Button>
    </div>
    {#if release.notes}
      <Button
        class="mt-1"
        variant="link"
        aria-describedby={nameId}
        onclick={() => {
          notesOf = release;
        }}
      >
        {t('settingsMaintenance.releases.notes')}
      </Button>
    {/if}
  </article>
{/snippet}

<Dialog
  open={notesOf !== undefined}
  onOpenChange={(next: boolean) => {
    if (!next) notesOf = undefined;
  }}
>
  <DialogContent>
    <DialogHeader>
      <DialogTitle>{notesOf?.name}</DialogTitle>
      <DialogDescription>
        {notesOf ? formatDateTime(notesOf.published_at) : ''}
      </DialogDescription>
    </DialogHeader>
    <div class="max-h-96 overflow-y-auto" data-part="release-notes-scroll">
      <ReleaseNotes text={notesOf?.notes ?? ''} />
    </div>
  </DialogContent>
</Dialog>

{#snippet sourceHeading(
  id: string,
  title: string,
  body: string,
  badge: string | undefined,
  variant: 'info' | 'outline',
)}
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h3 {id} class="text-body font-medium">{title}</h3>
      <p class="text-caption text-muted-foreground">{body}</p>
    </div>
    {#if badge}
      <Badge {variant}>{badge}</Badge>
    {/if}
  </div>
{/snippet}
