import { describe, expect, it } from 'vitest';
import type { PairedCamera, Status } from './api';
import { cameraProblems, setupBlocked, setupChecks } from './camera-problems';
const camera = (): PairedCamera => ({
  name: 'one',
  printer: 'printer',
  bound: true,
  connected: true,
  created: '2026-11-24T00:00:00Z',
  settings: { snapshot_interval: 30 },
  status: {
    timelapse: true,
    sd_card: { detected: true, status: 'OK', size: 100, free: 75, used: 25 },
  },
});
describe('camera problem summary', () => {
  it('does not warn for healthy cameras or a manually disabled timelapse', () => {
    const value = camera();
    expect(cameraProblems(value, undefined, false)).toEqual([]);
    value.status!.timelapse = false;
    expect(cameraProblems(value, undefined, false)).toEqual([]);
  });
  it('reads a card the camera reports as RW as healthy, and RO as not', () => {
    const value = camera();
    value.status!.sd_card = { ...value.status!.sd_card!, status: 'RW' };
    expect(cameraProblems(value, undefined, false)).toEqual([]);
    value.status!.sd_card = { ...value.status!.sd_card, status: 'RO' };
    expect(cameraProblems(value, undefined, false).map((p) => p.id)).toEqual([
      'buddy-sd-error',
    ]);
  });
  it('reports all independent causes with stable severity and ids', () => {
    const value = camera();
    value.problem = 'frame rejected';
    value.status!.sd_card = {
      detected: true,
      status: 'ERROR',
      size: 100,
      free: 10,
      used: 90,
    };
    expect(
      cameraProblems(value, undefined, true).map(({ id, severity }) => ({
        id,
        severity,
      })),
    ).toEqual([
      { id: 'buddy-read', severity: 'warning' },
      { id: 'buddy-picture', severity: 'error' },
      { id: 'buddy-sd-error', severity: 'error' },
      { id: 'buddy-sd-low', severity: 'warning' },
    ]);
  });
  it('distinguishes full and missing SD and suppresses stale SD reports offline', () => {
    const value = camera();
    value.status!.sd_card = {
      detected: true,
      status: 'OK',
      size: 100,
      free: 0,
    };
    expect(cameraProblems(value, undefined, false)).toEqual([
      { id: 'buddy-sd-full', severity: 'error', key: 'buddy3d.sdFull' },
    ]);
    value.status!.timelapse = false;
    expect(cameraProblems(value, undefined, false)[0]?.severity).toBe(
      'warning',
    );
    value.status!.sd_card = { detected: false };
    expect(cameraProblems(value, undefined, false)[0]?.id).toBe(
      'buddy-sd-missing',
    );
    value.connected = false;
    expect(cameraProblems(value, undefined, false).map((p) => p.id)).toEqual([
      'buddy-offline',
    ]);
  });
  it('keeps unavailable readings separate from low capacity', () => {
    const value = camera();
    value.status = {};
    expect(cameraProblems(value, undefined, false).map((p) => p.id)).toEqual([
      'buddy-sd-unknown',
    ]);
    value.status.sd_card = { detected: true, status: 'OK' };
    expect(cameraProblems(value, undefined, false).map((p) => p.id)).toEqual([
      'buddy-sd-capacity',
    ]);
    expect(
      cameraProblems(
        undefined,
        {
          ready: false,
          listening: false,
          address: '',
          port: 0,
          srv_cfg: '',
          data_granted: false,
          port_granted: false,
          address_guessed: false,
          snapshot_interval: 30,
        },
        true,
      ).map((p) => p.id),
    ).toEqual(['buddy-read', 'buddy-module']);
  });
});
describe('setupBlocked', () => {
  const status = (over: Partial<Status>): Status => ({
    ready: true,
    address: '10.0.0.2',
    port: 8443,
    listening: true,
    srv_cfg: 'IMG_SRV=custom\n',
    data_granted: true,
    port_granted: true,
    address_guessed: false,
    snapshot_interval: 30,
    ...over,
  });
  it('says nothing once srv_cfg is there, and why when it is not', () => {
    expect(setupBlocked(status({}), false)).toBeUndefined();
    expect(
      setupBlocked(
        status({ srv_cfg: '', port_granted: false, port: 0, listening: false }),
        false,
      ),
    ).toEqual({ key: 'buddy3d.check.port.failed' });
    expect(setupBlocked(status({ srv_cfg: '' }), false)).toEqual({
      key: 'buddy3d.problemModule',
    });
    expect(setupBlocked(undefined, true)).toEqual({
      key: 'buddy3d.problemStatus',
    });
  });
});
describe('setupChecks', () => {
  const status = (over: Partial<Status>): Status => ({
    ready: true,
    address: '10.0.0.2',
    port: 9443,
    listening: true,
    srv_cfg: 'IMG_SRV=custom\n',
    data_granted: true,
    port_granted: true,
    address_guessed: false,
    snapshot_interval: 30,
    ...over,
  });
  const failed = (value: Status): string[] =>
    setupChecks(value)
      .filter((check) => !check.ok)
      .map((check) => check.id);
  it('lists only the settings step until the settings arrive', () => {
    expect(failed(status({ ready: false }))).toEqual(['ready']);
  });
  it('names every failing step, not only the first', () => {
    expect(failed(status({}))).toEqual([]);
    expect(
      failed(
        status({
          data_granted: false,
          port_granted: false,
          port: 0,
          listening: false,
        }),
      ),
    ).toEqual(['data', 'port']);
    expect(
      failed(
        status({
          data_granted: false,
          port_granted: true,
          port: 0,
          listening: false,
        }),
      ),
    ).toEqual(['data']);
    expect(failed(status({ listening: false }))).toEqual(['listening']);
    expect(failed(status({ address: '' }))).toEqual(['address']);
  });
  it('hints at a guessed address without failing it', () => {
    const address = setupChecks(status({ address_guessed: true })).find(
      (check) => check.id === 'address',
    );
    expect(address).toMatchObject({
      ok: true,
      values: { address: '10.0.0.2:9443' },
      hint: 'buddy3d.check.address.guessed',
    });
    expect(setupChecks(status({})).some((check) => check.fix)).toBe(false);
  });
});
