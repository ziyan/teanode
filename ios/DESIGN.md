# How the TeaNode app looks and behaves

The app should feel like it was made by Apple: the system's own controls,
materials, type and motion, with TeaNode's green as the one color of its own.
A person who knows iOS should know how every screen works before touching it.
These rules apply to every screen, and a screen is checked against them before
its pull request is opened.

## The platform

- The app targets iOS 26 and uses its design language, Liquid Glass: the
  translucent material Apple gives navigation bars, tab bars, toolbars, sheets
  and floating controls. It is built with SwiftUI and nothing else: no UIKit
  view unless SwiftUI has no equivalent, and no third-party UI library.
- Prefer the system component to anything drawn by hand. `NavigationStack`,
  `List`, `Form`, `TabView` with `Tab`, `toolbar`, `sheet`, `searchable`,
  `Menu`, `swipeActions`, `contextMenu`, `ShareLink`, `PhotosPicker`,
  `ContentUnavailableView`, `ProgressView`, `Label`. They bring Liquid Glass,
  accessibility, Dynamic Type and right-to-left layout for free, and they keep
  looking current when iOS changes.

## Liquid Glass

- Bars, toolbars and sheets get glass from the system. Do not paint a
  background behind them or set a custom blur.
- Glass is for controls that float over content: the message composer, call
  controls, a floating action. Use `.glassEffect()` on them, group neighbors in
  a `GlassEffectContainer` so they blend and morph together, and give
  interactive ones `.interactive()`.
- Buttons go by where they sit. In a Form or List an action is a plain row
  button (it takes the tint; `role: .destructive` when it deletes), a row that
  opens a screen is a `NavigationLink`, and sharing is a `ShareLink`: never a
  capsule inside a row. A screen's one primary action outside a list is a
  full-width `.borderedProminent` capsule, `.controlSize(.large)`, beside a
  `.bordered` one when there is a second. Toolbar actions are toolbar items.
  `.glass` and `.glassProminent` only on controls floating over content.
  A screen has at most one prominent button.
- A confirmation (`.confirmationDialog`) is attached to the control that asks
  for it: the row button, the swipe action or the toolbar button. On iOS 26 it
  opens as a popover pointing at that view, so one attached to the Form or the
  screen points at the wrong place. When the trigger is an item in a `Menu`,
  attach it to the `Menu`, since the item goes away with the menu.
- Never put glass on content: a message, a card, a list row. Content sits on
  the plain background; glass sits on top of it.
- Let a tab bar get out of the way while reading
  (`.tabBarMinimizeBehavior(.onScrollDown)`), and let a scroll view's content run
  under the bars (no fixed insets that stop at the bar's edge).

## Color

- Use semantic colors only: `.primary`, `.secondary`, `.tertiary` for text;
  `Color(.systemBackground)` and `Color(.secondarySystemBackground)` for
  surfaces; `.red` for destruction. Never a fixed black, white or gray: every
  color must hold in light mode, dark mode and increased contrast.
- The accent is TeaNode green, the `AccentColor` in the asset catalog, from the
  logo (`#729D39`, lighter in dark mode so it keeps its contrast). It marks what
  can be pressed and the person's own messages. Nothing else is green, so
  green always means the same thing.
- State colors carry a symbol or words too. Red alone never says "failed".

## Type

- Text styles only: `.largeTitle`, `.title`, `.headline`, `.body`, `.callout`,
  `.subheadline`, `.footnote`, `.caption`. No fixed point sizes, so Dynamic Type
  works up to the accessibility sizes, and every screen is checked at the
  largest.
- Codes and identifiers are `.monospaced()`; numbers that change in place use
  `.contentTransition(.numericText())`.
- Markdown in an answer renders with the system's `AttributedString`. Headings
  inside an answer are no larger than `.headline`.

## Symbols and images

- SF Symbols for every icon, with `.symbolRenderingMode(.hierarchical)` by
  default. A state change animates its symbol (`.symbolEffect`), such as the
  microphone while listening.
- An icon-only button always has an accessibility label.

## Layout

- Content first, chrome last. A conversation is the messages and the composer;
  everything else is in the toolbar or a menu.
- A conversation reads like talking to a person, as in Messages: both sides
  are bubbles. The agent's sit on the left in `secondarySystemBackground`; the
  person's on the right in the accent at 20 percent, with primary text. While
  the agent works, its bubble shows typing dots. Otherwise green is kept for
  what can be pressed: the send button, links, a chosen answer. The time shows
  between two messages far apart.
- Cards that wait for the person (approve, a question, a coding session
  asking) share one surface: `secondarySystemBackground`, an 18 point corner,
  a hairline edge. A small secondary header says what the card is; answers
  are rows with a radio or a check, not buttons of their own; actions are
  standard capsule buttons of equal width, the prominent one first.
- A feed card is the grouped surface on the grouped page
  (`secondarySystemGroupedBackground` on `systemGroupedBackground`), a 20 point
  corner, a hairline edge and, in light mode, a soft shadow. Its words use the
  card's whole width. Above the headline, a header line names it: a small badge
  (the card's symbol in white on a rounded square of the color of its kind,
  never green), where it is from and, at the right, when. Its choices are equal
  capsules side by side when their labels fit, and its footer is heart and
  Discuss at the left and information at the right.
- A card that only shows something (a file, a picture, a page the agent made)
  has no buttons. A tap on its picture, or on the card when it has nothing
  else to tap, does the main thing (open it); the rest (Save, Share, Copy)
  are in its long-press menu, the main action first, and are also its
  accessibility actions so VoiceOver does not need a long press. Buttons stay
  on a card only when answering is its point: an approval, a question.
- A link in a message is shown short (the host and the path, with the tracking
  taken out), never as the long address, and opens without the tracking. In
  the person's own bubble, on the accent's tint, a link is in the words' own
  color and underlined, since an accent link there is too faint to read. Under
  the bubble of the message that holds one, its first link gets a card on the
  cards' surface: the page's picture, its site, its title in semibold and two
  lines about it. A tap anywhere on it opens the link, Copy link is in its
  long-press menu, and nothing is drawn while it loads or when the page has
  nothing to show.
- A web link opens in the app's own browser, Safari's view coming up from the
  bottom over whatever is on screen, so the person does not leave the app. The
  system keeps what it does better: mailto:, tel:, sms:, teanode://, the app's
  own universal links, Maps, and a configuration profile. A GitHub pull request
  or issue opens in GitHub's app when it is installed, and in the app's own
  browser when it is not. Every link goes
  through the environment's `openURL`, set once at the root; nothing calls
  `UIApplication.shared.open` for a web page itself.
- A message held offers Read aloud, in the voice the person chose for their
  agent, or the phone's own when the server has none. While it reads, a banner
  at the top of the conversation says so and stops it on a tap, and leaving the
  conversation stops it.
- The composer is one rounded box with its buttons inside it. At rest it is a
  pill on one row: add, the words, dictating (a microphone) and sending. When
  the words would wrap, or files wait to go, it becomes a card with the same
  field: the words across the top, adding files at the bottom left, dictating
  and sending at the bottom right. The add menu also holds "Talk" (a call,
  where the screen offers one) and, in a chat, "Voice message". That turns the
  box into a keyboard button, a thin separator and a "Hold to talk" area of
  the same size, and the choice is kept on the device. Holding records, letting
  go sends, and sliding up before letting go cancels. While it records the
  area shows the time, the live level and "Slide up to cancel". A voice message
  in the transcript is a bubble with a play button, its waveform, its time, and
  its words under it in secondary footnote text once the server has made them.
- Earlier messages are read only by pulling the transcript down past its top
  and letting go. A row at the top says what is above: pull down, release,
  loading, a failure with Try again, or the start of the conversation. While
  reading further up, the list does not move for new messages; a "New
  messages" button above the composer scrolls to the end.
- A chat with people has a phone button in its bar that starts an audio call.
  A chat with a call going shows a banner at its top ("Call going, 2 on it")
  with one prominent Join, hidden while this phone is on that call. A call's
  line in the transcript is a card on the cards' surface: how it went ("Call,
  4:12", "Missed call", "Declined call", "Call going"), who was on it, a Join
  button while it goes and a Transcript button once there is one; a missed call
  is red in its symbol and words. The call itself is a CallKit call, so it
  rings and shows on the lock screen like any other, and the call screen is
  shown full screen over the app: the people in tiles (their picture when
  their camera is on, otherwise their avatar), and the controls (mute, camera,
  flip, speaker, transcribe, hang up) as round glass buttons floating over
  them. Hanging up is the one red symbol. When somebody asks to transcribe the
  call, a card on the cards' surface asks the person, Allow first and Not me
  beside it, and the call shows "Transcribing" once it is answered.
- A list row says who, what and when, and only marks what asks for attention
  (high priority, a reply owed, a sender whose checks failed). Routine
  categories and passing checks are not drawn.
- The tools the agent used in a row are one quiet line ("Used calendar,
  mail"), `.caption` and `.secondary`, opening on tap.
- A turn the agent took on its own is one short centered line saying where
  it came from ("A coding session asks you"), never the instructions it was
  started with.
- Respect the safe areas and the keyboard; standard system spacing; tap
  targets at least 44 points.
- Actions are full-size: a row of their own with a symbol, as "Add a
  receipt", or a standard capsule button. Never a footnote-size link or
  several small buttons side by side in a row or a card. Destructive ones
  are red, symbol and words alike: `role: .destructive` reddens only the
  words, so the button carries `.tint(.red)` for its symbol.
- A symbol is the color of its words. Actions are green, or red, and grey
  while they cannot be pressed; a row that opens a page or shows something
  has its symbol in the text color, as the More list's parts do. A list row
  greens its symbol whatever its words are, so in a form or list a button's
  label takes `.actionColor()` and any other label with a symbol
  `.foregroundStyle(.primary)` (`make check-button-colors` checks both).
  Page rows use `.labelStyle(.pageRow)`, which keeps every row's symbol in one
  column and in the text color, and `make check-row-symbols` checks it.
- Show content, do not fold it. Lines of a receipt, a quoted message, a
  summary: show them whole, in body text, one row each. A long list moves to
  a screen of its own behind a row, as iOS Settings does; it does not open in
  place with a disclosure arrow.
- Screens are pushed on the tab's own stack, so the swipe back from the left
  edge works everywhere. A part opened from More is shown over More's list
  rather than pushed, and `MoreSwipeBack` gives its first screen the same
  swipe from the left edge. A row's swipe actions are for the obvious things;
  whatever they do not hold goes in the long-press menu.

- A newer app is offered at the top of Chats, on the cards' surface: what can
  be installed, the button that opens where it comes from (TestFlight or the
  App Store, whichever this copy came from) and Not now, which is kept for that
  update and no other. Settings goes on offering it under Version, after Not
  now too, so the person can always get to it.

## Navigation

- The app is a `TabView` (`.tabViewStyle(.sidebarAdaptable)`) of icons only:
  three parts the person chooses (Feed, Chats and Mail at first; More's
  Edit button changes them, kept on the device), More and Search
  (`Tab(role: .search)`), five in all: a sixth makes iOS add a More of its
  own over ours. On the iPad the sidebar is arranged with the system's own
  customization (`TabViewCustomization`). A tab's name is its accessibility label, so no
  title shows under an icon. The bar shrinks to a pill while a list scrolls
  (`.tabBarMinimizeBehavior(.onScrollDown)`).
- A tab with something waiting has a badge: unread cards on Feed, unread chats on Chats, coding
  sessions that ask on More (where Coding is).
- Each part keeps its own navigation inside it, never in a side menu.
  Chats opens on the list of conversations, and a conversation is pushed on it.
  Mail opens on its Mailboxes list, which pushes a folder. Finance, Location and
  Photos choose their list in the menu under the screen's title
  (`titleMenu`), the way Files names its place. Such a screen keeps the small
  title in the bar: iOS draws the menu's chevron only there, and a large title
  shows the small one only after scrolling, so a page with nothing to scroll
  would have no way to its other pages (`make check-title-menus`).
- More is a grouped list: Every day (Calendar, Contacts, Location, Health, Passwords, Shopping), Work (Coding,
  Knowledge, Recordings), Plans (Goals, which also holds the ideas), Money (Finance), then Settings. A part
  the server does not offer is left out. A part opened from it shows a button at
  the top left that goes back to the list (`MoreBackButton`).
- A screen with a bar of its own at the bottom, such as a conversation with its
  composer, a mail with its actions, or a list in Select mode, hides the tab
  bar (`.toolbarVisibility(.hidden, for: .tabBar)`) while it is on screen. On
  iOS 26 the tab bar shrinks to a button at each end of the bottom edge, right
  where such a bar is drawn, and covers it (`make check-tab-bars`).
- Search finds the person's words across chats, mail, contacts, photos, memory,
  documents, recordings, places and finance at once, a few results from each,
  grouped by part. A row opens the item in its part; Show all opens the part
  with the words in its own search. Photos are a grid of pictures with no file
  name or time under them, and the main conversation is named "Main chat" in the
  person's language, as the list of chats names it.

### One press, one thing

- A press anywhere on a row of a `List` or a `Form` fires every
  `NavigationLink` in the row, and every `Button` without a button style. A card with a link for each of its parts opens them all,
  one screen on top of the other.
- A card with several things to open is a `Section` with a row for each, the
  lines between them hidden where it should look like one
  (`CodingProjectCard`).
- A button that shares its row with a link is `.borderless`, `.bordered` or the
  like: a `.plain` one takes the link's presses too.
- `make check-row-taps` (part of `make lint-ci`) follows every row from its
  list into the views it is made of and fails on a row that fires two.

### Sheets and covers belong to the screen

- A `.sheet`, `.fullScreenCover` or `.popover` is attached to the `List`, the
  `Form` or the screen's root, never to a `Section`, a row, a `ForEach`'s
  content, a lazy stack's content, or what a `Menu`, `contextMenu` or
  `swipeActions` builds. A list builds its sections and rows again when its
  data changes, a swipe closes or a row scrolls away, and a sheet attached to
  one opens and closes at once, or closes while the person is in it.
- The row only says which item it is about: it sets an item on its screen
  (`@State var renaming: Account?`), and the screen presents with
  `sheet(item:)` or `confirmationDialog(presenting:)`.
- A card shown in a lazy list of its own, such as a conversation's messages,
  owns no sheet either: it hands the tap to the screen
  (`MessagePresentations` in a conversation).
- `make check-presentations` (part of `make lint-ci`) fails on the cases it
  can see within one file. A presentation with a reason to sit where it is
  says so on the line before: `// check-presentations: allow, <why>`.

## The iPad

The same app runs on the iPad, and a screen is designed once for both. What
differs is decided by the window's horizontal size class (`.regular` or
`.compact`), so Slide Over and a narrow Split View get the iPhone's layout.
Only the tabs also ask whether the device is an iPad, as below.

- At regular width on the iPad the tabs are the system's sidebar
  (`.sidebarAdaptable`), with the names shown. The larger iPhones are of
  regular width when turned sideways too, but their tab bar still holds five,
  so the tabs are the iPhone's there. On the iPad, the parts that are under
  More on the phone are tabs in the sidebar's groups (`TabSection`): Every
  day, Work, Plans and Money. There is
  no More tab there, so no screen shows `MoreBackButton`.
- A screen is laid out for whatever width it is given, from about 400 to 1000
  points. Lists, forms and grids adapt by themselves. Text that is read in
  lines, such as a conversation or a mail, is kept to 720 points and
  centered with `readableWidth()`; a list that is read, such as a journal
  day or a knowledge page, keeps its rows to that width with
  `readableListWidth()`, and a full-width button floating over a list is
  kept to it too. A screen with a wide canvas, such as a map or the photos,
  fills the width.
- Anything that the system shows as a popover on the iPad (a share sheet, a
  confirmation) needs an anchor: attach a confirmation to its control, and give
  a share sheet presented from code a source view and rectangle.
- The iPad turns every way: what decides is the width of the window, not the
  way the iPad is held. CI photographs it upright, then on its side
  (`ipad-sideways-*`): an app cannot turn itself, so one UI test
  (`TeaNodeTurn`) turns the simulator, and it stays turned.
- Held upright, the window is too narrow for the sidebar beside the page, and
  the system lays it over the page and dims it. So it starts hidden there,
  shown with the button at the top, as in Apple's own apps; on its side it
  starts beside the page. After that it stays where the person puts it.
- A string about the device in the person's hand ("Set up on this iPhone")
  gets an iPad wording in the String Catalog, varied by device, in every
  language. Face ID is named by the device's own biometry
  (`PasswordsKeychainKeyStore.biometryName`), since many iPads have Touch ID.
- The sidebar's names are drawn by the system, which wraps them at the
  largest text sizes; the app has no say in the sidebar's width or lines.

## Motion and feel

- System animations (`.animation(.default)`, `.spring`), and none at all when
  Reduce Motion is on (`@Environment(\.accessibilityReduceMotion)`).
- Haptics through `.sensoryFeedback`: success when something is sent or
  approved, warning when something is refused. Never decoration.
- Pull to refresh where a list can change, swipe actions for the obvious things
  (reply, copy, delete), and long press for a context menu.

## Words

- Short, plain, in sentence case, saying what happens rather than what the code
  does: "Connect to mail.example.com as robin?", not "Authenticate session".
- Every string is localized (English, Simplified Chinese, Japanese, like the
  dashboard), through a String Catalog.
- Errors say what to do next. No error codes on screen.

## Checking a screen

Before a pull request with a new or changed screen:

1. It builds in CI, and CI's simulator screenshots of it are looked at in
   light mode, dark mode and at the largest text size.
2. VoiceOver reads it in a sensible order, and every control says what it does.
3. Nothing on it breaks the rules above. Where a rule had to bend, the pull
   request says why.
