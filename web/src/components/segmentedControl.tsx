import { Link } from 'react-router-dom'

import { Tooltip } from './tooltip'

// SegmentedControl is a row of joined choices with one of them chosen: the
// views of a list (All, Unread, Dismissed), the size of a period (Day, Week,
// Month, Year), a chart's range.
//
// A choice is a button when choosing it changes what this page shows, and a
// link when it opens another page (`to`); either way the chosen one is drawn
// and said as chosen (aria-pressed for a button, aria-current for a link),
// which a row of hand-written links did not do.
//
// `regular` is as tall as a toolbar's other controls; `compact` is the small
// one that sits in a card or beside a chart.
export type SegmentedOption<Key extends string> = {
  key: Key
  label: React.ReactNode
  to?: string
  // A choice whose meaning is good or bad news, drawn in that color when it
  // is the chosen one (a message's verdict).
  tone?: 'good' | 'bad'
  isDisabled?: boolean
  // Said by a screen reader in place of the label, for a label that is a
  // picture or a count.
  accessibleLabel?: string
  // Said on hover over this choice alone: why it cannot be chosen.
  tooltip?: string
}

type SegmentedControlProps<Key extends string> = {
  // What the choice is about, said by a screen reader.
  label: string
  options: SegmentedOption<Key>[]
  // The chosen option, or null when none of them is (a page that is none of
  // the views it links to).
  selectedKey: Key | null
  onSelect?: (key: Key) => void
  size?: 'regular' | 'compact'
  className?: string
}

export function SegmentedControl<Key extends string>({
  label,
  options,
  selectedKey,
  onSelect,
  size = 'regular',
  className,
}: SegmentedControlProps<Key>) {
  const classes = ['segmented', size === 'compact' ? 'is-compact' : null, className].filter(Boolean).join(' ')
  return (
    <div className={classes} role="group" aria-label={label}>
      {options.map((option) => {
        const isSelected = option.key === selectedKey
        const optionClasses = [isSelected ? 'active' : null, option.tone ?? null].filter(Boolean).join(' ') || undefined
        if (option.to !== undefined && !option.isDisabled) {
          return (
            <Link
              key={option.key}
              to={option.to}
              className={optionClasses}
              aria-current={isSelected ? 'page' : undefined}
              aria-label={option.accessibleLabel}
              onClick={() => onSelect?.(option.key)}
            >
              {option.label}
            </Link>
          )
        }
        const button = (
          <button
            key={option.key}
            type="button"
            className={optionClasses}
            aria-pressed={isSelected}
            aria-label={option.accessibleLabel}
            disabled={option.isDisabled}
            onClick={() => onSelect?.(option.key)}
          >
            {option.label}
          </button>
        )
        return option.tooltip ? (
          <Tooltip key={option.key} label={option.tooltip}>
            {button}
          </Tooltip>
        ) : (
          button
        )
      })}
    </div>
  )
}
