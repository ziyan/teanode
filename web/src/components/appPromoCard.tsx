import { useTranslation } from '../i18n/i18n'
import { IconButton } from './iconButton'
import { AndroidIcon, AppleIcon, CloseIcon, RestoreIcon } from './icons'
import { PhoneAppDrawing } from './phoneAppDrawing'
import { useSwipeAcross } from './swipeableLine'

// Where each phone app is installed from. Both are tests for now, joined by a
// public link that anybody may follow; when an app reaches its store, its
// link becomes the store's and isTest goes false, and the button says so.
export const PHONE_APP_LINKS = {
  iphone: { installUrl: 'https://testflight.apple.com/join/a16hc15d', isTest: true },
  android: { installUrl: 'https://appdistribution.firebase.dev/i/f583ed337af5b0d1', isTest: true },
}

// AppPromoCard sits at the top of the dashboard's feed and offers the iPhone
// and Android apps: a green band with the words and the two phones, and under it
// a button to install each. The apps have their own feed, so this card is the
// dashboard's alone and lives in this browser, not on the server. Otherwise it
// is a card like the others: its cross dismisses it, and in Dismissed it has
// Restore, or a swipe across on a phone, instead.
export function AppPromoCard({ onDismiss, onRestore }: { onDismiss?: () => void; onRestore?: () => void }) {
  const { t } = useTranslation()
  const { swipeHandlers, swipeAcrossPx } = useSwipeAcross(onRestore)
  const title = t('appPromo.title')
  return (
    <article
      className={`card feed-card app-promo-card ${onRestore ? 'is-swipeable' : 'has-dismiss'}`}
      aria-labelledby="app-promo-title"
      style={swipeAcrossPx !== 0 ? { transform: `translateX(${swipeAcrossPx}px)` } : undefined}
      {...swipeHandlers}
    >
      {onRestore ? (
        <IconButton
          size="compact"
          className="feed-dismiss"
          label={t('feed.restore')}
          accessibleLabel={`${title}: ${t('feed.restore')}`}
          icon={<RestoreIcon />}
          onClick={onRestore}
        />
      ) : (
        <IconButton
          size="compact"
          className="feed-dismiss"
          label={t('feed.dismiss')}
          accessibleLabel={`${title}: ${t('feed.dismiss')}`}
          icon={<CloseIcon />}
          onClick={onDismiss}
        />
      )}
      <div className="app-promo-band">
        <div className="app-promo-words">
          <h3 id="app-promo-title" className="app-promo-title">
            {title}
          </h3>
          <p className="app-promo-body">{t('appPromo.body')}</p>
        </div>
        <PhoneAppDrawing className="app-promo-phones" />
      </div>
      <div className="app-promo-foot">
        <div className="app-promo-actions">
          <a
            className="button app-promo-install"
            href={PHONE_APP_LINKS.iphone.installUrl}
            target="_blank"
            rel="noopener noreferrer"
          >
            <AppleIcon size={20} />
            {t(PHONE_APP_LINKS.iphone.isTest ? 'appPromo.iphoneTest' : 'appPromo.iphoneStore')}
          </a>
          <a
            className="button app-promo-install"
            href={PHONE_APP_LINKS.android.installUrl}
            target="_blank"
            rel="noopener noreferrer"
          >
            <AndroidIcon size={20} />
            {t(PHONE_APP_LINKS.android.isTest ? 'appPromo.androidTest' : 'appPromo.androidStore')}
          </a>
        </div>
        {PHONE_APP_LINKS.iphone.isTest || PHONE_APP_LINKS.android.isTest ? (
          <p className="app-promo-note">{t('appPromo.testNote')}</p>
        ) : null}
      </div>
    </article>
  )
}

// Dismissing the card is remembered in this browser, and Restore in
// Dismissed forgets it again.
const APP_PROMO_DISMISSED = 'teanode.appPromoDismissed'

export function readAppPromoDismissed(): boolean {
  try {
    return window.localStorage.getItem(APP_PROMO_DISMISSED) === '1'
  } catch {
    return false
  }
}

export function setAppPromoDismissed(isDismissed = true) {
  try {
    if (isDismissed) window.localStorage.setItem(APP_PROMO_DISMISSED, '1')
    else window.localStorage.removeItem(APP_PROMO_DISMISSED)
  } catch {
    // Without storage it stays as it is for as long as the page is open.
  }
}
