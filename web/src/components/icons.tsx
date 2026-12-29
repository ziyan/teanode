// Inline SVG, no icon package. The dashboard needs a couple of dozen glyphs; a
// library would be a dependency, a build step and a megabyte to draw them.
//
// All of them are 24×24 outline icons on the same 2px stroke, so they sit
// together without one looking heavier than the rest, and they take their
// color from the text around them.

type IconProps = { size?: number; className?: string }

function Icon({ size = 18, className, children }: IconProps & { children: React.ReactNode }) {
  return (
    <svg
      className={className}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      {children}
    </svg>
  )
}

export function MailIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2" y="4" width="20" height="16" rx="2" />
      <path d="m2 7 10 6 10-6" />
    </Icon>
  )
}

// The folders of a mailbox, one drawing per kind, so that the rail reads at a
// glance when it is collapsed to icons.
export function InboxIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M22 12h-6l-2 3h-4l-2-3H2" />
      <path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z" />
    </Icon>
  )
}

export function PencilIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 20h9" />
      <path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z" />
    </Icon>
  )
}

// A closed padlock: something only its owner may read.
export function LockIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="4" y="11" width="16" height="10" rx="2" />
      <path d="M8 11V7a4 4 0 0 1 8 0v4" />
    </Icon>
  )
}

// Drafts are what is still being written: the pencil.
export function DraftsIcon(props: IconProps) {
  return <PencilIcon {...props} />
}

export function MoveIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z" />
      <path d="M9 13h6" />
      <path d="m12.5 10.5 2.5 2.5-2.5 2.5" />
    </Icon>
  )
}

// Hand off: work goes from one to the other.
export function HandOffIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M8 3 4 7l4 4" />
      <path d="M4 7h16" />
      <path d="m16 21 4-4-4-4" />
      <path d="M20 17H4" />
    </Icon>
  )
}

export function SentIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m22 2-7 20-4-9-9-4Z" />
      <path d="M22 2 11 13" />
    </Icon>
  )
}

export function ArchiveIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2" y="3" width="20" height="5" rx="1" />
      <path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8" />
      <path d="M10 12h4" />
    </Icon>
  )
}

export function JunkIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="m5.6 5.6 12.8 12.8" />
    </Icon>
  )
}

export function FolderIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z" />
    </Icon>
  )
}

export function CloseIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M18 6 6 18M6 6l12 12" />
    </Icon>
  )
}

// Who may do what: two people, one behind the other.
export function PeopleIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" />
      <circle cx="9" cy="7" r="4" />
      <path d="M22 21v-2a4 4 0 0 0-3-3.87" />
      <path d="M16 3.13a4 4 0 0 1 0 7.75" />
    </Icon>
  )
}

// Something given out: three points joined, as the platforms' share menus draw it.
export function ShareIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="18" cy="5" r="3" />
      <circle cx="6" cy="12" r="3" />
      <circle cx="18" cy="19" r="3" />
      <path d="m8.59 13.51 6.83 3.98" />
      <path d="m15.41 6.51-6.82 3.98" />
    </Icon>
  )
}

export function ArrowUpIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 19V5" />
      <path d="m5 12 7-7 7 7" />
    </Icon>
  )
}

export function ArrowDownIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 5v14" />
      <path d="m19 12-7 7-7-7" />
    </Icon>
  )
}

// A person with a plus: keeping somebody who has only written to you.
export function AddPersonIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" />
      <circle cx="9" cy="7" r="4" />
      <path d="M19 8v6" />
      <path d="M22 11h-6" />
    </Icon>
  )
}

// The same person, already kept: a tick rather than a plus.
export function KeptPersonIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" />
      <circle cx="9" cy="7" r="4" />
      <path d="M16 11l2 2 4-4" />
    </Icon>
  )
}

// A folded map: what a day's path is drawn on.
export function MapIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 6l6-3 6 3 6-3v15l-6 3-6-3-6 3Z" />
      <path d="M9 3v15" />
      <path d="M15 6v15" />
    </Icon>
  )
}

export function PinIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 17v5" />
      <path d="M9 3h6l-1 7 3 3H7l3-3-1-7Z" />
    </Icon>
  )
}

// A switch, drawn on and drawn off: the two states of a rule that is running
// or is not. Two pictures rather than one dimmed one, because a single icon
// at half strength is a state nobody reads correctly the first time.
export function ToggleOnIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2" y="7" width="20" height="10" rx="5" />
      <circle cx="17" cy="12" r="2.5" fill="currentColor" />
    </Icon>
  )
}

export function ToggleOffIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2" y="7" width="20" height="10" rx="5" />
      <circle cx="7" cy="12" r="2.5" />
    </Icon>
  )
}

export function PinOffIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 17v5" />
      <path d="M9 3h6l-1 7 3 3H7l3-3-1-7Z" />
      <path d="m3 3 18 18" />
    </Icon>
  )
}

export function StarIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m12 2 3.09 6.26L22 9.27l-5 4.87 1.18 6.88L12 17.77l-6.18 3.25L7 14.14 2 9.27l6.91-1.01L12 2Z" />
    </Icon>
  )
}

// TargetIcon marks what a conversation is being aimed at: the goal the
// agent keeps working toward until it is met or the person clears it.
export function TargetIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="9" />
      <circle cx="12" cy="12" r="5" />
      <circle cx="12" cy="12" r="1" />
    </Icon>
  )
}

// PriorityIcon marks the view of what the agent said matters today.
export function PriorityIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 8v5" />
      <path d="M12 16h.01" />
    </Icon>
  )
}

// ChatIcon marks the chats: a speech bubble, as the iPhone's side menu has.
export function ChatIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M21 11.5a8.4 8.4 0 0 1-9 8.4 8.6 8.6 0 0 1-3.7-.8L3 20.5l1.6-4.8a8.4 8.4 0 0 1-.6-4.2A8.5 8.5 0 0 1 12.5 3 8.4 8.4 0 0 1 21 11.5z" />
    </Icon>
  )
}

// SparkIcon marks the agent: what acts on the person's behalf.
export function SparkIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 2l1.8 6.2L20 10l-6.2 1.8L12 18l-1.8-6.2L4 10l6.2-1.8L12 2zM5 17l.9 2.1L8 20l-2.1.9L5 23l-.9-2.1L2 20l2.1-.9L5 17z" />
    </Icon>
  )
}
export function QueueIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7v5l3 2" />
    </Icon>
  )
}

export function DomainsIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M3 12h18M12 3a15 15 0 0 1 0 18a15 15 0 0 1 0-18" />
    </Icon>
  )
}

export function SetupIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M9 11l2 2 4-4" />
      <rect x="3" y="4" width="18" height="16" rx="2" />
    </Icon>
  )
}

export function MenuIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 6h18M3 12h18M3 18h18" />
    </Icon>
  )
}

export function GlobeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M3 12h18M12 3a15 15 0 0 1 0 18a15 15 0 0 1 0-18" />
    </Icon>
  )
}

export function SunIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M19.1 4.9l-1.4 1.4M6.3 17.7l-1.4 1.4" />
    </Icon>
  )
}

export function MoonIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
    </Icon>
  )
}

export function AutoThemeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2" y="4" width="20" height="14" rx="2" />
      <path d="M8 21h8" />
    </Icon>
  )
}

export function KeyIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="8" cy="15" r="4" />
      <path d="m10.8 12.2 8.2-8.2M17 6l2 2M14 9l2 2" />
    </Icon>
  )
}

export function GridIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="3" y="3" width="7" height="7" rx="1" />
      <rect x="14" y="3" width="7" height="7" rx="1" />
      <rect x="3" y="14" width="7" height="7" rx="1" />
      <rect x="14" y="14" width="7" height="7" rx="1" />
    </Icon>
  )
}

// WalletIcon is money a person has: the Finance page.
export function WalletIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M19 7V4a1 1 0 0 0-1-1H5a2 2 0 0 0 0 4h15a1 1 0 0 1 1 1v4h-3a2 2 0 0 0 0 4h3a1 1 0 0 0 1-1v-2a1 1 0 0 0-1-1" />
      <path d="M3 5v14a2 2 0 0 0 2 2h15a1 1 0 0 0 1-1v-4" />
    </Icon>
  )
}

export function WarningIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z" />
      <path d="M12 9v4M12 17h.01" />
    </Icon>
  )
}

export function ShieldIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 3 4 6v6c0 4.4 3.4 7.8 8 9 4.6-1.2 8-4.6 8-9V6l-8-3z" />
    </Icon>
  )
}

// A chevron pointing down: what opens a thing in place, and turns to point up
// when it is open.
export function ChevronDownIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m6 9 6 6 6-6" />
    </Icon>
  )
}

// The other half of a disclosure: pointing at where the thing that is open
// goes back to.
export function ChevronUpIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m6 15 6-6 6 6" />
    </Icon>
  )
}

export function ChevronRightIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m9 18 6-6-6-6" />
    </Icon>
  )
}

// The same arrow the other way, for a control that puts something back rather
// than opening it: narrowing the rail moves it to the left, and the arrow
// should say which way the thing goes.
export function ChevronLeftIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m15 18-6-6 6-6" />
    </Icon>
  )
}

// A pair of chevrons for an unsorted column, one for the direction in force.
export function SortIcon({ direction, ...props }: IconProps & { direction?: 'ascending' | 'descending' }) {
  if (direction === 'ascending') {
    return (
      <Icon {...props}>
        <path d="m6 15 6-6 6 6" />
      </Icon>
    )
  }
  if (direction === 'descending') {
    return (
      <Icon {...props}>
        <path d="m6 9 6 6 6-6" />
      </Icon>
    )
  }
  return (
    <Icon {...props}>
      <path d="m7 9 5-5 5 5M7 15l5 5 5-5" />
    </Icon>
  )
}

export function CalendarIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="3" y="5" width="18" height="16" rx="2" />
      <path d="M3 10h18M8 3v4M16 3v4" />
    </Icon>
  )
}

export function UserIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="8" r="4" />
      <path d="M4 21a8 8 0 0 1 16 0" />
    </Icon>
  )
}

export function SettingsIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="3" />
      <path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1A1.7 1.7 0 0 0 8.9 19a1.7 1.7 0 0 0-1.9.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1A1.7 1.7 0 0 0 4.6 8.4a1.7 1.7 0 0 0-.3-1.9l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.9.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.9-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.9V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z" />
    </Icon>
  )
}

export function PlusIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 5v14M5 12h14" />
    </Icon>
  )
}

export function CopyIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="9" y="9" width="12" height="12" rx="2" />
      <path d="M5 15H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v1" />
    </Icon>
  )
}

export function MoreIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="5" cy="12" r="1" />
      <circle cx="12" cy="12" r="1" />
      <circle cx="19" cy="12" r="1" />
    </Icon>
  )
}

export function PlayIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M7 4.5v15a1 1 0 0 0 1.5.86l12.5-7.5a1 1 0 0 0 0-1.72L8.5 3.64A1 1 0 0 0 7 4.5z" />
    </Icon>
  )
}

export function CheckIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M20 6L9 17l-5-5" />
    </Icon>
  )
}

export function TrashIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 6h18M8 6V4a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1v2M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
    </Icon>
  )
}

export function LogoutIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9" />
    </Icon>
  )
}

// A circular arrow: the restart, and the page about the running process.
// Two arrows chasing each other: reload the page, rather than restart the
// server, which is what RestartIcon means two rows down.
export function RefreshIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M21 12a9 9 0 0 1-9 9 9 9 0 0 1-7.5-4" />
      <path d="M3 12a9 9 0 0 1 9-9 9 9 0 0 1 7.5 4" />
      <path d="M17 7h4V3" />
      <path d="M7 17H3v4" />
    </Icon>
  )
}

// A rack: two units stacked, each with its indicator light. Nothing about the
// machine itself is drawn — a box with a light on it is what a server looks
// like to anybody who has seen one, and drawing the ports would be detail at
// a size where detail is noise.
//
// It replaces a circular arrow, which is the sign for restarting a thing, not
// for the thing: the page it names says what this server is and which version
// it runs, and restarting is one button on it.
export function ServerIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="3" y="4" width="18" height="7" rx="2" />
      <rect x="3" y="13" width="18" height="7" rx="2" />
      <path d="M7 7.5h.01M7 16.5h.01" />
    </Icon>
  )
}

export function RestartIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 12a9 9 0 1 0 3-6.7" />
      <path d="M3 4v5h5" />
    </Icon>
  )
}

// Stacked boxes with a link between them: the optional services this server
// talks to over the network.
export function ServiceIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="3" y="4" width="18" height="6" rx="1" />
      <rect x="3" y="14" width="18" height="6" rx="1" />
      <path d="M7 7h.01M7 17h.01" />
    </Icon>
  )
}

export function FilterIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 5h18l-7 8v6l-4 2v-8z" />
    </Icon>
  )
}

// A desktop computer: the person's own machine, which is not a server and
// should not wear the server's stacked boxes.
export function ComputerIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2.5" y="4" width="19" height="12" rx="2" />
      <path d="M9 20h6M12 16v4" />
    </Icon>
  )
}

// A filled square: stop, as on every player, and not a cross, which here
// means close or remove.
export function StopIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="6" y="6" width="12" height="12" rx="2" fill="currentColor" stroke="none" />
    </Icon>
  )
}

// Two bars: pause, as on every player.
export function PauseIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="6" y="5" width="4" height="14" rx="1" fill="currentColor" stroke="none" />
      <rect x="14" y="5" width="4" height="14" rx="1" fill="currentColor" stroke="none" />
    </Icon>
  )
}

export function TerminalIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 17l6-5-6-5" />
      {/* The cursor apart, so a running mark can make it blink. */}
      <path className="terminal-icon-cursor" d="M12 19h8" />
    </Icon>
  )
}

export function ComposeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 20h9" />
      <path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z" />
    </Icon>
  )
}

export function TemplateIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z" />
      <path d="M14 3v6h6" />
      <path d="M8 13h8M8 17h5" />
    </Icon>
  )
}

export function MicrophoneIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="9" y="3" width="6" height="11" rx="3" />
      <path d="M5 11a7 7 0 0 0 14 0" />
      <path d="M12 18v3" />
    </Icon>
  )
}

// WaveformIcon is a row of bars of different heights: a voice message, which
// the composer's voice mode records. Not the microphone, which dictates.
export function WaveformIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 10v4M8 6v12M12 3v18M16 7v10M20 10v4" />
    </Icon>
  )
}

// RecordIcon is a record button, a ring with a dot: the recordings of
// meetings. Not the microphone, which means talking to the agent on a call,
// nor a waveform, which the iPhone app uses for the same.
export function RecordIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="9" />
      <circle cx="12" cy="12" r="4" fill="currentColor" />
    </Icon>
  )
}

// MicrophoneOffIcon is the microphone struck through: the agent does not
// hear the person.
export function MicrophoneOffIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="9" y="3" width="6" height="11" rx="3" />
      <path d="M5 11a7 7 0 0 0 14 0" />
      <path d="M12 18v3" />
      <path d="m3 3 18 18" />
    </Icon>
  )
}

// PhoneIcon is a handset: a call to the agent.
export function PhoneIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M22 16.9v3a2 2 0 0 1-2.2 2 19.8 19.8 0 0 1-8.6-3.1 19.5 19.5 0 0 1-6-6A19.8 19.8 0 0 1 2.1 4.2 2 2 0 0 1 4.1 2h3a2 2 0 0 1 2 1.7c.1 1 .4 1.9.7 2.8a2 2 0 0 1-.5 2.1L8 9.9a16 16 0 0 0 6 6l1.3-1.3a2 2 0 0 1 2.1-.4c.9.3 1.8.6 2.8.7a2 2 0 0 1 1.7 2z" />
    </Icon>
  )
}

// SmartphoneIcon is a phone held upright: the phones the TeaNode app runs on.
export function SmartphoneIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="6" y="2" width="12" height="20" rx="2.5" />
      <path d="M11 18h2" />
    </Icon>
  )
}

// PhoneHangUpIcon is a handset laid down: ending the call.
export function PhoneHangUpIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M2.4 13.6 4.6 15.8a1.6 1.6 0 0 0 2 .2l2-1.3a1.6 1.6 0 0 0 .7-1.4v-1.9a14.5 14.5 0 0 1 5.4 0v1.9a1.6 1.6 0 0 0 .7 1.4l2 1.3a1.6 1.6 0 0 0 2-.2l2.2-2.2a1.6 1.6 0 0 0 0-2.3 13.8 13.8 0 0 0-19.2 0 1.6 1.6 0 0 0 0 2.3z" />
    </Icon>
  )
}

// SpeakerIcon is a loudspeaker sounding.
export function SpeakerIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M11 5 6 9H2v6h4l5 4V5z" />
      <path d="M15.5 8.5a5 5 0 0 1 0 7" />
      <path d="M19 5a10 10 0 0 1 0 14" />
    </Icon>
  )
}

// VideoIcon is a video camera: a call with the camera on.
export function VideoIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2" y="6" width="14" height="12" rx="2" />
      <path d="m16 10 6-3.5v11L16 14" />
    </Icon>
  )
}

// VideoOffIcon is the video camera struck through: the camera is off.
export function VideoOffIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M16 10.5V8a2 2 0 0 0-2-2H8.5" />
      <path d="M2 8v8a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2v-2" />
      <path d="m16 10 6-3.5v11L16 14" />
      <path d="m3 3 18 18" />
    </Icon>
  )
}

// CameraSwitchIcon is two arrows chasing each other round a camera: use the
// other camera of the device.
export function CameraSwitchIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M20 8V5h-3" />
      <path d="M20 5a9 9 0 0 0-14.5 2" />
      <path d="M4 16v3h3" />
      <path d="M4 19a9 9 0 0 0 14.5-2" />
      <circle cx="12" cy="12" r="2.5" />
    </Icon>
  )
}

// MinimizeIcon is two corners folding in: shrink the call to a small window.
export function MinimizeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 14h6v6" />
      <path d="M20 10h-6V4" />
      <path d="m14 10 7-7" />
      <path d="m3 21 7-7" />
    </Icon>
  )
}

// ExpandIcon is two corners opening out: bring the small call window back to
// the whole call.
export function ExpandIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M15 3h6v6" />
      <path d="M9 21H3v-6" />
      <path d="m21 3-7 7" />
      <path d="m3 21 7-7" />
    </Icon>
  )
}

export function PaperclipIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m21 12-8.5 8.5a5 5 0 0 1-7-7L14 5a3.3 3.3 0 0 1 4.7 4.7L10 18.5a1.7 1.7 0 0 1-2.4-2.4L16 7.6" />
    </Icon>
  )
}

// The rich text toolbar. Bold, italic and underline are their letters, which
// is what every editor uses; the rest are drawn.
export function SearchIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="11" cy="11" r="7" />
      <path d="m20 20-3.5-3.5" />
    </Icon>
  )
}

export function ListIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M9 6h11M9 12h11M9 18h11" />
      <circle cx="4.5" cy="6" r="1" fill="currentColor" />
      <circle cx="4.5" cy="12" r="1" fill="currentColor" />
      <circle cx="4.5" cy="18" r="1" fill="currentColor" />
    </Icon>
  )
}

export function NumberedListIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10 6h10M10 12h10M10 18h10" />
      <path d="M4 5h1.5v4M3.5 9H6M3.5 14.5a1.3 1.3 0 1 1 2.3.8L3.5 18h3" />
    </Icon>
  )
}

export function QuoteIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M8 6H5a2 2 0 0 0-2 2v3a2 2 0 0 0 2 2h2a2 2 0 0 1 2 2c0 1.5-1 2.5-3 3" />
      <path d="M19 6h-3a2 2 0 0 0-2 2v3a2 2 0 0 0 2 2h2a2 2 0 0 1 2 2c0 1.5-1 2.5-3 3" />
    </Icon>
  )
}

// ExternalIcon marks a link that opens in a tab of its own.
export function ExternalIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M14 4h6v6" />
      <path d="M20 4 10 14" />
      <path d="M18 13v5a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h5" />
    </Icon>
  )
}

export function LinkIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1.5 1.5" />
      <path d="M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1.5-1.5" />
    </Icon>
  )
}

// Merge: two strands that become one, the way every version control
// program has drawn it, so that "this page joins that one" is read off
// the glyph rather than learned.
export function MergeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M7 3v6a6 6 0 0 0 6 6h4" />
      <path d="M7 21v-6" />
      <path d="m14 12 3 3-3 3" />
    </Icon>
  )
}

export function EraserIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m7 21-4-4a2 2 0 0 1 0-3l9-9a2 2 0 0 1 3 0l6 6a2 2 0 0 1 0 3l-7 7" />
      <path d="M6 12l6 6M7 21h13" />
    </Icon>
  )
}

// A picture: a frame with a hill and a sun in it, which is what every toolbar
// in the world uses and is therefore the one that needs no explaining.
export function PictureIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="3" y="3" width="18" height="18" rx="2" />
      <circle cx="8.5" cy="8.5" r="1.5" />
      <path d="M21 15l-5-5L5 21" />
    </Icon>
  )
}

// Back: an arrow pointing at where you came from.
// Unlink: the two links of LinkIcon with a stroke through them.
export function UnlinkIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1.5 1.5" />
      <path d="M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1.5-1.5" />
      <path d="M4 4l16 16" />
    </Icon>
  )
}

export function ArrowLeftIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M19 12H5M12 19l-7-7 7-7" />
    </Icon>
  )
}

// Reply: the arrow that turns back on itself, which is what every mail
// program has drawn for thirty years.
// A face, for putting a reaction on a message.
export function SmileIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M8.5 14a4 4 0 0 0 7 0" />
      <path d="M9 9.5h.01" />
      <path d="M15 9.5h.01" />
    </Icon>
  )
}

export function ReplyIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M9 17 4 12l5-5" />
      <path d="M20 18v-2a4 4 0 0 0-4-4H4" />
    </Icon>
  )
}

// Reply to all: the same arrow, with a second one behind it.
export function ReplyAllIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M7 17 2 12l5-5" />
      <path d="M12 17 7 12l5-5" />
      <path d="M22 18v-2a4 4 0 0 0-4-4H7" />
    </Icon>
  )
}

// Forward: the reply arrow, the other way round.
export function ForwardIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m15 17 5-5-5-5" />
      <path d="M4 18v-2a4 4 0 0 1 4-4h12" />
    </Icon>
  )
}

// Flagged: a flag on a pole. Not the star, which is what the list already
// uses for the same thing at a glance.
export function FlagIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 15s1-1 4-1 5 2 8 2 4-1 4-1V4s-1 1-4 1-5-2-8-2-4 1-4 1z" />
      <path d="M4 22v-7" />
    </Icon>
  )
}

// Read: an envelope with its flap open, against MailIcon's closed one.
export function MailOpenIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 10v9a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-9l-9-6z" />
      <path d="m3 10 9 6 9-6" />
    </Icon>
  )
}

// Skips the Inbox: the Inbox with a line through it, which is what muting a
// list does — the mail keeps coming and goes straight to the Archive. Drawn
// with the same stroke as BellOffIcon beside it, so the pair reads as two
// answers to the same question rather than two unrelated marks.
export function InboxOffIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M22 12h-6l-2 3h-4l-2-3H2" />
      <path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z" />
      <path d="M2 2l20 20" />
    </Icon>
  )
}

// Told of everything: a bell, the same bell BellOffIcon crosses out.
export function BellIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M6 9a6 6 0 0 1 12 0v2c0 2 1 3 1 3H5s1-1 1-3z" />
      <path d="M10.3 21a2 2 0 0 0 3.4 0" />
    </Icon>
  )
}

// Told of mentions alone: the @ a mention starts with.
export function AtIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="4" />
      <path d="M16 8v5a3 3 0 0 0 6 0v-1a10 10 0 1 0-4 8" />
    </Icon>
  )
}

// Stop sending: a bell with a line through it. Not a cross, which reads as
// "close this", and not the circle with a slash, which is already what
// reporting junk is drawn as.
export function BellOffIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M8.7 3.7A6 6 0 0 1 18 9v2c0 .7.1 1.3.4 1.9" />
      <path d="M6 9v2c0 2-1 3-1 3h11" />
      <path d="M10.3 21a2 2 0 0 0 3.4 0" />
      <path d="M2 2l20 20" />
    </Icon>
  )
}

// GraphIcon is three pages and the lines between them: the graph explorer.
export function GraphIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="6" cy="6" r="2.5" />
      <circle cx="18" cy="8" r="2.5" />
      <circle cx="10" cy="18" r="2.5" />
      <path d="M8.3 7.1 15.7 8.6M7.2 8.2l1.9 7.6M12.3 17l4.6-6.6" />
    </Icon>
  )
}

// MinusIcon is the one line: less, fold away.
export function MinusIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M5 12h14" />
    </Icon>
  )
}

// EyeIcon is an eye: to look at something without changing it.
export function EyeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M1 12s4-7 11-7 11 7 11 7-4 7-11 7S1 12 1 12Z" />
      <circle cx="12" cy="12" r="3" />
    </Icon>
  )
}

// InfoIcon is a letter i in a circle: how a number is worked out.
export function InfoIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="12" cy="12" r="10" />
      <path d="M12 16v-5M12 8h.01" />
    </Icon>
  )
}

// KeyboardIcon is a keyboard seen from above: the list of shortcuts.
export function KeyboardIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="2" y="6" width="20" height="12" rx="2" />
      <path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M8 14h8" />
    </Icon>
  )
}

// ReceiptIcon is a slip of paper with a torn foot and printed lines: a
// receipt kept with a charge.
export function ReceiptIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M5 3h14v18l-2.5-1.5L14 21l-2-1.5-2 1.5-2.5-1.5L5 21z" />
      <path d="M9 8h6M9 12h6M9 16h4" />
    </Icon>
  )
}

// A heart: what a favorite photo is marked with. Outline like the rest; a
// favorite is drawn with the page's own rule that fills it.
export function HeartIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.7l-1-1.1a5.5 5.5 0 0 0-7.8 7.8l1 1L12 21l7.8-7.6 1-1a5.5 5.5 0 0 0 0-7.8Z" />
    </Icon>
  )
}

// LocationIcon is a map pin: the page that shows where people are, and a place
// that has no label to draw instead.
export function LocationIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M20 10c0 6-8 12-8 12S4 16 4 10a8 8 0 0 1 16 0Z" />
      <circle cx="12" cy="10" r="3" />
    </Icon>
  )
}

// CodeIcon is a pair of angle brackets: the coding sessions.
export function CodeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m8 7-5 5 5 5" />
      <path d="m16 7 5 5-5 5" />
    </Icon>
  )
}

// Download: an arrow into a tray, for saving a file from the server.
export function DownloadIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3" />
    </Icon>
  )
}

// HomeIcon is a house: the place labeled home.
export function HomeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m3 10 9-7 9 7" />
      <path d="M5 9v11h14V9" />
      <path d="M10 20v-6h4v6" />
    </Icon>
  )
}

// Upload: the same tray with the arrow going out of it.
export function UploadIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M17 8l-5-5-5 5M12 3v12" />
    </Icon>
  )
}

// BriefcaseIcon is a briefcase: the place labeled work.
export function BriefcaseIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="3" y="7" width="18" height="13" rx="2" />
      <path d="M9 7V5a2 2 0 0 1 2-2h2a2 2 0 0 1 2 2v2" />
      <path d="M3 13h18" />
    </Icon>
  )
}

// A magnifying glass with a plus in it: look closer.
export function ZoomInIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="11" cy="11" r="7" />
      <path d="m21 21-4.3-4.3M11 8v6M8 11h6" />
    </Icon>
  )
}

// GraduationCapIcon is a mortarboard: the place labeled school.
export function GraduationCapIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m2 9 10-5 10 5-10 5Z" />
      <path d="M6 11.5V16c0 1.5 3 3 6 3s6-1.5 6-3v-4.5" />
      <path d="M22 9v6" />
    </Icon>
  )
}

// Restore: an arrow turning back, for bringing something out of the trash.
export function RestoreIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 7v6h6" />
      <path d="M3.5 13a9 9 0 1 0 2.6-6.4L3 9.5" />
    </Icon>
  )
}

// FamilyIcon is two adults and a child: the place labeled family.
export function FamilyIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="7" cy="6" r="2.5" />
      <circle cx="17" cy="6" r="2.5" />
      <circle cx="12" cy="13" r="2" />
      <path d="M3 20v-3a3 3 0 0 1 3-3h2" />
      <path d="M21 20v-3a3 3 0 0 0-3-3h-2" />
      <path d="M9.5 21v-2.5a2.5 2.5 0 0 1 5 0V21" />
    </Icon>
  )
}

// An album: a photo with another behind it, as albums are stacked in every
// photo app.
export function AlbumIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="3" y="7" width="14" height="14" rx="2" />
      <path d="M7 3h12a2 2 0 0 1 2 2v12" />
    </Icon>
  )
}

// Add to an album: the album with a plus in its front photo.
export function AlbumAddIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="3" y="7" width="14" height="14" rx="2" />
      <path d="M7 3h12a2 2 0 0 1 2 2v12" />
      <path d="M10 11.5v6M7 14.5h6" />
    </Icon>
  )
}

// Keep a photo: a picture with a plus at its corner, for putting a photo into
// the person's own library.
export function PhotoSaveIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M13 4H5a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h13a2 2 0 0 0 2-2v-8" />
      <circle cx="8.5" cy="9.5" r="1.5" />
      <path d="M20 17l-4.5-4.5L7 21" />
      <path d="M19 2v6M16 5h6" />
    </Icon>
  )
}

// Take out of an album: the album with a minus in its front photo.
export function AlbumRemoveIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="3" y="7" width="14" height="14" rx="2" />
      <path d="M7 3h12a2 2 0 0 1 2 2v12" />
      <path d="M7 14.5h6" />
    </Icon>
  )
}

// Make this photo the face of its album: the album with a star on its front
// photo, so that it is not mistaken for adding to the album or taking out of it.
export function AlbumCoverIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="3" y="7" width="14" height="14" rx="2" />
      <path d="M7 3h12a2 2 0 0 1 2 2v12" />
      <path d="m10 11 1.1 2.2 2.4.35-1.75 1.7.42 2.4L10 16.5l-2.17 1.15.42-2.4-1.75-1.7 2.4-.35L10 11Z" />
    </Icon>
  )
}

// An eye with a stroke through it: hidden, or hide.
export function EyeOffIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M9.9 5.2A10.4 10.4 0 0 1 12 5c6.4 0 10 7 10 7a17.8 17.8 0 0 1-3.2 4.2M6.6 6.6A17.4 17.4 0 0 0 2 12s3.6 7 10 7a9.8 9.8 0 0 0 5.4-1.6" />
      <path d="M9.9 9.9a3 3 0 0 0 4.2 4.2" />
      <path d="m3 3 18 18" />
    </Icon>
  )
}

// DumbbellIcon is a barbell: the place labeled gym.
export function DumbbellIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M6 7v10M3 9.5v5M18 7v10M21 9.5v5" />
      <path d="M6 12h12" />
    </Icon>
  )
}

// The ways of travel, drawn on the same grid as the rest. Walk and Run are a
// figure upright and leaning; the others are the vehicle seen from the side.
export function WalkIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="13" cy="4.5" r="1.5" />
      <path d="M12 8.5l-2.5 3 1.5 3-3 6.5" />
      <path d="M11 14.5l3.5 2 1 4.5" />
      <path d="M12 8.5l3 2.5 2.5.5" />
    </Icon>
  )
}

export function RunIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="15" cy="4.5" r="1.5" />
      <path d="M13 8.5l-3 3.5 3.5 2.5-1.5 6" />
      <path d="M10 12l-4-1" />
      <path d="M13 8.5l3.5 1.5 3 3" />
      <path d="M13.5 14.5l4 1.5" />
    </Icon>
  )
}

export function BikeIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <circle cx="5.5" cy="16.5" r="3.5" />
      <circle cx="18.5" cy="16.5" r="3.5" />
      <path d="M5.5 16.5L9 9h6l3.5 7.5" />
      <path d="M9 9L7.5 6.5H6" />
      <path d="M12 16.5L9 9" />
      <path d="M15 9l-1.5-2.5H12" />
    </Icon>
  )
}

export function CarIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 17v-4l2-5a2 2 0 0 1 1.9-1.4h10.2A2 2 0 0 1 19 8l2 5v4z" />
      <path d="M3 13h18" />
      <path d="M5 17v2" />
      <path d="M19 17v2" />
      <circle cx="7.5" cy="15" r=".5" />
      <circle cx="16.5" cy="15" r=".5" />
    </Icon>
  )
}

export function BusIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="4" y="3" width="16" height="14" rx="2" />
      <path d="M4 11h16" />
      <path d="M6 17v3" />
      <path d="M18 17v3" />
      <circle cx="8" cy="14" r=".5" />
      <circle cx="16" cy="14" r=".5" />
    </Icon>
  )
}

export function TrainIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <rect x="5" y="3" width="14" height="14" rx="3" />
      <path d="M5 11h14" />
      <path d="M8 21l2-4" />
      <path d="M16 21l-2-4" />
      <circle cx="9" cy="14" r=".5" />
      <circle cx="15" cy="14" r=".5" />
    </Icon>
  )
}

export function BoatIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M12 3v10" />
      <path d="M12 4l5.5 7H12" />
      <path d="M4 14h16l-2 4H6z" />
      <path d="M2 21c2 0 2-1 4-1s2 1 4 1 2-1 4-1 2 1 4 1 2-1 4-1" />
    </Icon>
  )
}

export function PlaneIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M17.8 19.2L16 11l3.5-3.5C21 6 21.5 4 21 3c-1-.5-3 0-4.5 1.5L13 8 4.8 6.2c-.5-.1-.9.1-1.1.5l-.3.5c-.2.5-.1 1 .3 1.3L9 12l-2 3H4l-1 1 3 2 2 3 1-1v-3l3-2 3.5 5.3c.3.4.8.5 1.3.3l.5-.2c.4-.3.6-.7.5-1.2z" />
    </Icon>
  )
}

// A shopping cart: the Shopping page in the rail.
export function CartIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M3 4h2.5l2.2 10.2a1 1 0 0 0 1 .8h8.6a1 1 0 0 0 1-.8L20 8H6.2" />
      <circle cx="9.5" cy="19" r="1.3" />
      <circle cx="17" cy="19" r="1.3" />
    </Icon>
  )
}

// JournalIcon is a book with a page held open: the Journal.
export function JournalIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20V3H6.5A2.5 2.5 0 0 0 4 5.5Z" />
      <path d="M4 19.5A2.5 2.5 0 0 0 6.5 22H20v-5" />
      <path d="M9 7h7M9 11h5" />
    </Icon>
  )
}

// The mouths of the five faces, awful first. They share one face, so the
// five read as one scale and not as five drawings.
const MOOD_MOUTHS = [
  'M8 17s1.5-2.5 4-2.5 4 2.5 4 2.5',
  'M8.5 16.2s1.3-1.2 3.5-1.2 3.5 1.2 3.5 1.2',
  'M8.5 15.2h7',
  'M8.5 14.4s1.3 1.4 3.5 1.4 3.5-1.4 3.5-1.4',
  'M8 13.8s1.5 2.7 4 2.7 4-2.7 4-2.7',
]

// MoodIcon is the face for a mood, 1 (awful) to 5 (great). The disc carries a
// class so the Journal can fill it with the mood's color when it is chosen;
// outside that it is an outline like the other icons.
export function MoodIcon({ level, ...props }: IconProps & { level: number }) {
  const mouth = MOOD_MOUTHS[Math.min(Math.max(Math.round(level), 1), 5) - 1]
  return (
    <Icon {...props}>
      <circle className="journal-mood-disc" cx="12" cy="12" r="9.5" />
      <path d="M9 9.6h.01M15 9.6h.01" strokeWidth="3" />
      <path d={mouth} />
    </Icon>
  )
}

// DocumentIcon is a page with lines of text: an ingested document.
export function DocumentIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z" />
      <path d="M14 2v6h6M8 13h8M8 17h5" />
    </Icon>
  )
}

// ActivityIcon is a pulse line: steps and workouts.
export function ActivityIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M22 12h-4l-3 9L9 3l-3 9H2" />
    </Icon>
  )
}

// WeatherIcon draws a day's weather by the word the server gives it: clear,
// partlyCloudy, cloudy, fog, drizzle, rain, snow, showers or thunderstorm. A
// word it does not know is a cloud.
export function WeatherIcon({ kind, ...props }: IconProps & { kind: string }) {
  switch (kind) {
    case 'clear':
      return (
        <Icon {...props}>
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
        </Icon>
      )
    case 'partlyCloudy':
      return (
        <Icon {...props}>
          <path d="M12 2v2M4.9 4.9l1.4 1.4M20 12h2M19.1 4.9l-1.4 1.4M15.9 10.4A4 4 0 0 0 8.1 9" />
          <path d="M13 22H7a5 5 0 1 1 4.9-6H13a3 3 0 0 1 0 6Z" />
        </Icon>
      )
    case 'fog':
      return (
        <Icon {...props}>
          <path d="M17.5 14H9a7 7 0 1 1 6.7-9h1.8a4.5 4.5 0 1 1 0 9Z" />
          <path d="M4 18h16M7 22h10" />
        </Icon>
      )
    case 'drizzle':
    case 'rain':
    case 'showers':
      return (
        <Icon {...props}>
          <path d="M16 13a4 4 0 0 0-3.9-5A6 6 0 0 0 4 11.5 3.5 3.5 0 0 0 6.5 18H16a2.5 2.5 0 0 0 0-5Z" />
          <path d="M8 21l1-2M12 21l1-2M16 21l1-2" />
        </Icon>
      )
    case 'snow':
      return (
        <Icon {...props}>
          <path d="M17.5 15H9a7 7 0 1 1 6.7-9h1.8a4.5 4.5 0 1 1 0 9Z" />
          <path d="M8 19h.01M12 21h.01M16 19h.01" strokeWidth="3" />
        </Icon>
      )
    case 'thunderstorm':
      return (
        <Icon {...props}>
          <path d="M17.5 15H9a7 7 0 1 1 6.7-9h1.8a4.5 4.5 0 1 1 0 9Z" />
          <path d="m12.5 11-3 5h4l-3 5" />
        </Icon>
      )
    default:
      return (
        <Icon {...props}>
          <path d="M17.5 19H9a7 7 0 1 1 6.7-9h1.8a4.5 4.5 0 1 1 0 9Z" />
        </Icon>
      )
  }
}

// NewspaperIcon is a folded paper with columns: the feed's own mark, and the
// picture of a card that has none the dashboard knows.
export function NewspaperIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M4 5a1 1 0 0 1 1-1h12a1 1 0 0 1 1 1v14H6a2 2 0 0 1-2-2Z" />
      <path d="M18 9h2a1 1 0 0 1 1 1v7a2 2 0 0 1-2 2h-1M8 8h6M8 12h6M8 16h4" />
    </Icon>
  )
}

// LightbulbIcon is an idea.
export function LightbulbIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="M9 18h6M10 21h4" />
      <path d="M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2.1h5c0-.9.4-1.6 1-2.1A6 6 0 0 0 12 3Z" />
    </Icon>
  )
}

// TrendingUpIcon is a line that climbs: markets and anything else that rises.
export function TrendingUpIcon(props: IconProps) {
  return (
    <Icon {...props}>
      <path d="m3 17 6-6 4 4 8-8" />
      <path d="M15 7h6v6" />
    </Icon>
  )
}

// The marks of the two phone systems, on the buttons that install the apps.
// They are filled, unlike the rest: that is the shape people know them by.
export function AppleIcon({ size = 18, className }: IconProps) {
  return (
    <svg
      className={className}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="currentColor"
      aria-hidden="true"
      focusable="false"
    >
      <path d="M17.05 20.28c-.98.95-2.05.8-3.08.35-1.09-.46-2.09-.48-3.24 0-1.44.62-2.2.44-3.06-.35C2.79 15.25 3.51 7.59 9.05 7.31c1.35.07 2.29.74 3.08.8 1.18-.24 2.31-.93 3.57-.84 1.51.12 2.65.72 3.4 1.8-3.12 1.87-2.38 5.98.48 7.13-.57 1.5-1.31 2.99-2.54 4.09zM12.03 7.25c-.15-2.23 1.66-4.07 3.74-4.25.29 2.58-2.34 4.5-3.74 4.25z" />
    </svg>
  )
}

export function AndroidIcon({ size = 18, className }: IconProps) {
  return (
    <svg
      className={className}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="currentColor"
      aria-hidden="true"
      focusable="false"
    >
      <path d="M17.6 9.48l1.84-3.18c.16-.31.04-.69-.26-.85-.29-.15-.65-.06-.83.22l-1.88 3.24c-2.86-1.21-6.08-1.21-8.94 0L5.65 5.67c-.19-.29-.58-.38-.87-.2-.28.18-.37.54-.22.83L6.4 9.48C3.3 11.25 1.28 14.44 1 18h22c-.28-3.56-2.3-6.75-5.4-8.52zM7 15.25c-.69 0-1.25-.56-1.25-1.25S6.31 12.75 7 12.75s1.25.56 1.25 1.25S7.69 15.25 7 15.25zm10 0c-.69 0-1.25-.56-1.25-1.25s.56-1.25 1.25-1.25 1.25.56 1.25 1.25-.56 1.25-1.25 1.25z" />
    </svg>
  )
}
