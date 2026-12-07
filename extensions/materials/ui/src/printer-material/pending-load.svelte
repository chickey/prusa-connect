<!--
  Shows the material or spool the module keeps for a tool while the printer
  loads filament. The module assigns it when the load finishes, so closing
  this or reloading the page loses nothing. A choice the module discarded
  shows why. Cancel, or Choose again after a discard, clears the choice and
  hands back to the host on `ondismissed`.
-->
<script lang="ts">
  import { onMount } from 'svelte';

  import type { MaterialsService, PendingChoice, PrinterTools } from '../api';
  import { heldHost } from '../host';
  import PendingLoadView from './pending-load-view.svelte';
  import { holdPrinterMaterials } from './printer-material-state.svelte';
  import { reasonText } from './reasons';

  let {
    service,
    device,
    toolId,
    onbusy,
    label,
    ondismissed,
    onassigned,
  }: {
    service: MaterialsService;
    device: string;
    toolId: string;
    onbusy?: ((value: boolean) => void) | undefined;
    /** What was picked, until the module's answer names it. */
    label: string;
    /** The choice is cleared, so the host can offer the picker again. */
    ondismissed: () => void;
    onassigned: () => void;
  } = $props();

  const host = heldHost();
  const t = host.t;
  let materials =
    $state.raw<ReturnType<typeof holdPrinterMaterials>['state']>();
  let writing = $state(false);
  let fault = $state.raw<unknown>();
  const printer = $derived(materials?.printer);
  const pending = $derived(
    printer?.tools.find((item) => item.id === toolId)?.pending,
  );

  /** The tools held when this mounted, read before the module kept the choice. */
  let first = $state.raw<PrinterTools>();
  /** A read made after this mounted, so a missing choice is one the module dropped. */
  const fresh = $derived(printer !== undefined && printer !== first);

  onMount(() => {
    const held = holdPrinterMaterials(host, service, device);
    first = held.state.printer;
    materials = held.state;
    void held.state.read();
    return () => held.release();
  });

  const phase = $derived<'waiting' | 'discarded'>(
    materials?.gone ||
      pending?.state === 'discarded' ||
      (fresh && pending === undefined)
      ? 'discarded'
      : 'waiting',
  );

  let told = false;
  $effect(() => {
    if (pending?.state !== 'assigned' || told) return;
    told = true;
    onassigned();
  });

  const nameOf = (choice: PendingChoice): string =>
    choice.spool_id === undefined
      ? choice.material_name
      : `${choice.material_name} · ${t('materials.printer.spool', { id: choice.spool_id })}`;

  const reason = $derived(
    phase === 'discarded' && pending?.reason
      ? reasonText(
          t,
          pending.reason,
          'assign',
          printer?.state ?? '',
          printer?.tools.find((item) => item.id === toolId)?.reported
            ?.abbreviation ?? '',
        )
      : undefined,
  );

  /** Cancels a waiting choice, or clears a discarded one. */
  const dismiss = async (): Promise<void> => {
    if (writing) return;
    writing = true;
    onbusy?.(true);
    fault = undefined;
    try {
      await service.dismiss(device, toolId);
      ondismissed();
    } catch (error) {
      fault = error;
    } finally {
      writing = false;
      onbusy?.(false);
    }
  };
</script>

<PendingLoadView
  {t}
  label={pending ? nameOf(pending) : label}
  {phase}
  {writing}
  {reason}
  fault={fault ?? materials?.fault}
  ondismiss={() => void dismiss()}
/>
