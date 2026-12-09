interface ReplaceQuestionBase {
  /** The name already taken. Undefined closes the question. */
  name: string | undefined;
  /** True when the file is to be printed once it replaces the other. */
  print?: boolean | undefined;
  onReplace: () => void;
  onKeep: () => void;
}

/** A file sent to the printer onto a name the printer holds. */
interface PrinterReplaceQuestionProps extends ReplaceQuestionBase {
  inStorage?: false | undefined;
  /**
   * True when the printer lists its file read-only and refuses to delete it,
   * so the question says why and offers no replace.
   */
  readOnly?: boolean | undefined;
  /** Sends the file under a free name and leaves the printer's file alone. */
  onKeepBoth: () => void;
  /** Prints the file the printer already holds and sends nothing, for a print. */
  onPrintHeld?: (() => void) | undefined;
  /** True when the file is a firmware image to be flashed once it lands. */
  flash?: boolean | undefined;
  /** Flashes the firmware the printer already holds and sends nothing. */
  onFlashHeld?: (() => void) | undefined;
  /**
   * Hands the file the printer already holds to the module's choice the
   * person picked for the dropped file, such as a queue, and sends nothing.
   * Given only for a file dropped with such a choice.
   */
  onUseHeld?: (() => void) | undefined;
}

/**
 * A file the person chose to keep in this server's storage, onto a name a
 * file there holds. The storage picks no free name, so the only answers are
 * Replace and Cancel.
 */
interface StorageReplaceQuestionProps extends ReplaceQuestionBase {
  inStorage: true;
  readOnly?: undefined;
  onKeepBoth?: undefined;
  onPrintHeld?: undefined;
  flash?: undefined;
  onFlashHeld?: undefined;
  onUseHeld?: undefined;
}

export type ReplaceQuestionProps =
  PrinterReplaceQuestionProps | StorageReplaceQuestionProps;
