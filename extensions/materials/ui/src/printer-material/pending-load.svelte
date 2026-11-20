<script lang="ts">
  import { STATE_PATH, textAt } from '@prusa/connect-ui/domain';
  import { onMount } from 'svelte';

  import type { AssignRequest, MaterialsService } from '../api';
  import { heldHost } from '../host';
  import PendingLoadView from './pending-load-view.svelte';
  import { holdPrinterMaterials } from './printer-material-state.svelte';
  import {
    changingFilament,
    selectableLoad,
    refusalParams,
    refusalText,
  } from './reasons';

  let {
    service,
    device,
    toolId,
    choice,
    loadId,
    spoolUUID,
    onbusy,
    label,
    onclose,
    onassigned,
  }: {
    service: MaterialsService;
    device: string;
    toolId: string;
    choice: AssignRequest;
    loadId: string;
    spoolUUID?: string | undefined;
    onbusy?: ((value: boolean) => void) | undefined;
    label: string;
    onclose: () => void;
    onassigned: () => void;
  } = $props();

  const host = heldHost();
  const t = host.t;
  let materials =
    $state.raw<ReturnType<typeof holdPrinterMaterials>['state']>();
  let discarded = $state(false);
  let writing = $state(false);
  let fault = $state.raw<unknown>();
  const printer = $derived(materials?.printer);
  const tool = $derived(printer?.tools.find((item) => item.id === toolId));
  const waiting = $derived(
    tool !== undefined && selectableLoad(printer, tool) !== undefined,
  );
  const refusal = $derived(
    refusalText(t, fault, 'assign', tool?.reported?.abbreviation ?? ''),
  );

  onMount(() => {
    const held = holdPrinterMaterials(host, service, device);
    materials = held.state;
    return () => held.release();
  });

  // The tools read is debounced. A short stop in the live fleet still cancels the choice.
  let liveFinished = false;
  $effect(() => {
    const deviceNow = host.fleet.device(device);
    if (!deviceNow) return;
    const state = textAt(deviceNow, STATE_PATH);
    if (!deviceNow.connected) discarded = true;
    if (!state) return;
    if (changingFilament(state)) {
      if (liveFinished) discarded = true;
    } else if (
      state === 'READY' ||
      state === 'IDLE' ||
      state === 'FINISHED' ||
      state === 'STOPPED'
    ) {
      liveFinished = true;
    } else {
      discarded = true;
    }
  });

  // An interrupted selection cannot become current on a later load.
  $effect(() => {
    if (discarded || writing) return;
    if (materials?.gone || materials?.fault) {
      discarded = true;
      return;
    }
    if (!printer) return;
    if (
      tool?.load_id !== loadId ||
      !printer.connected ||
      !printer.may_operate
    ) {
      discarded = true;
      return;
    }
    if (waiting) return;
    if (!tool.reported?.abbreviation) {
      discarded = true;
      return;
    }
    if (!printer.load_finished || tool.tag_pending) return;
    if (
      tool.assign === 'nfc' &&
      tool.from_nfc &&
      (choice.spool_id !== undefined
        ? spoolUUID !== undefined && spoolUUID === tool.reported.instance_uuid
        : choice.material_uuid === tool.assignment?.material_uuid)
    ) {
      onassigned();
      return;
    }
    if (tool.assign !== '') discarded = true;
  });

  const confirm = async (): Promise<void> => {
    if (
      discarded ||
      writing ||
      tool?.load_id !== loadId ||
      !printer?.load_finished ||
      !printer.may_operate ||
      !printer.connected ||
      !tool.reported?.abbreviation ||
      tool.assign !== ''
    )
      return;
    writing = true;
    onbusy?.(true);
    fault = undefined;
    try {
      await service.assign(device, toolId, { ...choice, after_load: loadId });
      onassigned();
    } catch (error) {
      fault = error;
      if (refusalParams(error)?.reason === 'load-interrupted') discarded = true;
      await materials?.read();
    } finally {
      writing = false;
      onbusy?.(false);
    }
  };
  const phase = $derived.by(() => {
    if (discarded) return 'discarded';
    if (printer?.load_finished && !waiting && tool?.assign === '')
      return 'check';
    return 'waiting';
  });
</script>

<PendingLoadView
  {t}
  {label}
  {phase}
  {writing}
  refusal={discarded ? undefined : refusal}
  fault={refusal ? materials?.fault : (fault ?? materials?.fault)}
  {onclose}
  onconfirm={() => void confirm()}
/>
