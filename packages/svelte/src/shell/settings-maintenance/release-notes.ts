// A small, safe reader for the release notes of an update. The notes are
// markdown from the Beta Portal or from GitHub, and are shown as plain
// elements: nothing here produces HTML, so text can never become markup.

export type Inline =
  | { kind: 'text'; text: string }
  | { kind: 'code'; text: string }
  | { kind: 'bold'; text: string }
  | { kind: 'link'; text: string; href: string };

export type Block =
  | { kind: 'heading'; level: 3 | 4; inlines: Inline[] }
  | { kind: 'list'; ordered: false; items: Inline[][] }
  | { kind: 'list'; ordered: true; start: number; items: Inline[][] }
  | { kind: 'paragraph'; inlines: Inline[] }
  | { kind: 'code'; text: string };

// Code, bold, and a link to an http(s) address. Any other link stays text.
const inlinePattern =
  /`([^`\n]+)`|\*\*([^*\n]+)\*\*|\[([^\]\n]{1,300})\]\((https?:\/\/(?:[^\s()]|\([^\s()]*\))+)\)/g;

export function parseInline(source: string): Inline[] {
  const parts: Inline[] = [];
  let last = 0;
  for (const match of source.matchAll(inlinePattern)) {
    if (match.index > last) {
      parts.push({ kind: 'text', text: source.slice(last, match.index) });
    }
    const [, codeText, boldText, linkText, href] = match;
    if (codeText !== undefined) parts.push({ kind: 'code', text: codeText });
    else if (boldText !== undefined)
      parts.push({ kind: 'bold', text: boldText });
    else if (linkText !== undefined && href !== undefined)
      parts.push({ kind: 'link', text: linkText, href });
    last = match.index + match[0].length;
  }
  if (last < source.length) {
    parts.push({ kind: 'text', text: source.slice(last) });
  }
  return parts;
}

const heading = /^(#{1,6})[ \t]+(.+)$/;
const bullet = /^\s*[-*+][ \t]+(.*)$/;
const numbered = /^\s*(\d{1,9})[.)][ \t]+(.*)$/;
const indented = /^\s{2,}\S/;
const tableRow = /^\s*\|/;
const quote = /^\s{0,3}>[ \t]?(.*)$/;
const rule = /^\s{0,3}([-*_])(?:[ \t]*\1){2,}[ \t]*$/;
// A fence line holds only backticks and an info word, so a line that starts
// with inline code in triple backticks stays text.
const fence = /^\s*```[\w+-]*\s*$/;

export function parseReleaseNotes(text: string): Block[] {
  const blocks: Block[] = [];
  let paragraph: string[] = [];
  let list: { ordered: boolean; start: number; items: string[] } | undefined;
  let code: string[] | undefined;
  let table: string[] = [];

  const flush = () => {
    if (paragraph.length > 0) {
      blocks.push({
        kind: 'paragraph',
        inlines: parseInline(paragraph.join('\n')),
      });
    }
    if (list !== undefined) {
      const items = list.items.map(parseInline);
      blocks.push(
        list.ordered
          ? { kind: 'list', ordered: true, start: list.start, items }
          : { kind: 'list', ordered: false, items },
      );
    }
    if (table.length > 0) {
      blocks.push({ kind: 'code', text: table.join('\n') });
    }
    paragraph = [];
    list = undefined;
    table = [];
  };

  for (const line of text.replace(/\r\n?/g, '\n').split('\n')) {
    if (code !== undefined) {
      if (fence.test(line)) {
        blocks.push({ kind: 'code', text: code.join('\n') });
        code = undefined;
      } else {
        code.push(line);
      }
      continue;
    }
    if (fence.test(line)) {
      flush();
      code = [];
      continue;
    }
    if (line.trim() === '') {
      flush();
      continue;
    }
    if (rule.test(line)) {
      flush();
      continue;
    }
    const [, marks, title] = heading.exec(line) ?? [];
    if (marks !== undefined && title !== undefined && title.trim() !== '') {
      flush();
      blocks.push({
        kind: 'heading',
        level: marks.length <= 3 ? 3 : 4,
        inlines: parseInline(title.trim()),
      });
      continue;
    }
    if (tableRow.test(line)) {
      if (table.length === 0) flush();
      table.push(line);
      continue;
    }
    const [, dash] = bullet.exec(line) ?? [];
    const [, number, digit] = numbered.exec(line) ?? [];
    const item = dash ?? digit;
    // CommonMark: only "1." interrupts a paragraph, and a numbered line
    // indented inside a bullet item continues that item.
    const continues =
      dash === undefined &&
      number !== undefined &&
      Number(number) !== 1 &&
      (paragraph.length > 0 ||
        (list?.ordered === false && indented.test(line)));
    if (item !== undefined && item.trim() !== '' && !continues) {
      const ordered = dash === undefined;
      if (list?.ordered !== ordered) flush();
      (list ??= {
        ordered,
        start: Number(number ?? 1),
        items: [],
      }).items.push(item.trim());
      continue;
    }
    if (list !== undefined && indented.test(line)) {
      const at = list.items.length - 1;
      list.items[at] = `${list.items[at] ?? ''} ${line.trim()}`;
      continue;
    }
    if (table.length > 0 || list !== undefined) flush();
    const [, quoted] = quote.exec(line) ?? [];
    paragraph.push((quoted ?? line).trim());
  }
  if (code !== undefined) blocks.push({ kind: 'code', text: code.join('\n') });
  flush();
  return blocks;
}
