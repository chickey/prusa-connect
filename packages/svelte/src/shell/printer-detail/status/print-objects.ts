// The objects of a running print, joined to the outlines its file labels.
import type { JobObject, PrintObject } from '../../../domain';

/** One object as the bed drawing and the list beside it show it. */
export interface DrawnObject {
  readonly id: number;
  readonly name: string | undefined;
  readonly cancelled: boolean;
  /** SVG points on a bed `depth` deep, front at the bottom; undefined with no outline. */
  readonly points: string | undefined;
  /** Where the object's number sits: the mean of its points. */
  readonly label: { readonly x: number; readonly y: number } | undefined;
  /** The smallest box around the drawn points; undefined with no outline. */
  readonly box: Box | undefined;
}

/** A rectangle in SVG coordinates on the bed. */
export interface Box {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

/** The fewest points that enclose an area. */
const MIN_POINTS = 3;

/**
 * Joins what the machine reports to the outlines by id, never by position:
 * the ids can have gaps, and the file can label an object the machine has not
 * reported yet. The machine's name wins, and the slicer's fills in.
 */
export const drawnObjects = (
  reported: readonly JobObject[],
  outlines: readonly PrintObject[] | undefined,
  depth: number | undefined,
): readonly DrawnObject[] => {
  const byId = new Map(outlines?.map((outline) => [outline.id, outline]));

  return reported.map((object) => {
    const outline = byId.get(object.id);
    const points = outline?.outline ?? [];
    const drawn = depth !== undefined && points.length >= MIN_POINTS;

    return {
      id: object.id,
      name: object.name ?? outline?.name,
      cancelled: object.cancelled,
      points: drawn
        ? points
            .map((point) => `${String(point.x)},${String(depth - point.y)}`)
            .join(' ')
        : undefined,
      label: drawn
        ? {
            x: points.reduce((sum, point) => sum + point.x, 0) / points.length,
            y:
              depth -
              points.reduce((sum, point) => sum + point.y, 0) / points.length,
          }
        : undefined,
      box: drawn
        ? boxOf(points.map((p) => ({ x: p.x, y: depth - p.y })))
        : undefined,
    };
  });
};

const boxOf = (
  points: readonly { readonly x: number; readonly y: number }[],
): Box => {
  const xs = points.map((point) => point.x);
  const ys = points.map((point) => point.y);
  const x = Math.min(...xs);
  const y = Math.min(...ys);

  return {
    x,
    y,
    width: Math.max(...xs) - x,
    height: Math.max(...ys) - y,
  };
};

/** The space left around the objects, as a part of their larger side. */
const MARGIN = 0.15;

/**
 * The part of the bed that holds the drawn objects, with a margin, in the
 * bed's own shape so the drawing keeps its size on the page. It never reaches
 * past the bed. With nothing drawn it is the whole bed.
 */
export const croppedView = (
  objects: readonly DrawnObject[],
  bed: { readonly x_mm: number; readonly y_mm: number },
): Box => {
  const boxes = objects.flatMap((object) => object.box ?? []);
  const whole = { x: 0, y: 0, width: bed.x_mm, height: bed.y_mm };
  if (boxes.length === 0) return whole;

  const around = boxOf(
    boxes.flatMap((box) => [
      { x: box.x, y: box.y },
      { x: box.x + box.width, y: box.y + box.height },
    ]),
  );
  const margin = Math.max(around.width, around.height) * MARGIN;
  const ratio = bed.x_mm / bed.y_mm;
  const width = Math.min(
    bed.x_mm,
    Math.max(around.width + 2 * margin, (around.height + 2 * margin) * ratio),
  );
  const height = width / ratio;
  const clamp = (start: number, size: number, limit: number): number =>
    Math.min(Math.max(start, 0), limit - size);

  return {
    x: clamp(around.x + around.width / 2 - width / 2, width, bed.x_mm),
    y: clamp(around.y + around.height / 2 - height / 2, height, bed.y_mm),
    width,
    height,
  };
};
