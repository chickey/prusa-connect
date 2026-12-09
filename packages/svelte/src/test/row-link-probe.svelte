<!-- A table of linked rows: a stretched name link, a plain cell, a lifted button. -->
<script lang="ts">
  import { Button } from '../primitives/button';
  import { ABOVE_ROW_LINK, LINKED_ROW, ROW_LINK } from '../primitives/row-link';
  import {
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
  } from '../primitives/table';

  let { names }: { names: readonly string[] } = $props();
</script>

<Table>
  <TableHeader>
    <TableRow>
      <TableHead><Button variant="ghost" size="sm">Name</Button></TableHead>
      <TableHead>State</TableHead>
      <TableHead class="sr-only">Actions</TableHead>
    </TableRow>
  </TableHeader>
  <TableBody>
    {#each names as name (name)}
      <TableRow class={LINKED_ROW} data-row={name}>
        <TableCell><a href="#{name}" class={ROW_LINK}>{name}</a></TableCell>
        <TableCell data-part="state">Finished</TableCell>
        <TableCell>
          <Button variant="secondary" size="sm" class={ABOVE_ROW_LINK}
            >Print</Button
          >
        </TableCell>
      </TableRow>
    {/each}
  </TableBody>
</Table>
