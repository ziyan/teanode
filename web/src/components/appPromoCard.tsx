import androidFeed140 from '../assets/appPromo/androidFeed140.webp'
import androidFeed280 from '../assets/appPromo/androidFeed280.webp'
import androidFeed420 from '../assets/appPromo/androidFeed420.webp'
import iphoneFeed140 from '../assets/appPromo/iphoneFeed140.webp'
import iphoneFeed280 from '../assets/appPromo/iphoneFeed280.webp'
import iphoneFeed420 from '../assets/appPromo/iphoneFeed420.webp'
import { useTranslation } from '../i18n/i18n'
import { IconButton } from './iconButton'
import { CloseIcon, RestoreIcon } from './icons'
import { useSwipeAcross } from './swipeableLine'

// Where each phone app is installed from. Both are tests for now, joined by a
// public link that anybody may follow; when an app reaches its store, its
// link becomes the store's and isTest goes false, and the button says so.
export const PHONE_APP_LINKS = {
  iphone: { installUrl: 'https://testflight.apple.com/join/a16hc15d', isTest: true },
  android: { installUrl: 'https://appdistribution.firebase.dev/i/f583ed337af5b0d1', isTest: true },
}

// AppPromoCard sits at the top of the dashboard's feed and offers the iPhone
// and Android apps: the two phones as they look, each with its own feed, and
// a link to install each. The apps have their own feed, so this card is the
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
          className="feed-dismiss is-over-media"
          label={t('feed.restore')}
          accessibleLabel={`${title}: ${t('feed.restore')}`}
          icon={<RestoreIcon />}
          onClick={onRestore}
        />
      ) : (
        <IconButton
          size="compact"
          className="feed-dismiss is-over-media"
          label={t('feed.dismiss')}
          accessibleLabel={`${title}: ${t('feed.dismiss')}`}
          icon={<CloseIcon />}
          onClick={onDismiss}
        />
      )}
      <div className="app-promo-words">
        <h3 id="app-promo-title" className="app-promo-title">
          {title}
        </h3>
        <p className="app-promo-body">{t('appPromo.body')}</p>
        <div className="app-promo-actions">
          <a
            className="button app-promo-install"
            href={PHONE_APP_LINKS.iphone.installUrl}
            target="_blank"
            rel="noopener noreferrer"
          >
            {t(PHONE_APP_LINKS.iphone.isTest ? 'appPromo.iphoneTest' : 'appPromo.iphoneStore')}
          </a>
          <a
            className="button app-promo-install"
            href={PHONE_APP_LINKS.android.installUrl}
            target="_blank"
            rel="noopener noreferrer"
          >
            {t(PHONE_APP_LINKS.android.isTest ? 'appPromo.androidTest' : 'appPromo.androidStore')}
          </a>
        </div>
        {PHONE_APP_LINKS.iphone.isTest || PHONE_APP_LINKS.android.isTest ? (
          <p className="app-promo-note">{t('appPromo.testNote')}</p>
        ) : null}
      </div>
      {/* The two phones, drawn around real screens of the apps: an iPhone
          with its island in front, an Android phone with its camera hole
          behind it. */}
      {/* Each screen comes scaled ahead of time to the sizes it is shown at:
          a browser shrinking one picture to a third of its width breaks up
          its small text. */}
      <div className="app-promo-phones" aria-hidden="true">
        <div className="app-promo-phone is-android">
          <img
            src={androidFeed280}
            srcSet={`${androidFeed140} 140w, ${androidFeed280} 280w, ${androidFeed420} 420w`}
            sizes="(max-width: 600px) 98px, 130px"
            alt=""
            loading="lazy"
          />
        </div>
        <div className="app-promo-phone is-iphone">
          <img
            src={iphoneFeed280}
            srcSet={`${iphoneFeed140} 140w, ${iphoneFeed280} 280w, ${iphoneFeed420} 420w`}
            sizes="(max-width: 600px) 106px, 140px"
            alt=""
            loading="lazy"
          />
        </div>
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
