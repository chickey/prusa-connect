import { expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import Probe from '../../test/camera-picture-probe.svelte';
import { listingOf, picturesOf } from './cameras.fixtures';

const camera = listingOf()[0]!;
const LOADS = picturesOf(camera).still!;
const NONE = '/no-still-for-this-camera.jpg';
// An img reads the failure a macrotask after it starts, and the reaction to the
// answer a microtask after that.
const settle = (): Promise<void> =>
  new Promise((resolve) => setTimeout(resolve, 150));
const state = () => page.getByTestId('state');

it('raises no problem for a still the camera has none of yet', async () => {
  let asked = 0;
  await render(Probe, {
    props: {
      camera,
      pictures: {
        still: NONE,
        stillIsEmpty: () => {
          asked += 1;

          return Promise.resolve(true);
        },
      },
    },
  });
  await expect.poll(() => asked).toBe(1);
  await settle();

  await expect.element(state()).toHaveTextContent('fine');
});

it('raises the problem for a still that is not empty', async () => {
  await render(Probe, {
    props: {
      camera,
      pictures: { still: NONE, stillIsEmpty: () => Promise.resolve(false) },
    },
  });

  await expect.element(state()).toHaveTextContent('failed');
});

it('raises the problem when the question itself fails', async () => {
  await render(Probe, {
    props: {
      camera,
      pictures: {
        still: NONE,
        stillIsEmpty: () => Promise.reject(new Error('unreachable')),
      },
    },
  });

  await expect.element(state()).toHaveTextContent('failed');
});

it('raises the problem when a still cannot be questioned at all', async () => {
  await render(Probe, { props: { camera, pictures: { still: NONE } } });

  await expect.element(state()).toHaveTextContent('failed');
});

// A camera that showed a picture and no longer does has lost its feed, even
// though the empty answer is the one a camera with none yet gives.
it('raises the problem for a camera that lost the picture it had', async () => {
  let asked = 0;
  const stillIsEmpty = (): Promise<boolean> => {
    asked += 1;

    return Promise.resolve(true);
  };
  const { rerender } = await render(Probe, {
    props: { camera, pictures: { still: LOADS, stillIsEmpty } },
  });
  await expect.element(page.getByRole('img')).toBeVisible();

  await rerender({ pictures: { still: NONE, stillIsEmpty } });

  await expect.element(state()).toHaveTextContent('failed');
  expect(asked).toBe(0);
});

// The answer to a question belongs to the moment it was asked. A picture that
// loaded since then is the newer news.
it('ignores an answer that arrives after a picture loaded', async () => {
  let answer: (empty: boolean) => void = () => undefined;
  let asked = 0;
  const stillIsEmpty = (): Promise<boolean> => {
    asked += 1;

    return new Promise<boolean>((resolve) => {
      answer = resolve;
    });
  };
  const { rerender } = await render(Probe, {
    props: { camera, pictures: { still: NONE, stillIsEmpty } },
  });
  await expect.poll(() => asked).toBe(1);

  await rerender({ pictures: { still: LOADS, stillIsEmpty } });
  await expect.element(page.getByRole('img')).toBeVisible();
  answer(false);
  await settle();

  await expect.element(state()).toHaveTextContent('fine');
});

// A live view that plays shows the camera works, so the answer to a question
// asked before it started is no news either.
it('ignores an answer that arrives while the live view plays', async () => {
  let answer: (empty: boolean) => void = () => undefined;
  let asked = 0;
  const stillIsEmpty = (): Promise<boolean> => {
    asked += 1;

    return new Promise<boolean>((resolve) => {
      answer = resolve;
    });
  };
  const failing = { still: NONE, live: LOADS, stillIsEmpty };
  const { rerender } = await render(Probe, {
    props: { camera, pictures: failing },
  });
  await expect.poll(() => asked).toBe(1);

  await rerender({ pictures: failing, playing: true });
  await expect.element(page.getByRole('img')).toBeVisible();
  await settle();
  answer(false);
  await settle();

  await expect.element(state()).toHaveTextContent('fine');
});

// What a camera showed before is no news about the camera it is pointed at
// now. One that never showed a picture may only have none yet.
it('asks, and raises nothing, for a picture moved to a camera with no still yet', async () => {
  let asked = 0;
  const stillIsEmpty = (): Promise<boolean> => {
    asked += 1;

    return Promise.resolve(true);
  };
  const { rerender } = await render(Probe, {
    props: { camera, pictures: { still: LOADS, stillIsEmpty } },
  });
  await expect.element(page.getByRole('img')).toBeVisible();

  await rerender({
    camera: { ...camera, name: 'streaming-only-cam' },
    pictures: { still: NONE, stillIsEmpty },
  });
  await expect.poll(() => asked).toBe(1);
  await settle();

  await expect.element(state()).toHaveTextContent('fine');
});
