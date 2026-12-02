// What a file on a printer's drive is.
import { isPrintFile } from '../../../domain';

import type { PrinterFileEntry } from './types';

export const SPLIT_ROW = 'flex flex-col gap-4';

export const SPLIT_LEADING = 'border-b border-border pb-4';

export const SPLIT_TRAILING = '';

/** A firmware image the printer can write to itself. */
const FIRMWARE = /\.bbf$/i;
/** A model the printer stores and cannot start. */
const MODEL = /\.(?:3mf|stl|obj)$/i;

export const nameOf = (entry: PrinterFileEntry): string =>
  entry.display_name ?? entry.name;

export const isPrintable = (entry: PrinterFileEntry): boolean =>
  !entry.folder && isPrintFile(nameOf(entry));

/** Whether a file of this name is a firmware image. */
export const isFirmwareName = (name: string): boolean => FIRMWARE.test(name);

export const isFirmware = (entry: PrinterFileEntry): boolean =>
  !entry.folder && isFirmwareName(nameOf(entry));

export const isModel = (entry: PrinterFileEntry): boolean =>
  !entry.folder && MODEL.test(nameOf(entry));
