// Why a change to a tool is refused.
//
// The module answers a reason for each tool, and the same reason in `params`
// when it refuses a change. Busy covers a filament change, and also a state
// the rules do not trust, such as ATTENTION. That one names the state
// instead, as Core's printer list labels it.
import { PRINTER_STATE_LABEL_KEY } from '@prusa/connect-ui/domain';
import { t as coreT, type Translate } from '@prusa/connect-ui/i18n';

import type { PrinterTools, Tool } from '../api';
import { stateOf } from '../printer-row';

/** The busy states: the printer is changing filament. */
const CHANGING = new Set(['BUSY', 'MANIPULATING']);

export const selectableLoad = (
  printer: PrinterTools | undefined,
  tool: Tool,
): string | undefined =>
  printer?.connected &&
  CHANGING.has(printer.state) &&
  tool.assign === 'busy' &&
  tool.reported !== null
    ? tool.load_id
    : undefined;

export const changingFilament = (state: string): boolean => CHANGING.has(state);

/** The text for a reason, and undefined when the change is allowed. */
export const reasonText = (
  t: Translate,
  reason: string,
  action: 'assign' | 'unassign',
  state: string,
  reported: string,
): string | undefined => {
  switch (reason) {
    case 'printing':
      return action === 'assign'
        ? t('materials.printer.assignPrinting')
        : t('materials.printer.unassignPrinting');
    case 'busy':
      return CHANGING.has(state)
        ? t('materials.printer.busy')
        : t('materials.printer.state', {
            state: coreT(PRINTER_STATE_LABEL_KEY[stateOf(true, state)]),
          });
    case 'load-interrupted':
      return t('materials.load.interrupted');
    case 'not-loaded':
      return t('materials.load.notLoaded');
    case 'spool-on-another-tool':
      return t('materials.load.spoolOnAnotherTool');
    case 'spool-archived':
      return t('materials.load.spoolArchived');
    case 'not-found':
      return t('materials.load.gone');
    case 'reported-empty':
      return t('materials.printer.reportedEmpty');
    case 'reported-loaded':
      return t('materials.printer.mismatch', { reported });
    case 'nfc':
      return t('materials.printer.nfc');
    default:
      return undefined;
  }
};

/**
 * The text for a TOOL_REFUSED the module answered, and undefined for any
 * other fault, which the page draws by its code.
 */
export const refusalText = (
  t: Translate,
  thrown: unknown,
  action: 'assign' | 'unassign',
  reported: string,
): string | undefined => {
  const params = refusalParams(thrown);
  if (!params) return undefined;
  return reasonText(t, params.reason, action, params.state, reported);
};

export const refusalParams = (
  thrown: unknown,
): { reason: string; state: string } | undefined => {
  if (typeof thrown !== 'object' || thrown === null) return undefined;
  const { code, params } = thrown as {
    code?: unknown;
    params?: { reason?: unknown; state?: unknown };
  };
  if (code !== 'materials/TOOL_REFUSED') return undefined;
  const text = (value: unknown): string =>
    typeof value === 'string' ? value : '';

  return { reason: text(params?.reason), state: text(params?.state) };
};
