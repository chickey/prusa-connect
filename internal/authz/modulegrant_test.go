package authz

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// TestAModuleInstanceIsGivenNoRoleAboveOperatorOnAPrinter holds the rule that a
// module instance, which is a sink or a history provider, is never written
// manager or owner on a printer, or manager on a resource kind, while a person
// or a service account is.
func TestAModuleInstanceIsGivenNoRoleAboveOperatorOnAPrinter(t *testing.T) {
	t.Parallel()

	forEachEngine(t, func(t *testing.T, e engine) {
		store := seedFixture(t, e)
		root := subjectOf(t, "user:root")

		for _, text := range []string{
			"device:p-alpha#manager@sink:queue",
			"device:p-alpha#owner@sink:queue",
			"device:p-alpha#manager@history:past",
			"resource_kind:storage#manager@sink:queue",
		} {
			wrote, err := store.WriteGrant(t.Context(), root, mustTuple(t, text))
			require.Falsef(t, wrote, "%s was written", text)
			requireCode(t, err, CodeModuleGrantTooWide())
		}

		for _, text := range []string{
			"device:p-alpha#operator@sink:queue",
			"device:p-alpha#viewer@sink:queue",
			"device:p-alpha#blocked@sink:queue",
			"org:acme#viewer@sink:queue",
			"org:acme#viewer@history:past",
			"resource_kind:storage#operator@sink:queue",
			"resource_kind:storage#viewer@sink:queue",
			"resource_kind:storage#blocked@sink:queue",
			"device:p-beta#manager@service_account:sa-ci",
			"resource_kind:storage#manager@user:alice",
		} {
			_, err := store.WriteGrant(t.Context(), root, mustTuple(t, text))
			require.NoErrorf(t, err, "%s was refused", text)
		}
	})
}

// TestAWithdrawalOfAModuleGrantIsNeverRefusedForItsWidth lets a manager tuple
// the graph already holds be taken back.
func TestAWithdrawalOfAModuleGrantIsNeverRefusedForItsWidth(t *testing.T) {
	t.Parallel()

	forEachEngine(t, func(t *testing.T, e engine) {
		store := seedFixture(t, e)
		root := subjectOf(t, "user:root")
		wide := mustTuple(t, "device:p-alpha#manager@sink:queue")

		require.NoError(t, store.Write(t.Context(), wide))
		require.NoError(t, store.WithdrawGrant(t.Context(), root, wide))

		left, err := store.Grants(t.Context(), root, deviceOf(t, "p-alpha"))
		require.NoError(t, err)
		require.NotContains(t, tupleTexts(left), wide.String())
	})
}

// TestTheGrantsAModuleInstanceMayStillHoldNeverReachAnotherPrinter gives a sink
// the widest grants the rule leaves allowed: viewer on the org, operator on the
// storage resource kind and operator on one printer. It operates that printer
// and no other, and holds no action beyond observe on the rest of the fleet.
// A block on the printer it operates takes the operation back.
func TestTheGrantsAModuleInstanceMayStillHoldNeverReachAnotherPrinter(t *testing.T) {
	t.Parallel()

	forEachEngine(t, func(t *testing.T, e engine) {
		store := seedFixture(t, e)
		root := subjectOf(t, "user:root")
		queue := subjectOf(t, "sink:queue")

		for _, text := range []string{
			"org:acme#viewer@sink:queue",
			"resource_kind:storage#operator@sink:queue",
			"device:p-alpha#operator@sink:queue",
		} {
			_, err := store.WriteGrant(t.Context(), root, mustTuple(t, text))
			require.NoErrorf(t, err, "%s was refused", text)
		}

		operates := func(id string) bool {
			allowed, err := store.Can(t.Context(), queue, ActionOperate, deviceOf(t, id))
			require.NoError(t, err)

			return allowed
		}

		require.True(t, operates("p-alpha"))

		for _, id := range []string{"p-beta", "p-gamma", "p-delta"} {
			require.Falsef(t, operates(id), "the sink operates device:%s", id)

			for _, action := range []Action{ActionConfigure, ActionAdminister} {
				allowed, err := store.Can(t.Context(), queue, action, deviceOf(t, id))
				require.NoError(t, err)
				require.Falsef(t, allowed, "the sink holds %s on device:%s", action, id)
			}
		}

		_, err := store.WriteGrant(t.Context(), root, mustTuple(t, "device:p-alpha#blocked@sink:queue"))
		require.NoError(t, err)
		require.False(t, operates("p-alpha"), "a block on the printer left the sink operating it")
	})
}

// TestAModuleInstanceIsGivenNoDangerousVerb holds the verb grant route to the
// same rule as the role route.
func TestAModuleInstanceIsGivenNoDangerousVerb(t *testing.T) {
	t.Parallel()

	forEachEngine(t, func(t *testing.T, e engine) {
		store := seedFixture(t, e)

		grant, err := NewVerbGrant(deviceOf(t, "p-alpha"), verbForceGCode, subjectOf(t, "sink:queue"))
		require.NoError(t, err)

		wrote, err := store.WriteVerbGrant(t.Context(), subjectOf(t, "user:root"), grant)
		require.False(t, wrote)
		requireCode(t, err, CodeModuleGrantTooWide())

		var refusal *fault.Fault
		require.ErrorAs(t, err, &refusal)

		verb, ok := refusal.Params().Get(paramNameName)
		require.True(t, ok, "the refusal names no verb")
		require.Equal(t, verbForceGCode, verb.String())
	})
}

// TestTheModuleCeilingRefusesExactlyTheRelationsAboveOperator pins the
// refusal to the vocabulary. Of every tuple a module instance can be the
// subject of, the rule refuses manager and owner on a device and manager on a
// resource kind, and nothing else.
func TestTheModuleCeilingRefusesExactlyTheRelationsAboveOperator(t *testing.T) {
	t.Parallel()

	var refused []string

	for _, subject := range []string{"sink:queue", "history:past"} {
		for _, typ := range Types() {
			id := "p-alpha"
			if typ == TypeResourceKind {
				id = "storage"
			}

			object, err := NewObject(typ, id)
			if err != nil {
				continue
			}

			for _, relation := range Relations() {
				grant, tupleErr := NewTuple(object, relation, subjectOf(t, subject))
				if tupleErr != nil {
					continue
				}

				if refusedForModule(grant) {
					refused = append(refused, string(typ)+"#"+string(relation)+"@"+subject)
				}
			}
		}
	}

	require.ElementsMatch(t, []string{
		"device#manager@sink:queue",
		"device#owner@sink:queue",
		"resource_kind#manager@sink:queue",
		"device#manager@history:past",
		"device#owner@history:past",
		"resource_kind#manager@history:past",
	}, refused)
}

// TestACameraCopyWritesNoModuleTupleTheRuleRefuses holds that copying a
// printer's grants onto a camera writes no manager tuple for a module. A
// manager tuple the graph already holds on the printer still reaches the
// camera through the parent edge, and withdrawing it from the printer takes
// that reach away while the copied operator tuple stays.
func TestACameraCopyWritesNoModuleTupleTheRuleRefuses(t *testing.T) {
	t.Parallel()

	forEachEngine(t, func(t *testing.T, e engine) {
		store := seedFixture(t, e)
		root := subjectOf(t, "user:root")
		queue := subjectOf(t, "sink:queue")
		past := subjectOf(t, "history:past")
		camera := deviceOf(t, "cam-new")

		require.NoError(t, store.UpsertDevices(t.Context(), DeviceRow{ID: "cam-new", Name: "Camera"}))
		require.NoError(t, store.Write(t.Context(),
			mustTuple(t, "device:cam-new#org@org:acme"),
			mustTuple(t, "device:cam-new#parent@device:p-delta"),
			mustTuple(t, "device:p-delta#manager@sink:queue"),
			mustTuple(t, "device:p-delta#operator@sink:queue"),
			mustTuple(t, "device:p-delta#manager@history:past")))

		copied, err := store.CopyDeviceGrants(t.Context(), "p-delta", "cam-new")
		require.NoError(t, err)
		require.Positive(t, copied)

		held, err := store.Grants(t.Context(), root, camera)
		require.NoError(t, err)
		require.Contains(t, tupleTexts(held), "device:cam-new#operator@sink:queue")
		require.NotContains(t, tupleTexts(held), "device:cam-new#manager@sink:queue")
		require.NotContains(t, tupleTexts(held), "device:cam-new#manager@history:past")

		can := func(subject Subject, action Action) bool {
			allowed, canErr := store.Can(t.Context(), subject, action, camera)
			require.NoError(t, canErr)

			return allowed
		}

		require.True(t, can(queue, ActionAdminister),
			"the manager tuple on the printer did not reach the camera through the parent edge")

		require.NoError(t, store.WithdrawGrant(t.Context(), root, mustTuple(t, "device:p-delta#manager@sink:queue")))
		require.NoError(t, store.WithdrawGrant(t.Context(), root, mustTuple(t, "device:p-delta#manager@history:past")))

		require.False(t, can(queue, ActionAdminister))
		require.False(t, can(queue, ActionConfigure))
		require.True(t, can(queue, ActionOperate))
		require.False(t, can(past, ActionAdminister))
	})
}

// TestOperatorCarriesNoneOfTheActionsAModuleIsDenied pins the vocabulary facts
// the module rule relies on. Operator on a device carries no configure,
// administer or view_audit, and operator on a resource kind carries no
// configure_resource, admit_device or develop_device.
func TestOperatorCarriesNoneOfTheActionsAModuleIsDenied(t *testing.T) {
	t.Parallel()

	require.Zero(t, conferred(TypeDevice, RelOperator)&(maskConfigure|maskAdminister|maskViewAudit))
	require.Zero(t, conferred(TypeResourceKind, RelOperator)&
		(maskConfigureResource|maskAdmitDevice|maskDevelopDevice))
}
