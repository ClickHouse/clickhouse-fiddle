// Order and search rank of image tags in the version picker.

interface ParsedTag {
  tag: string;
  // Version components. Empty for a channel tag such as `head` or `latest`.
  nums: number[];
  // Image flavor suffix such as `alpine`. Empty for the default image.
  variant: string;
}

function parseTag(tag: string): ParsedTag {
  const dash = tag.indexOf('-');
  const version = dash < 0 ? tag : tag.slice(0, dash);
  const variant = dash < 0 ? '' : tag.slice(dash + 1);
  const nums = /^\d+(\.\d+)*$/.test(version) ? version.split('.').map(Number) : [];

  return { tag, nums, variant };
}

// A major-only tag such as `24` stays next to its minor versions.
const depth = (parsed: ParsedTag) => Math.max(parsed.nums.length, 2);

function compareTags(a: ParsedTag, b: ParsedTag): number {
  const aIsChannel = a.nums.length === 0;
  const bIsChannel = b.nums.length === 0;
  if (aIsChannel !== bIsChannel) {
    return aIsChannel ? -1 : 1;
  }

  const aIsDefault = a.variant === '';
  const bIsDefault = b.variant === '';
  if (aIsDefault !== bIsDefault) {
    return aIsDefault ? -1 : 1;
  }

  if (aIsChannel) {
    return a.tag.localeCompare(b.tag);
  }

  if (depth(a) !== depth(b)) {
    return depth(a) - depth(b);
  }

  const firstDiff = a.nums.findIndex((num, i) => i < b.nums.length && num !== b.nums[i]);
  if (firstDiff >= 0) {
    return b.nums[firstDiff] - a.nums[firstDiff];
  }

  return a.nums.length - b.nums.length || a.variant.localeCompare(b.variant);
}

// Sorts tags for the list without a search text: channels, then versions.
// Default images come before flavors, short versions before long ones, new before old.
export function sortTags(tags: string[]): string[] {
  return tags
    .map(parseTag)
    .sort(compareTags)
    .map((parsed) => parsed.tag);
}

const isBoundary = (char: string) => char === '.' || char === '-';

// 0: prefix that ends at a component boundary, 1: other prefix, 2: other substring, 3: no match.
function matchTier(tag: string, query: string): number {
  const pos = tag.indexOf(query);
  if (pos < 0) {
    return 3;
  }
  if (pos > 0) {
    return 2;
  }

  const next = tag.charAt(query.length);

  return next === '' || isBoundary(next) || isBoundary(query.charAt(query.length - 1)) ? 0 : 1;
}

// Moves the best matches of the search text to the front and keeps the order of
// `sortedTags` inside each match tier. Tags without a match stay at the end.
export function rankTags(sortedTags: string[], search: string): string[] {
  const query = search.toLowerCase();
  if (query === '') {
    return sortedTags;
  }

  const tiers: string[][] = [[], [], [], []];
  sortedTags.forEach((tag) => tiers[matchTier(tag.toLowerCase(), query)].push(tag));

  return tiers[0].concat(tiers[1], tiers[2], tiers[3]);
}
