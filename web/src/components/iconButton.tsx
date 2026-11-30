import { forwardRef } from 'react'
import { Link } from 'react-router-dom'

import { Tooltip } from './tooltip'

// IconButton is every button that is a picture and no words: a row's
// delete, a card's dismiss, a pager's next, a toolbar's menu.
//
// There are two sizes and no others. `regular` (34px, an 18px glyph) stands
// in a toolbar or a page's head, as tall as the search box beside it.
// `compact` (28px, a 16px glyph) sits inside a row, a card or a field. The
// glyph's size comes from the button, so a caller never passes one: two
// buttons side by side always match.
//
// Its name is the label the tooltip shows and a screen reader says; a
// picture alone tells a sighted person what it does only after they have
// learned it. In a row, the tooltip says what it does ("Delete") and
// accessibleLabel says what to as well ("Groceries: Delete"), since a screen
// reader hears the button without the row around it. Set isTooltipShown to
// false only where the name is already in words beside it.
type IconButtonProps = {
  label: string
  accessibleLabel?: string
  icon: React.ReactNode
  size?: 'regular' | 'compact'
  tone?: 'danger'
  // Pressed, for a button that turns something on and off (a filter, the
  // microphone): drawn as chosen, and said as pressed.
  isPressed?: boolean
  isTooltipShown?: boolean
  // A link, for a button that goes somewhere (the next week, a pager).
  to?: string
  className?: string
} & Omit<React.ButtonHTMLAttributes<HTMLButtonElement>, 'children' | 'aria-label' | 'aria-pressed'>

export const IconButton = forwardRef<HTMLButtonElement, IconButtonProps>(function IconButton(
  {
    label,
    accessibleLabel,
    icon,
    size = 'regular',
    tone,
    isPressed,
    isTooltipShown = true,
    to,
    className,
    type = 'button',
    disabled,
    ...rest
  },
  ref,
) {
  const classes = [
    'icon-button',
    size === 'compact' ? 'is-compact' : null,
    tone === 'danger' ? 'is-danger' : null,
    isPressed ? 'is-pressed' : null,
    className,
  ]
    .filter(Boolean)
    .join(' ')
  // A disabled link is not a link: it is drawn as the button it would be,
  // so it cannot be followed and says why it is grey. A link takes the same
  // handlers and attributes a button would (onClick, aria-*, data-*).
  const control =
    to !== undefined && !disabled ? (
      <Link
        to={to}
        className={classes}
        aria-label={accessibleLabel ?? label}
        {...(rest as React.AnchorHTMLAttributes<HTMLAnchorElement>)}
      >
        {icon}
      </Link>
    ) : (
      <button
        ref={ref}
        type={type}
        className={classes}
        aria-label={accessibleLabel ?? label}
        aria-pressed={isPressed === undefined ? undefined : isPressed}
        disabled={disabled}
        {...rest}
      >
        {icon}
      </button>
    )
  return isTooltipShown ? <Tooltip label={label}>{control}</Tooltip> : control
})
