---
title: "ADR-20261201-qc4: the server gives a module no role above operator on a printer"
description: "The grant routes refuse a grant that would let a module instance administer printers or resource kinds, so the rule that a module is given operator on a printer and no more holds whoever writes the request."
date: 2026-12-01
status: accepted
supersedes: []
amends:
  - ADR-20261119-fet
tags:
  - adr
  - extensions
  - authorization
---
# ADR-20261201-qc4: the server gives a module no role above operator on a printer

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends [ADR-20261119-fet](20261119-fet-a-person-lets-a-module-operate-one-printer-from-the-module.md)

[ADR-20261119-fet](20261119-fet-a-person-lets-a-module-operate-one-printer-from-the-module.md) says a person lets a module operate one printer. That rule held because the module's page wrote one grant per printer. Any other request through the grant routes could write more. This record moves the rule into the server.

A module instance is a sink or a history provider: the subjects `sink:<name>` and `history:<name>`.

## rules

1. A grant whose subject is a module instance is refused when its relation is `manager` or `owner` on a device, or `manager` on a resource kind. The refusal is the error code `MODULE_GRANT_TOO_WIDE`, status 422.
2. The check is in `authz.Store.WriteGrant`, before the grant is decided by the graph. Every writer that goes through the grant functions meets it: the grant routes, the install approval and the command line. Copying a printer's grants onto a camera writes no tuple the rule refuses. A wide grant written on the printer before this record still reaches its camera through the parent edge until it is withdrawn (rule 4). No transport and no page holds a copy.
3. A module instance may still hold `operator`, `viewer` and `blocked` on a device and on a resource kind, and `viewer` on the org. `blocked` only takes access away from the module. The install approval writes `viewer` on the org and `operator` on a resource kind from the manifest permissions. They do not let a module act on a printer.
4. The vocabulary already keeps a module out of every org role but `viewer`, and the grant routes do not write on a device group. Rule 1 does not repeat either. A grant written before this record stays until it is withdrawn.
5. A grant to a person, a group or a service account is not changed by this record.
6. A module instance is never given a dangerous verb through the verb grant route, with the same code.
7. Withdrawing a grant is never refused for its width, so a grant written before this record can be taken back.
8. Manager is the only role that carries `view_audit` for a sink, so a sink cannot be given audit sight of a printer. A history provider is different: the projection adds `view_audit` to every provider that observes a device, so it reads the audit record at `viewer`.
9. The routes can still write `viewer` on the org and `operator` on a resource kind for a module without the install approval. A person's confirmation of those grants is a separate decision.
10. A module instance cannot be given `admit_device`, `develop_device` or `configure_resource` as itself, because `manager` on a resource kind is the only relation that carries them. It cannot send a `configure` verb as itself either, because only `manager` and `owner` on a device carry `configure`. A call a module makes for a person it is serving is decided for that person and is not changed.

## enforcement

`TestAModuleInstanceIsGivenNoRoleAboveOperatorOnAPrinter`, `TestAModuleInstanceIsGivenNoDangerousVerb` (rule 6), `TestACameraCopyWritesNoModuleTupleTheRuleRefuses` (rule 2) and `TestAWithdrawalOfAModuleGrantIsNeverRefusedForItsWidth` in `internal/authz` hold rules 1, 3, 5 and 7 on both engines. `TestTheModuleCeilingRefusesExactlyTheRelationsAboveOperator` holds rule 1 against the vocabulary. Of every tuple a module can be the subject of, it refuses `manager` and `owner` on a device and `manager` on a resource kind. It refuses no other tuple. `TestTheGrantsAModuleInstanceMayStillHoldNeverReachAnotherPrinter` holds that a module with the widest grants rule 3 leaves operates its one printer and no other. `TestAModuleInstanceIsNotGivenManagerOnAPrinterOverHTTP` in `internal/app` holds the status and the code on the route a page uses. `TestAModuleCannotBeGrantedAdmissionAsItself` in `internal/app` holds rule 10 for `admit_device`. `TestOperatorCarriesNoneOfTheActionsAModuleIsDenied` in `internal/authz` holds that `operator` carries none of the actions rule 10 lists.

## rejected

| option | why not |
|---|---|
| refuse every module grant but `operator` on one device | the install approval writes org `viewer` and kind `operator` through the same function, so installs would fail |
| check in the grant route | the install approval and any later writer would skip it |
| check in the module's page | a script in the person's page is the writer this rule is for |
