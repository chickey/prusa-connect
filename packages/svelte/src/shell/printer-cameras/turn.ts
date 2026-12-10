import type { CameraRotation } from '../../data';

const turned = {
  0: '',
  90: 'rotate-90',
  180: 'rotate-180',
  270: '-rotate-90',
} as const;

/**
 * The classes that turn a picture about its centre inside an `@container-size`
 * frame, so the turned picture fills the frame.
 */
export const turnClasses = (rotation: CameraRotation = 0): string[] => [
  'absolute top-1/2 left-1/2 -translate-1/2',
  rotation % 180 === 0 ? 'size-full' : 'quarter-turned',
  turned[rotation],
];
