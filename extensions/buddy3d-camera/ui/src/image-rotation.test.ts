import { describe, expect, it } from 'vitest';

import { cameraTurn } from './image-rotation';

describe('the turn pad of a turned camera picture', () => {
  it('sends the camera the turn the person sees on the picture', () => {
    expect(cameraTurn('up', 0)).toBe('up');
    expect(cameraTurn('left', 0)).toBe('left');

    expect(cameraTurn('up', 90)).toBe('left');
    expect(cameraTurn('right', 90)).toBe('up');
    expect(cameraTurn('down', 90)).toBe('right');
    expect(cameraTurn('left', 90)).toBe('down');

    expect(cameraTurn('up', 180)).toBe('down');
    expect(cameraTurn('down', 180)).toBe('up');
    expect(cameraTurn('left', 180)).toBe('right');
    expect(cameraTurn('right', 180)).toBe('left');

    expect(cameraTurn('up', 270)).toBe('right');
    expect(cameraTurn('left', 270)).toBe('up');
  });
});
