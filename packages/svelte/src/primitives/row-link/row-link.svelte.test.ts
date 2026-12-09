import { afterEach, describe, expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import RowLinkProbe from '../../test/row-link-probe.svelte';

const names = ['Benchy.bgcode', 'Calibration cube.bgcode', 'Housing.bgcode'];

/** The centre of an element, which is where a pointer would land on it. */
const hitAtCentre = (element: Element): Element | null => {
  const box = element.getBoundingClientRect();
  return document.elementFromPoint(
    box.left + box.width / 2,
    box.top + box.height / 2,
  );
};

const linkOf = (name: string) =>
  document.querySelector(`[data-row="${name}"] a`);
const stateOf = (name: string) =>
  document.querySelector(`[data-row="${name}"] [data-part="state"]`)!;

// WebKit before 2026 and Chromium before 91 position nothing against a
// `<tr>`. This sheet makes the test's Chromium do the same.
let unpositioned: HTMLStyleElement | undefined;
const ignoreRowPosition = () => {
  unpositioned = document.createElement('style');
  // `!important` outranks the row's own `relative` class.
  unpositioned.textContent = 'tr { position: static !important; }';
  document.head.append(unpositioned);
};
afterEach(() => {
  unpositioned?.remove();
  unpositioned = undefined;
});

describe('row link', () => {
  it('opens each row through its own link', async () => {
    await render(RowLinkProbe, { props: { names } });
    for (const name of names)
      expect(hitAtCentre(stateOf(name))).toBe(linkOf(name));
  });

  it('keeps each row to its own link where a row is not positioned', async () => {
    await render(RowLinkProbe, { props: { names } });
    ignoreRowPosition();
    for (const name of names)
      expect(hitAtCentre(stateOf(name))).toBe(linkOf(name));
  });

  it('leaves the header and a lifted control pressable where a row is not positioned', async () => {
    await render(RowLinkProbe, { props: { names } });
    ignoreRowPosition();
    const sort = page.getByRole('button', { name: 'Name' }).element();
    expect(hitAtCentre(sort)?.closest('button')).toBe(sort);
    const print = document.querySelector(
      `[data-row="${names.at(0) ?? ''}"] button`,
    )!;
    expect(hitAtCentre(print)?.closest('button')).toBe(print);
  });
});
