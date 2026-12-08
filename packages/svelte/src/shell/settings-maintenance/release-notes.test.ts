import { expect, test } from 'vitest';

import { parseInline, parseReleaseNotes } from './release-notes';

const text = (value: string) => ({ kind: 'text', text: value });

test('reads headings, bullets with wrapped lines, and paragraphs', () => {
  expect(
    parseReleaseNotes(
      '### Added\n\n- One item that\n  wraps.\n- Two.\n\nDone.',
    ),
  ).toEqual([
    { kind: 'heading', level: 3, inlines: [text('Added')] },
    {
      kind: 'list',
      ordered: false,
      items: [[text('One item that wraps.')], [text('Two.')]],
    },
    { kind: 'paragraph', inlines: [text('Done.')] },
  ]);
});

test('maps heading marks one to three to level 3 and four to six to level 4', () => {
  const levels = ['#', '##', '###', '####', '#####', '######'].map(
    (marks) => parseReleaseNotes(`${marks} T`)[0],
  );
  expect(
    levels.map((block) => (block?.kind === 'heading' ? block.level : 0)),
  ).toEqual([3, 3, 3, 4, 4, 4]);
});

test('keeps the line breaks of a paragraph', () => {
  expect(parseReleaseNotes('Line one\nLine two')).toEqual([
    { kind: 'paragraph', inlines: [text('Line one\nLine two')] },
  ]);
});

test('reads numbered lists and keeps a bullet list apart from them', () => {
  expect(parseReleaseNotes('1. one\n2. two\n- dash')).toEqual([
    {
      kind: 'list',
      ordered: true,
      start: 1,
      items: [[text('one')], [text('two')]],
    },
    { kind: 'list', ordered: false, items: [[text('dash')]] },
  ]);
});

test('keeps a number that starts a wrapped line inside its bullet', () => {
  expect(
    parseReleaseNotes(
      '- A caller that closes the request is counted as\n  499. It was logged as an error.',
    ),
  ).toEqual([
    {
      kind: 'list',
      ordered: false,
      items: [
        [
          text(
            'A caller that closes the request is counted as 499. It was logged as an error.',
          ),
        ],
      ],
    },
  ]);
});

test('keeps a number other than 1 inside the paragraph above it', () => {
  expect(parseReleaseNotes('Found in\n2. build')).toEqual([
    { kind: 'paragraph', inlines: [text('Found in\n2. build')] },
  ]);
});

test('starts a second list at its own number', () => {
  expect(parseReleaseNotes('1. a\n\n2. b')).toEqual([
    { kind: 'list', ordered: true, start: 1, items: [[text('a')]] },
    { kind: 'list', ordered: true, start: 2, items: [[text('b')]] },
  ]);
  expect(parseReleaseNotes('1. a\n   - b\n2. c').at(-1)).toEqual({
    kind: 'list',
    ordered: true,
    start: 2,
    items: [[text('c')]],
  });
});

test('lists an indented sub-bullet as an item of its own', () => {
  expect(parseReleaseNotes('- top\n    - sub')).toEqual([
    { kind: 'list', ordered: false, items: [[text('top')], [text('sub')]] },
  ]);
});

test('keeps a line that opens with inline triple backticks out of a fence', () => {
  const blocks = parseReleaseNotes('```foo``` is the command\n\n- later');
  expect(blocks.map((block) => block.kind)).toEqual(['paragraph', 'list']);
  expect(blocks[0]).toEqual({
    kind: 'paragraph',
    inlines: parseInline('```foo``` is the command'),
  });
});

test('keeps an unterminated fence as code and reads CRLF line endings', () => {
  expect(parseReleaseNotes('```bash\r\nls\r\nmore')).toEqual([
    { kind: 'code', text: 'ls\nmore' },
  ]);
});

test('drops a rule, strips a quote mark, and ignores an empty bullet', () => {
  expect(parseReleaseNotes('---\n> quoted\n\n- ')).toEqual([
    { kind: 'paragraph', inlines: [text('quoted')] },
    { kind: 'paragraph', inlines: [text('-')] },
  ]);
  expect(parseReleaseNotes('')).toEqual([]);
});

test('leaves a dash that is not a list, and seven hashes, as text', () => {
  expect(parseReleaseNotes('-5 degrees')).toEqual([
    { kind: 'paragraph', inlines: [text('-5 degrees')] },
  ]);
  expect(parseReleaseNotes('####### x')).toEqual([
    { kind: 'paragraph', inlines: [text('####### x')] },
  ]);
});

test('reads code, bold and an http link, with parentheses in the address', () => {
  expect(
    parseInline(
      '`a **b**` **c** [d](https://example.com/x_(y)) [e](javascript:1)',
    ),
  ).toEqual([
    { kind: 'code', text: 'a **b**' },
    text(' '),
    { kind: 'bold', text: 'c' },
    text(' '),
    { kind: 'link', text: 'd', href: 'https://example.com/x_(y)' },
    text(' [e](javascript:1)'),
  ]);
});

test('reads long unclosed input in a short time', () => {
  const started = performance.now();
  parseReleaseNotes('['.repeat(50_000));
  parseReleaseNotes('[a'.repeat(30_000));
  parseReleaseNotes('#' + ' '.repeat(50_000) + '\t');
  expect(performance.now() - started).toBeLessThan(500);
});
