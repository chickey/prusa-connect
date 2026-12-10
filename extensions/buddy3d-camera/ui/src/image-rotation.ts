// The turn pad of a camera whose picture the core turns. The camera turns in
// its own frame, so a turn the person asks for on the picture is turned back
// by the picture's rotation before it is sent.
import type { Direction } from './api';

/** The directions clockwise, so turning the picture is a step along them. */
const clockwise: readonly Direction[] = ['up', 'right', 'down', 'left'];

/**
 * The turn to send the camera for a turn the person asked for on the picture,
 * which is turned clockwise by rotation degrees: on a picture turned by 90°,
 * up on the screen is the camera's left.
 */
export const cameraTurn = (seen: Direction, rotation: number): Direction =>
  clockwise[(clockwise.indexOf(seen) + 4 - rotation / 90) % 4] ?? seen;
