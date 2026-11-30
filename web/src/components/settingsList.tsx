import { Children, Fragment, isValidElement } from 'react'
import { Avatar } from './avatar'
import { CopyIconButton } from './common'
import { Tooltip } from './tooltip'
import { useToast } from './toast'
import { useTranslation } from '../i18n/i18n'

// The shape every list of account things takes: a heading with the one action
// that adds to it, then a row per thing — what it is, what is true of it, and
// what can be done to it.
//
// Rows rather than a table. A token and a session each carry a name, two or
// three dates, an address and two actions, and a table wide enough for all of
// that is a table nobody can read on a laptop, let alone a phone. A row can
// wrap; a column cannot.

export function SettingsSection({
  id,
  title,
  description,
  action,
  card,
  children,
}: {
  // An anchor, for a page that scrolls to the section from elsewhere.
  id?: string
  title?: string
  description?: React.ReactNode
  action?: React.ReactNode
  // Draw the section as a panel. Pages that show one list on a page let it
  // sit on the page itself; a page of several lists, or a tab beside other
  // tabs that are panels, asks for the border so the lists do not run
  // together.
  card?: boolean
  children?: React.ReactNode
}) {
  return (
    <section id={id} className={card ? 'settings-section card' : 'settings-section'}>
      {(title || description || action) && (
        <div className="settings-section-head">
          <div>
            {title && <h3>{title}</h3>}
            {description && <p className="muted">{description}</p>}
          </div>
          {action}
        </div>
      )}
      {children}
    </section>
  )
}

// How many icon buttons (className "icon-action") a row's actions are, or -1
// when there is anything else among them: a word button, a menu, a component
// this cannot see into. Wrappers that only group (a fragment, a row-actions
// div, a tooltip) are looked through.
function iconActionCount(node: React.ReactNode): number {
  let count = 0
  for (const child of Children.toArray(node)) {
    if (!isValidElement<{ className?: string; children?: React.ReactNode }>(child)) {
      if (typeof child === 'string' && child.trim() === '') continue
      return -1
    }
    const classNames = (child.props.className ?? '').split(/\s+/)
    // A copy button is an icon button inside a tooltip of its own.
    if ((child.type === 'button' && classNames.includes('icon-action')) || child.type === CopyIconButton) {
      count += 1
    } else if (
      child.type === Fragment ||
      child.type === Tooltip ||
      (child.type === 'div' && classNames.includes('row-actions'))
    ) {
      const inner = iconActionCount(child.props.children)
      if (inner < 0) return -1
      count += inner
    } else {
      return -1
    }
  }
  return count
}

export function SettingsRow({
  title,
  subtitle,
  badge,
  actions,
  avatar,
  avatarUrl,
  avatarColorIndex,
  mark,
}: {
  title: React.ReactNode
  subtitle?: React.ReactNode
  badge?: React.ReactNode
  actions?: React.ReactNode
  // A name to draw a monogram from, for a row that is about a person. The
  // face of a list of people, so a row is found by its shape before it is
  // read.
  avatar?: string
  // Their picture and color, for a row about a person the server knows. Without
  // them the monogram takes a color from the name.
  avatarUrl?: string | null
  avatarColorIndex?: number | null
  // A mark in the place of the avatar, for a row about something that is not
  // one person (a circle), so its text starts where the rows about people do.
  mark?: React.ReactNode
}) {
  // Up to three icons stay beside the title on a phone; the stylesheet keys on
  // this class. More than that, or anything that is not an icon, drops below.
  const iconActions = actions ? iconActionCount(actions) : 0
  return (
    <div className={iconActions >= 1 && iconActions <= 3 ? 'settings-row has-icon-actions' : 'settings-row'}>
      {avatar ? <Avatar name={avatar} avatarUrl={avatarUrl} colorIndex={avatarColorIndex} size={28} /> : null}
      {!avatar && mark ? <span className="settings-row-mark">{mark}</span> : null}
      <div className="settings-row-body">
        <div className="settings-row-title">
          <strong>{title}</strong>
          {badge}
        </div>
        {subtitle && <div className="muted settings-row-subtitle">{subtitle}</div>}
      </div>
      {actions && <div className="settings-row-actions">{actions}</div>}
    </div>
  )
}

// Said rather than shown as an error: having none of something is ordinary.
// SettingsEmpty is what a list says when it has nothing in it. The boxed
// one stands where a panel's rows would be; isCompact is the one line said
// inside a smaller thing (a menu, a card's section, a picker).
export function SettingsEmpty({ children, isCompact }: { children: React.ReactNode; isCompact?: boolean }) {
  return <p className={isCompact ? 'settings-empty is-compact muted' : 'settings-empty muted'}>{children}</p>
}

// The secret behind a token, shown once. A dialog rather than a banner among
// the rows: what is in it cannot be shown again, so it should be the only
// thing on the screen until it has been dealt with. It does not close on the
// backdrop or on Escape for the same reason — every other dialog here can be
// dismissed by accident without cost, and this one cannot be reopened.
export function SecretDialog({
  title,
  intro,
  secret,
  extra,
  onDone,
}: {
  title: string
  intro: React.ReactNode
  secret: string
  extra?: React.ReactNode
  onDone: () => void
}) {
  const { t } = useTranslation()

  return (
    <div className="dialog-scrim">
      <div className="dialog dialog-wide" role="alertdialog" aria-modal="true" aria-label={title}>
        <h3>{title}</h3>
        <p className="muted">{intro}</p>
        {/* Copy sits in the box with the thing it copies, at the right
            end of it, rather than in the row of actions underneath where it
            read as a peer of Done. */}
        <div className="secret-box">
          <pre className="secret">{secret}</pre>
          <CopyIconButton value={secret} />
        </div>
        {extra}
        <div className="dialog-actions">
          <button className="primary" type="button" onClick={onDone}>
            {t('common.done')}
          </button>
        </div>
      </div>
    </div>
  )
}

// Copy, when the browser will. The clipboard API is absent on an insecure
// origin, which a deployment behind plain HTTP is; the value is on the screen
// either way, so this says it could not copy rather than failing silently.
//
// The answer is a toast, not new words inside the button: a button that
// rewrites itself changes size under the pointer, and a failure said in the
// card is one a person can miss. The label is for a page with several copy
// buttons, whose accessible names would otherwise all be "Copy".
export function CopyButton({ value, label }: { value: string; label?: string }) {
  const { t } = useTranslation()
  const toast = useToast()

  return (
    <button
      type="button"
      aria-label={label}
      onClick={() => {
        if (!navigator.clipboard) {
          toast.failed(t('common.copyFailed'))
          return
        }
        void navigator.clipboard.writeText(value).then(
          () => toast.done(t('common.copied')),
          () => toast.failed(t('common.copyFailed')),
        )
      }}
    >
      {t('common.copy')}
    </button>
  )
}
