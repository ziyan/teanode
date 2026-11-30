import { useRef } from 'react'

import { useTranslation } from '../i18n/i18n'
import { IconButton } from './iconButton'
import { CloseIcon, SearchIcon } from './icons'

// SearchField is every box that searches or filters a list: a magnifier, the
// box, and a cross that empties it once something is in it.
//
// `regular` is as tall as a toolbar's other controls (the --toolbar-control
// height its row sets); `compact` sits in a menu, a picker or a table's
// column. The input keeps type="search", which the "/" shortcut looks for to
// put the cursor in the page's search box.
//
// With onSubmit it is a form, for a search that runs when Enter is pressed
// (the journal, the mailbox); without, the list follows onChange as the
// person types.
type SearchFieldProps = {
  value: string
  onChange: (value: string) => void
  // The box's name, for a screen reader; also its placeholder unless one is
  // given.
  label: string
  placeholder?: string
  onSubmit?: (value: string) => void
  // What emptying the box does, when that is more than an empty onChange
  // (a search that was submitted is cleared by submitting nothing).
  onClear?: () => void
  size?: 'regular' | 'compact'
  className?: string
  inputRef?: React.Ref<HTMLInputElement>
  // Anything else the input needs: autoFocus, a combobox's role and keys.
  inputProps?: Omit<React.InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange' | 'type' | 'placeholder'>
}

export function SearchField({
  value,
  onChange,
  label,
  placeholder,
  onSubmit,
  onClear,
  size = 'regular',
  className,
  inputRef,
  inputProps,
}: SearchFieldProps) {
  const { t } = useTranslation()
  const box = useRef<HTMLInputElement | null>(null)
  const classes = ['search-field', size === 'compact' ? 'is-compact' : null, className].filter(Boolean).join(' ')
  // Emptying the box puts the cursor back in it: the cross was pressed to
  // type something else, and a list's arrow keys listen on the box.
  const clear = () => {
    box.current?.focus()
    if (onClear) {
      onClear()
      return
    }
    onChange('')
    onSubmit?.('')
  }
  const attach = (element: HTMLInputElement | null) => {
    box.current = element
    if (typeof inputRef === 'function') {
      inputRef(element)
    } else if (inputRef) {
      ;(inputRef as React.MutableRefObject<HTMLInputElement | null>).current = element
    }
  }
  const body = (
    <>
      <SearchIcon />
      <input
        ref={attach}
        type="search"
        aria-label={label}
        placeholder={placeholder ?? label}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        {...inputProps}
      />
      {value !== '' && (
        <IconButton size="compact" label={t('common.clearSearch')} icon={<CloseIcon />} onClick={clear} />
      )}
    </>
  )
  if (onSubmit) {
    return (
      <form
        className={classes}
        role="search"
        onSubmit={(event) => {
          event.preventDefault()
          onSubmit(value.trim())
        }}
      >
        {body}
      </form>
    )
  }
  return <div className={classes}>{body}</div>
}
