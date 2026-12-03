<!-- The objects of the running print on its bed, each one cancellable. It is
     a block of the current print's card, not a card of its own. -->
<script lang="ts">
  import { projectCommand, type Device } from '../../../domain';
  import { formatNumber, t } from '../../../i18n';
  import { Badge, Button, ConfirmDialog } from '../../../primitives';
  import type { CommandPort, TelemetrySource } from '../types';
  import { croppedView, type DrawnObject, drawnObjects } from './print-objects';
  import type { PrinterOutlines } from './types';

  const CANCEL_VERB = 'core.command.cancel_object';

  let {
    device,
    telemetry,
    commands,
    wireState,
    path,
    outlines,
  }: {
    device: Device;
    telemetry: TelemetrySource;
    commands: CommandPort;
    /** The machine's own word for what it is doing, as the wire spells it. */
    wireState: string;
    /** The file being printed, whose outlines are drawn. */
    path: string | undefined;
    outlines?: PrinterOutlines | undefined;
  } = $props();

  // A frame outranks the record. Null is a new print that has said nothing.
  const reported = $derived(
    (telemetry.jobObjects === undefined
      ? device.job?.objects
      : telemetry.jobObjects) ?? [],
  );
  const bed = $derived(device.build_volume);
  const print = $derived(device.job?.id ?? '');
  const objects = $derived(
    drawnObjects(
      reported,
      path === undefined ? undefined : outlines?.outlines(print, path),
      bed?.y_mm,
    ),
  );
  const drawn = $derived(objects.some((object) => object.points !== undefined));
  // A few small objects fill the drawing instead of a corner of the bed.
  const view = $derived(
    bed === undefined ? undefined : croppedView(objects, bed),
  );
  // The view is in millimetres, so the number is sized to it, not the theme.
  const labelSize = $derived((view?.width ?? 0) / 25);

  const cancellable = $derived(
    projectCommand(CANCEL_VERB, {
      capabilities: device.capabilities,
      transitions: commands.transitions ?? [],
      state: wireState,
      locked: commands.locked ?? false,
      permitted: device.verbs,
    }).kind === 'available',
  );

  let hovered = $state<number | undefined>(undefined);
  let picked = $state<number | undefined>(undefined);
  const pickedObject = $derived(objects.find((object) => object.id === picked));

  const nameOf = (object: DrawnObject): string =>
    object.name ??
    t('printerDetailStatus.objects.unnamed', {
      number: formatNumber(object.id + 1),
    });

  const offered = (object: DrawnObject): boolean =>
    cancellable && !object.cancelled && commands.sending !== true;

  const fillOf = (object: DrawnObject): string => {
    if (object.cancelled) return 'fill-muted-foreground/40';

    return hovered === object.id && offered(object)
      ? 'fill-primary'
      : 'fill-card';
  };

  // A shape that is not offered is no button: the list is the way to it.
  const buttonOf = (object: DrawnObject) =>
    offered(object)
      ? {
          role: 'button',
          tabindex: 0,
          'aria-label': t('printerDetailStatus.objects.cancelNumbered', {
            number: formatNumber(object.id + 1),
            name: nameOf(object),
          }),
        }
      : {};

  const pick = (object: DrawnObject): void => {
    if (offered(object)) picked = object.id;
  };

  $effect(() => {
    if (path !== undefined) void outlines?.readOutlines(print, path);
  });
</script>

<!-- One object needs no choice: cancelling it is cancelling the print. -->
{#if objects.length > 1}
  <div class="flex flex-col gap-4">
    <span class="text-xs font-medium text-muted-foreground">
      {t('printerDetailStatus.objects.label')}
    </span>
    <div class="flex flex-col gap-6 @2xl/now:flex-row">
      {#if drawn && view !== undefined}
        <svg
          viewBox="{view.x} {view.y} {view.width} {view.height}"
          role="group"
          aria-label={t('printerDetailStatus.objects.bed')}
          class="rounded-card w-full max-w-md shrink-0 self-start border border-border bg-muted"
        >
          {#each objects as object (object.id)}
            {#if object.points !== undefined && object.label !== undefined}
              <g
                {...buttonOf(object)}
                data-state={object.cancelled ? 'cancelled' : 'printing'}
                class={['outline-none', offered(object) && 'cursor-pointer']}
                onpointerenter={() => (hovered = object.id)}
                onpointerleave={() => (hovered = undefined)}
                onfocus={() => (hovered = object.id)}
                onblur={() => (hovered = undefined)}
                onclick={() => {
                  pick(object);
                }}
                onkeydown={(event: KeyboardEvent) => {
                  if (event.key !== 'Enter' && event.key !== ' ') return;
                  event.preventDefault();
                  pick(object);
                }}
              >
                <polygon
                  points={object.points}
                  vector-effect="non-scaling-stroke"
                  class={['stroke-foreground stroke-1', fillOf(object)]}
                />
                <text
                  x={object.label.x}
                  y={object.label.y}
                  font-size={labelSize}
                  text-anchor="middle"
                  dominant-baseline="central"
                  class="pointer-events-none fill-foreground"
                >
                  {formatNumber(object.id + 1)}
                </text>
              </g>
            {/if}
          {/each}
        </svg>
      {/if}
      <ul class="flex min-w-0 flex-1 flex-col gap-2">
        {#each objects as object (object.id)}
          <li
            class={[
              'rounded-card flex items-center gap-3 px-2 py-1',
              hovered === object.id && 'bg-muted',
            ]}
            onpointerenter={() => (hovered = object.id)}
            onpointerleave={() => (hovered = undefined)}
          >
            <span
              class="w-6 shrink-0 font-mono text-xs text-muted-foreground tabular-nums"
            >
              {formatNumber(object.id + 1)}
            </span>
            <span class="min-w-0 flex-1 truncate text-sm">{nameOf(object)}</span
            >
            {#if object.cancelled}
              <Badge variant="secondary">
                {t('printerDetailStatus.objects.cancelled')}
              </Badge>
            {:else if cancellable}
              <Button
                size="sm"
                variant="secondary"
                disabled={commands.sending}
                aria-label={t('printerDetailStatus.objects.cancelNamed', {
                  name: nameOf(object),
                })}
                onclick={() => {
                  pick(object);
                }}
              >
                {t('printerDetailStatus.objects.cancel')}
              </Button>
            {/if}
          </li>
        {/each}
      </ul>
    </div>
  </div>

  <ConfirmDialog
    open={pickedObject !== undefined}
    onOpenChange={(open: boolean) => {
      if (!open) picked = undefined;
    }}
    title={t('printerDetailStatus.objects.confirm.title', {
      name: pickedObject === undefined ? '' : nameOf(pickedObject),
    })}
    description={t('printerDetailStatus.objects.confirm.detail')}
    confirmLabel={t('printerDetailStatus.objects.confirm.action')}
    onConfirm={() => {
      if (picked !== undefined) {
        void commands.onCommand(CANCEL_VERB, { id: String(picked) });
      }
      picked = undefined;
    }}
  />
{/if}
