import { describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import type { Device, JobObject, PrintObject } from '../../../domain';
import { expectNoViolations } from '../../../test/axe';
import { fakeDevice } from '../../../test/fakes';
import type { CommandPort, TelemetrySource } from '../types';
import PrintObjects from './print-objects.svelte';
import type { PrinterOutlines } from './types';

const PATH = 'usb/plate.bgcode';
const CANCEL = 'core.command.cancel_object';

const square = (x: number, y: number) => [
  { x, y },
  { x: x + 30, y },
  { x: x + 30, y: y + 30 },
  { x, y: y + 30 },
];

const OUTLINES: PrintObject[] = [
  { id: 0, name: 'Cube', outline: square(20, 20) },
  { id: 3, name: 'Gear', outline: square(150, 120) },
];

const device = (objects: JobObject[], over: Partial<Device> = {}): Device => ({
  ...fakeDevice('p0', 'MK4S'),
  capabilities: [CANCEL],
  state: { '/state': 'PRINTING' },
  build_volume: { x_mm: 250, y_mm: 210, z_mm: 220 },
  job: {
    display_name: 'plate.bgcode',
    id: 'job-1',
    device_job_id: '7',
    path: PATH,
    progress: 10,
    running: true,
    state: 'PRINTING',
    time_remaining_ms: 1_800_000,
    objects,
  },
  ...over,
});

const silent: TelemetrySource = { value: () => undefined, points: () => [] };

const outlines = (): PrinterOutlines & {
  readOutlines: ReturnType<typeof vi.fn>;
} => ({
  outlines: (print: string, path: string) =>
    print === 'job-1' && path === PATH ? OUTLINES : undefined,
  readOutlines: vi.fn(() => Promise.resolve()),
});

const draw = (
  over: {
    device?: Device;
    telemetry?: TelemetrySource;
    commands?: CommandPort;
    outlines?: PrinterOutlines;
  } = {},
) =>
  render(PrintObjects, {
    props: {
      device:
        over.device ??
        device([
          { id: 0, cancelled: false },
          { id: 3, cancelled: true },
        ]),
      telemetry: over.telemetry ?? silent,
      commands: over.commands ?? { onCommand: vi.fn() },
      wireState: 'PRINTING',
      path: PATH,
      outlines: over.outlines ?? outlines(),
    },
  });

const confirmIn = async (): Promise<void> => {
  const dialog = page.getByRole('alertdialog');
  await expect.element(dialog).toBeVisible();
  await dialog.getByRole('button', { name: 'Cancel object' }).click();
};

describe('PrintObjects', () => {
  it('draws each object on the bed and reads the outlines of the printed file', async () => {
    const source = outlines();
    const { container } = await draw({ outlines: source });

    expect(source.readOutlines).toHaveBeenCalledWith('job-1', PATH);
    // Cropped to the two objects in the bed's shape, kept inside the bed.
    const [x, y, width, height] = (
      container.querySelector('svg')?.getAttribute('viewBox') ?? ''
    )
      .split(' ')
      .map(Number);
    expect([x, Math.round(y ?? 0)]).toEqual([0, 32]);
    expect(width).toBeLessThan(250);
    expect((width ?? 0) / (height ?? 1)).toBeCloseTo(250 / 210);
    const points = [...container.querySelectorAll('polygon')].map((polygon) =>
      polygon.getAttribute('points'),
    );
    expect(points).toEqual([
      '20,190 50,190 50,160 20,160',
      '150,90 180,90 180,60 150,60',
    ]);
    await expect.element(page.getByText('Cancelled')).toBeVisible();
    await expectNoViolations(container);
  });

  it('asks before it cancels, then sends the id the printer gave the object', async () => {
    const onCommand = vi.fn();
    await draw({ commands: { onCommand } });

    await page.getByRole('button', { name: 'Cancel Cube' }).first().click();
    expect(onCommand).not.toHaveBeenCalled();

    await confirmIn();
    expect(onCommand).toHaveBeenCalledWith(CANCEL, { id: '0' });
  });

  it('cancels from the bed drawing by the object id, not its place in the list', async () => {
    const onCommand = vi.fn();
    const { container } = await draw({
      device: device([
        { id: 0, cancelled: true },
        { id: 3, cancelled: false },
      ]),
      commands: { onCommand },
    });

    // The cancelled shape is no button, and clicking it opens nothing.
    const groups = container.querySelectorAll<SVGGElement>('svg g');
    expect(groups[0]?.getAttribute('role')).toBeNull();
    expect(groups[0]?.getAttribute('tabindex')).toBeNull();
    groups[0]?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    expect(page.getByRole('alertdialog').elements()).toHaveLength(0);

    await page.getByRole('button', { name: 'Cancel object 4, Gear' }).click();
    await confirmIn();
    expect(onCommand).toHaveBeenCalledWith(CANCEL, { id: '3' });
  });

  it('follows the live objects over the record', async () => {
    await draw({
      telemetry: {
        ...silent,
        jobObjects: [
          { id: 0, cancelled: true },
          { id: 3, cancelled: true },
        ],
      },
    });

    expect(page.getByText('Cancelled').elements()).toHaveLength(2);
    expect(
      page.getByRole('button', { name: 'Cancel', exact: true }).elements(),
    ).toHaveLength(0);
  });

  it('offers no cancel to a person the printer does not permit it', async () => {
    await draw({
      device: device(
        [
          { id: 0, cancelled: false },
          { id: 3, cancelled: false },
        ],
        { verbs: [] },
      ),
    });

    await expect.element(page.getByText('Cube')).toBeVisible();
    expect(
      page.getByRole('button', { name: 'Cancel', exact: true }).elements(),
    ).toHaveLength(0);
  });

  it('lists the objects without a drawing when the file labels no outline', async () => {
    const { container } = await draw({
      outlines: { outlines: () => [], readOutlines: () => Promise.resolve() },
    });

    expect(container.querySelector('svg')).toBeNull();
    await expect.element(page.getByText('Object 1')).toBeVisible();
  });

  it('draws nothing for a print with one object, which the print cancel covers', async () => {
    const { container } = await draw({
      device: device([{ id: 0, cancelled: false }]),
    });

    expect(container.textContent.trim()).toBe('');
  });

  it('draws nothing for a print with no objects', async () => {
    const { container } = await draw({ device: device([]) });

    expect(container.textContent.trim()).toBe('');
  });
});
