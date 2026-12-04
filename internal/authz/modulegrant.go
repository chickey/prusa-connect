package authz

// requireNarrowModuleGrant refuses a write that gives a module instance a role
// above operator on a printer. A module instance is a sink or a history
// provider. A person lets a module operate one printer, so a grant to one is
// written device by device at operator. The check caps the role on each
// printer and does not count the printers.
//
// What it refuses is each tuple that gives the module a relation which confers
// more than operator does on the same object. That is manager or owner on a
// device, and manager on a resource kind.
//
// A module instance may still be given operator, viewer and blocked on a
// device and on a resource kind, and viewer on the org. The vocabulary already
// keeps a module out of every other org role, and the grant surface does not
// write on a device group. A userset subject is a person's group and is not a
// module. Withdrawing is never refused here, so a grant written earlier can
// always be taken back.
func requireNarrowModuleGrant(grant Tuple) error {
	if !refusedForModule(grant) {
		return nil
	}

	return moduleGrantTooWide.New("a module instance is not given this relation on this object").
		With(paramObject(grant.object), paramRelation(grant.relation), paramSubject(grant.subject))
}

// refusedForModule reports whether the rule refuses the tuple.
func refusedForModule(grant Tuple) bool {
	return isModuleInstance(grant.subject) && tooWideForModule(grant.object.typ, grant.relation)
}

func isModuleInstance(subject Subject) bool {
	return !subject.IsUserset() && (subject.typ == TypeSink || subject.typ == TypeHistory)
}

// tooWideForModule reports whether a relation confers an action that operator
// on the same object does not. The mask alone is also true for the structure
// relations on a device and a resource kind (org, parent, group and agent).
// The vocabulary never lets a module be the subject of those, so the question
// is only asked behind isModuleInstance.
func tooWideForModule(objectType Type, relation Relation) bool {
	return conferred(objectType, relation)&^conferred(objectType, RelOperator) != 0
}
