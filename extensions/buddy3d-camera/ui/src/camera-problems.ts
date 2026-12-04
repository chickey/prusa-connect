import type { PairedCamera, Status } from './api';
import { cardStatusHealthy, storageOf } from './storage';
export interface CameraProblem {
  id: string;
  severity: 'error' | 'warning';
  key: string;
}
export const cameraProblems = (
  camera: PairedCamera | undefined,
  module: Status | undefined,
  readFailed: boolean,
): CameraProblem[] => {
  const problems: CameraProblem[] = [];
  const add = (
    id: string,
    severity: 'error' | 'warning',
    key: string,
  ): void => {
    problems.push({ id, severity, key });
  };
  if (readFailed) add('buddy-read', 'warning', 'buddy3d.problemStatus');
  if (module && (!module.ready || !module.listening || module.problem))
    add('buddy-module', 'error', 'buddy3d.problemModule');
  if (!camera) return problems;
  if (!camera.bound) add('buddy-pairing', 'warning', 'buddy3d.problemPairing');
  else if (!camera.connected) add('buddy-offline', 'error', 'buddy3d.offline');
  if (camera.problem) add('buddy-picture', 'error', 'buddy3d.problemPicture');
  if (!camera.connected) return problems;
  const storage = storageOf(camera);
  const recording = camera.status?.timelapse === true;
  const severity = recording ? 'error' : 'warning';
  if (!storage.card)
    add('buddy-sd-unknown', 'warning', 'buddy3d.sdUnavailable');
  else if (!storage.card.detected)
    add('buddy-sd-missing', severity, 'buddy3d.sdMissing');
  else {
    if (storage.card.status && !cardStatusHealthy(storage.card.status))
      add('buddy-sd-error', severity, 'buddy3d.sdCheck');
    if (storage.free === 0) add('buddy-sd-full', severity, 'buddy3d.sdFull');
    else if (storage.low) add('buddy-sd-low', 'warning', 'buddy3d.sdLow');
    if (storage.free === undefined || storage.total === undefined)
      add('buddy-sd-capacity', 'warning', 'buddy3d.spaceUnknown');
  }
  return problems;
};
/** Why local_cfg.tar cannot be made yet, as a locale key: the first setup step not done, or why the status is missing. */
export const setupBlocked = (
  module: Status | undefined,
  readFailed: boolean,
): { key: string } | undefined => {
  if (module?.srv_cfg) return undefined;
  const failed = module && setupChecks(module).find((check) => !check.ok);
  if (failed) return { key: failed.key };
  return {
    key: readFailed ? 'buddy3d.problemStatus' : 'buddy3d.problemModule',
  };
};
export interface SetupCheck {
  id: string;
  ok: boolean;
  key: string;
  values?: Record<string, string>;
  /** A locale key saying what to do, on a failed step only. */
  fix?: string;
  /** A locale key with a hint on a passed step. */
  hint?: string;
}
const step = (id: string, ok: boolean, fix: string): SetupCheck =>
  ok
    ? { id, ok, key: `buddy3d.check.${id}.ok` }
    : { id, ok, key: `buddy3d.check.${id}.failed`, fix };
/** The module's setup steps, each on its own, in the order a person fixes them. */
export const setupChecks = (module: Status): SetupCheck[] => {
  if (!module.ready) return [step('ready', false, 'buddy3d.check.ready.fix')];
  const address =
    module.port === 0
      ? module.address
      : `${module.address}:${String(module.port)}`;
  const checks = [
    step('data', module.data_granted, 'buddy3d.check.data.fix'),
    module.address === ''
      ? step('address', false, 'buddy3d.check.address.fix')
      : {
          ...step('address', true, ''),
          values: { address },
          ...(module.address_guessed
            ? { hint: 'buddy3d.check.address.guessed' }
            : {}),
        },
    step('port', module.port_granted, 'buddy3d.check.port.fix'),
  ];
  // A port never granted cannot open, so that step waits for the grant.
  if (module.port_granted && module.port !== 0)
    checks.push(
      step('listening', module.listening, 'buddy3d.check.listening.fix'),
    );
  return checks;
};
