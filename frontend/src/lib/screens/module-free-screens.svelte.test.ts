import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';

import { Fleet } from '@prusa/connect-ui/data';
import { createModuleLoader, SlotRegistry } from '@prusa/connect-ui/slots';

import { appContext } from '../../test/app-context';
import { json, stubClient } from '../../test/stub';
import WithSlots from '../../test/with-slots.svelte';
import Account from './account.svelte';
import Credentials from './credentials.svelte';
import People from './people.svelte';
import PersonAccess from './person-access.svelte';

// The screens that manage who may do what draw no module, so they import no
// module bundle.
describe.each([
  ['the people list', People],
  ['one person’s access page', PersonAccess],
  ['the account page', Account],
  ['the access credentials page', Credentials],
] as const)('%s', (_name, screen) => {
  it('imports no module bundle', async () => {
    const { client } = stubClient({});
    const registry = new SlotRegistry();
    const loader = createModuleLoader({
      client,
      registry,
      fleet: new Fleet(client),
    });
    const activate = vi.spyOn(loader, 'activate');
    const activateFor = vi.spyOn(loader, 'activateFor');

    await render(WithSlots, {
      props: {
        registry,
        loader,
        screen,
        ctx: appContext(
          { 'GET /api/v1/accounts': json(200, { items: [] }) },
          { params: { id: 'ada' } },
        ),
      },
    });

    expect(activate).not.toHaveBeenCalled();
    expect(activateFor).not.toHaveBeenCalled();
  });
});
