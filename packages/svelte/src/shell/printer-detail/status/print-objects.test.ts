import { describe, expect, it } from 'vitest';

import { croppedView, drawnObjects } from './print-objects';

const square = (x: number, y: number, side: number) => [
  { x, y },
  { x: x + side, y },
  { x: x + side, y: y + side },
  { x, y: y + side },
];

describe('drawnObjects', () => {
  it('flips the outline so the front of the bed is at the bottom', () => {
    const [cube] = drawnObjects(
      [{ id: 0, cancelled: false }],
      [{ id: 0, name: 'Cube', outline: square(10, 20, 10) }],
      210,
    );

    expect(cube?.points).toBe('10,190 20,190 20,180 10,180');
    expect(cube?.label).toEqual({ x: 15, y: 185 });
    expect(cube?.name).toBe('Cube');
  });

  it('joins by id, so a gap in the ids keeps each outline on its object', () => {
    const drawn = drawnObjects(
      [
        { id: 2, cancelled: true },
        { id: 5, name: 'Named by the printer', cancelled: false },
      ],
      [
        { id: 0, name: 'Zero', outline: square(0, 0, 5) },
        { id: 2, name: 'Two', outline: square(100, 100, 10) },
        { id: 5, name: 'Five', outline: square(50, 50, 10) },
      ],
      200,
    );

    expect(
      drawn.map((object) => [object.id, object.name, object.label]),
    ).toEqual([
      [2, 'Two', { x: 105, y: 95 }],
      [5, 'Named by the printer', { x: 55, y: 145 }],
    ]);
    expect(drawn[0]?.cancelled).toBe(true);
  });

  it('lists an object with no outline, or no bed, without drawing it', () => {
    const reported = [{ id: 0, cancelled: false }];
    const line = [
      {
        id: 0,
        name: 'Line',
        outline: [
          { x: 0, y: 0 },
          { x: 1, y: 1 },
        ],
      },
    ];

    expect(drawnObjects(reported, undefined, 210)[0]?.points).toBeUndefined();
    expect(drawnObjects(reported, line, 210)[0]?.points).toBeUndefined();
    expect(
      drawnObjects(
        reported,
        [{ id: 0, name: 'A', outline: square(0, 0, 1) }],
        undefined,
      )[0]?.points,
    ).toBeUndefined();
  });
});

describe('croppedView', () => {
  const bed = { x_mm: 250, y_mm: 210 };
  const drawn = (...outlines: { x: number; y: number }[][]) =>
    drawnObjects(
      outlines.map((_, id) => ({ id, cancelled: false })),
      outlines.map((outline, id) => ({ id, name: String(id), outline })),
      bed.y_mm,
    );

  it('frames small objects in the bed shape with a margin', () => {
    const view = croppedView(
      drawn(square(100, 100, 10), square(120, 100, 10)),
      bed,
    );

    // 30 wide plus 15 % of it on each side, height in the bed's ratio.
    expect(view.width).toBeCloseTo(39);
    expect(view.width / view.height).toBeCloseTo(250 / 210);
    expect(view.x + view.width / 2).toBeCloseTo(115);
    expect(view.y + view.height / 2).toBeCloseTo(105);
  });

  it('stays inside the bed for objects at its edge', () => {
    const view = croppedView(drawn(square(0, 0, 10), square(0, 20, 10)), bed);

    expect(view.x).toBe(0);
    expect(view.y + view.height).toBeCloseTo(210);
  });

  it('shows the whole bed when the objects cover it or nothing is drawn', () => {
    const whole = { x: 0, y: 0, width: 250, height: 210 };

    expect(
      croppedView(drawn(square(0, 0, 10), square(200, 160, 50)), bed),
    ).toEqual(whole);
    expect(croppedView([], bed)).toEqual(whole);
  });
});
