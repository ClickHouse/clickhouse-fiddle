import * as React from 'react';
import { Select } from '@clickhouse/click-ui';

import { rankTags, sortTags } from '../versionRank';

interface VersionSelectProps {
  tags: string[];
  value: string;
  disabled: boolean;
  onSelect: (newValue: string) => void;
}

function VersionSelect({
  tags, value, disabled, onSelect,
}: VersionSelectProps) {
  const [search, setSearch] = React.useState('');

  const sortedTags = React.useMemo(() => sortTags(tags), [tags]);
  const options = React.useMemo(
    () => rankTags(sortedTags, search).map((tag) => ({ label: tag, value: tag })),
    [sortedTags, search],
  );

  // `Select` filters options in the given order and does not expose its search text.
  // React events cross portals, so the events of its search input bubble up to here.
  const handleChange = (event: React.FormEvent<HTMLDivElement>) => {
    if (event.target instanceof HTMLInputElement) {
      setSearch(event.target.value);
    }
  };

  // The clear button empties the search input without a change event.
  const handleClick = (event: React.MouseEvent<HTMLDivElement>) => {
    if (event.target instanceof Element && event.target.closest('button')) {
      setSearch('');
    }
  };

  return (
    <div
      className="app-header-select-version"
      role="presentation"
      onChange={handleChange}
      onClick={handleClick}
    >
      <Select
        value={value}
        options={options}
        onSelect={onSelect}
        onOpenChange={(open) => !open && setSearch('')}
        disabled={disabled}
        showSearch
      />
    </div>
  );
}

export default VersionSelect;
