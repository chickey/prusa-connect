<!--
  Omitted Loading: the section is left out until the printer reports its objects.
  Omitted One object: the section is left out, as cancelling the print covers it.
-->
<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import type { Device, JobObject, PrintObject } from '../../../domain';
  import { fakeDevice } from '../../../test/fakes';
  import type { TelemetrySource } from '../types';
  import PrintObjects from './print-objects.svelte';
  import type { PrinterOutlines } from './types';

  const { Story } = defineMeta({
    title: 'Parts/Screen components/Printer Detail/Print objects',
    component: PrintObjects,
  });

  const PATH = 'usb/plate.bgcode';

  const box = (x: number, y: number, width: number, depth: number) => [
    { x, y },
    { x: x + width, y },
    { x: x + width, y: y + depth },
    { x, y: y + depth },
  ];

  const LABELLED: PrintObject[] = [
    { id: 0, name: 'Bracket', outline: box(30, 30, 60, 40) },
    { id: 1, name: 'Bracket (Instance 2)', outline: box(110, 30, 60, 40) },
    { id: 2, name: 'Hinge', outline: box(40, 120, 35, 50) },
    { id: 3, name: 'Gear', outline: box(150, 110, 55, 55) },
  ];

  const REPORTED: JobObject[] = [
    { id: 0, cancelled: false },
    { id: 1, cancelled: true },
    { id: 2, cancelled: false },
    { id: 3, cancelled: false },
  ];

  const device = (verbs: string[] | null = null): Device => ({
    ...fakeDevice('p0', 'MK4S #1042'),
    capabilities: ['core.command.cancel_object'],
    verbs,
    state: { '/state': 'PRINTING' },
    build_volume: { x_mm: 250, y_mm: 210, z_mm: 220 },
    job: {
      display_name: 'plate.bgcode',
      id: 'job-1',
      device_job_id: '7',
      path: PATH,
      progress: 40,
      running: true,
      state: 'PRINTING',
      time_remaining_ms: 1_800_000,
      objects: REPORTED,
    },
  });

  const telemetry: TelemetrySource = {
    value: () => undefined,
    points: () => [],
  };

  const outlines: PrinterOutlines = {
    outlines: () => LABELLED,
    readOutlines: () => Promise.resolve(),
  };

  const small: PrinterOutlines = {
    outlines: () => [
      { id: 0, name: 'Bracket', outline: box(100, 90, 15, 10) },
      { id: 1, name: 'Bracket (Instance 2)', outline: box(120, 90, 15, 10) },
      { id: 2, name: 'Hinge', outline: box(100, 105, 8, 12) },
      { id: 3, name: 'Gear', outline: box(115, 105, 14, 14) },
    ],
    readOutlines: () => Promise.resolve(),
  };

  const unlabelled: PrinterOutlines = {
    outlines: () => [],
    readOutlines: () => Promise.resolve(),
  };

  const commands = { onCommand: () => undefined };
</script>

<Story name="On the bed" asChild>
  <div class="@container/now">
    <PrintObjects
      device={device()}
      {telemetry}
      {commands}
      wireState="PRINTING"
      path={PATH}
      {outlines}
    />
  </div>
</Story>

<Story name="Small objects, cropped" asChild>
  <div class="@container/now">
    <PrintObjects
      device={device()}
      {telemetry}
      {commands}
      wireState="PRINTING"
      path={PATH}
      outlines={small}
    />
  </div>
</Story>

<Story name="No outlines in the file" asChild>
  <div class="@container/now">
    <PrintObjects
      device={device()}
      {telemetry}
      {commands}
      wireState="PRINTING"
      path={PATH}
      outlines={unlabelled}
    />
  </div>
</Story>

<Story name="Not permitted to cancel" asChild>
  <div class="@container/now">
    <PrintObjects
      device={device([])}
      {telemetry}
      {commands}
      wireState="PRINTING"
      path={PATH}
      {outlines}
    />
  </div>
</Story>

<Story name="At phone width" asChild>
  <div class="@container/now max-w-90">
    <PrintObjects
      device={device()}
      {telemetry}
      {commands}
      wireState="PRINTING"
      path={PATH}
      {outlines}
    />
  </div>
</Story>
