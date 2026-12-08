import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ModuleHost } from '@prusa/connect-ui/slots';
import { Buddy3d } from './buddy3d.svelte';

const routes = vi.hoisted(() => ({
  controlCamera: vi.fn(),
  readStatus: vi.fn(),
  listCameras: vi.fn(),
  pairCamera: vi.fn(),
}));
// The core's camera declarations: the cameras it still has.
const declared = vi.hoisted(() => ({
  loaded: false,
  rotate: vi.fn<(camera: string, rotation: number) => Promise<boolean>>(),
  items: [] as { name: string; type: string; printer: string }[],
}));
// The core's camera listing: how far it turns each picture.
const listed = vi.hoisted(() => ({
  items: [] as { name: string; rotation?: number }[],
  load: vi.fn(),
}));
vi.mock('@prusa/connect-ui/data', () => ({
  createCameras: () => ({
    get items() {
      return listed.items;
    },
    load: listed.load,
  }),
  CameraSettings: class {
    get loaded() {
      return declared.loaded;
    }
    get items() {
      return declared.items;
    }
    load() {
      declared.loaded = true;
      return Promise.resolve();
    }
    rotate(camera: string, rotation: number) {
      return declared.rotate(camera, rotation);
    }
    get error() {
      return undefined;
    }
  },
  printerOf: (item: { printer: string }) => item.printer,
}));
vi.mock('./api', () => ({
  apiOn: () => ({ routes, cameraType: 'test/buddy3d' }),
  said: () => undefined,
}));

const cameras = (timelapse: boolean) => ({
  items: [{ name: 'camera', status: { timelapse } }],
});
const store = () =>
  new Buddy3d({
    client: {},
    signal: new AbortController().signal,
    t: (key: string) => key,
  } as unknown as ModuleHost);
const deferred = <T>() => {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
};

beforeEach(() => {
  vi.resetAllMocks();
  declared.loaded = false;
  declared.items = [];
  listed.items = [];
  routes.readStatus.mockResolvedValue({ ready: true, listening: true });
  routes.controlCamera.mockResolvedValue(undefined);
  routes.listCameras.mockResolvedValue(cameras(false));
});

describe('Buddy3D store reads', () => {
  it('reads how far the core turns a picture, and none for a camera it does not list', () => {
    listed.items = [{ name: 'camera', rotation: 90 }, { name: 'plain' }];
    const buddy = store();

    expect(buddy.rotation('camera')).toBe(90);
    expect(buddy.rotation('plain')).toBe(0);
    expect(buddy.rotation('other')).toBe(0);
  });

  it('turns a picture a quarter further through the core, round to none', async () => {
    listed.items = [{ name: 'camera', rotation: 270 }];
    declared.rotate.mockResolvedValue(true);
    const buddy = store();

    expect(await buddy.turnPicture('camera')).toBe(true);
    expect(declared.rotate).toHaveBeenCalledWith('camera', 0);

    declared.rotate.mockResolvedValue(false);
    expect(await buddy.turnPicture('camera')).toBe(false);
    expect(buddy.problemFor).toBe('camera');
    expect(buddy.problem).toBe('buddy3d.notTurned');
  });

  it('reads the timelapse start the module recorded', async () => {
    routes.listCameras.mockResolvedValue({
      items: [
        {
          name: 'camera',
          status: { timelapse: true, timelapse_since: '2026-11-26T10:00:00Z' },
        },
      ],
    });
    const value = store();
    await value.load();
    expect(value.timelapseSince('camera')).toBe(
      Date.parse('2026-11-26T10:00:00Z'),
    );
  });

  it('knows no start while the module reports none', async () => {
    routes.listCameras.mockResolvedValue(cameras(true));
    const value = store();
    await value.load();
    expect(value.timelapseSince('camera')).toBeUndefined();
    expect(value.timelapseSince('unknown')).toBeUndefined();
  });

  it('ignores an older response after a newer one', async () => {
    const old = deferred<ReturnType<typeof cameras>>();
    routes.listCameras.mockReturnValueOnce(old.promise);
    const value = store();
    const pending = value.load();
    routes.listCameras.mockResolvedValue(cameras(true));
    await value.load();
    old.resolve(cameras(false));
    await pending;
    expect(value.pairedAs('camera')?.status?.timelapse).toBe(true);
  });

  it('reads again after a command, whether or not it was taken', async () => {
    const value = store();
    routes.listCameras.mockResolvedValue(cameras(true));
    expect(await value.control('camera', { timelapse: true })).toBe(true);
    expect(value.pairedAs('camera')?.status?.timelapse).toBe(true);
    routes.controlCamera.mockRejectedValue(new Error('refused'));
    routes.listCameras.mockResolvedValue(cameras(false));
    expect(await value.control('camera', { timelapse: true })).toBe(false);
    expect(value.pairedAs('camera')?.status?.timelapse).toBe(false);
  });

  it('ignores a failed older read after a newer successful read', async () => {
    let reject!: (error: Error) => void;
    const old = new Promise<ReturnType<typeof cameras>>((_done, fail) => {
      reject = fail;
    });
    routes.listCameras.mockReturnValueOnce(old);
    const value = store();
    const pending = value.load();
    routes.listCameras.mockResolvedValue(cameras(true));
    await value.load();
    reject(new Error('old read failed'));
    await pending;
    expect(value.readFailed).toBe(false);
    expect(value.problem).toBe('');
    expect(value.pairedAs('camera')?.status?.timelapse).toBe(true);
  });
});

describe('Buddy3D restart', () => {
  const connected = (on: boolean) => ({
    items: [{ name: 'camera', connected: on }],
  });

  it('waits until the camera has gone and connected again', async () => {
    vi.useFakeTimers();
    routes.listCameras.mockResolvedValue(connected(true));
    const value = store();
    const sent = vi.fn();
    const done = value.restart('camera', sent);
    await vi.advanceTimersByTimeAsync(0);
    expect(sent).toHaveBeenCalledOnce();
    expect(value.restarting('camera')).toBe(true);
    // Still connected on the first read: the camera has not dropped yet.
    await vi.advanceTimersByTimeAsync(2000);
    expect(value.restarting('camera')).toBe(true);
    routes.listCameras.mockResolvedValue(connected(false));
    await vi.advanceTimersByTimeAsync(2000);
    routes.listCameras.mockResolvedValue(connected(true));
    await vi.advanceTimersByTimeAsync(2000);
    expect(await done).toBe(true);
    expect(value.restarting('camera')).toBe(false);
    vi.useRealTimers();
  });

  it('gives up on a camera that does not come back', async () => {
    vi.useFakeTimers();
    routes.listCameras.mockResolvedValue(connected(false));
    const value = store();
    const done = value.restart('camera');
    await vi.advanceTimersByTimeAsync(3 * 60_000 + 2000);
    expect(await done).toBe(false);
    expect(value.restarting('camera')).toBe(false);
    vi.useRealTimers();
  });

  it('waits for nothing when the camera refused the restart', async () => {
    routes.controlCamera.mockRejectedValue(new Error('refused'));
    const value = store();
    const sent = vi.fn();
    expect(await value.restart('camera', sent)).toBeUndefined();
    expect(sent).not.toHaveBeenCalled();
    expect(value.restarting('camera')).toBe(false);
  });
});

describe('Buddy3D pairing', () => {
  it('answers the new token each pairing makes', async () => {
    declared.items = [{ name: 'camera', type: 'test/buddy3d', printer: 'p' }];
    routes.pairCamera.mockResolvedValueOnce({ token: 'first' });
    routes.pairCamera.mockResolvedValueOnce({ token: 'second' });
    const value = store();
    expect(await value.setUp('camera')).toBe('first');
    expect(await value.setUp('camera')).toBe('second');
    expect(routes.pairCamera).toHaveBeenCalledWith({
      body: { name: 'camera', printer: 'p' },
    });
  });

  it('answers no token when pairing failed', async () => {
    declared.items = [{ name: 'camera', type: 'test/buddy3d', printer: 'p' }];
    routes.pairCamera.mockRejectedValue(new Error('refused'));
    expect(await store().setUp('camera')).toBeUndefined();
  });

  it('marks a pairing whose camera the core no longer has', async () => {
    const value = store();
    expect(value.orphaned('gone')).toBe(false);
    declared.items = [{ name: 'kept', type: 'test/buddy3d', printer: 'p' }];
    await value.loadDeclared();
    expect(value.orphaned('gone')).toBe(true);
    expect(value.orphaned('kept')).toBe(false);
  });
});
