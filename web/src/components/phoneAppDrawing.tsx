import { useId, type ReactNode } from 'react'

// The two phones on the card that offers the apps: an iPhone showing its feed
// and an Android phone showing a conversation. They are drawn rather than
// photographed: at this size a real screen is gray specks, where bars and
// bubbles still read as a feed and a chat, sharp at every pixel density. The
// screens are light in both themes, since they sit on the card's green.
//
// They run off the foot of the drawing, so the card shows the upper part of
// each screen and the band's lower edge cuts them.

const PAPER = '#ffffff'
const PAGE = '#f3f5ef'
const INK = '#5b6157'
const FAINT = '#d5dace'
const LINE = '#e3e7dc'
const GREEN = '#5f8a2a'
const PALE_GREEN = '#dcebc6'
const BEZEL = '#17191a'

function Phone({
  width,
  height,
  cornerRadius,
  transform,
  camera,
  children,
}: {
  width: number
  height: number
  cornerRadius: number
  transform: string
  camera: ReactNode
  children: ReactNode
}) {
  const clipId = `phone-screen-${useId().replace(/[^a-zA-Z0-9]/g, '')}`
  const band = 5
  return (
    <g transform={transform}>
      <rect
        width={width}
        height={height}
        rx={cornerRadius}
        fill={BEZEL}
        stroke="rgba(255, 255, 255, 0.45)"
        strokeWidth="1.5"
      />
      <clipPath id={clipId}>
        <rect x={band} y={band} width={width - band * 2} height={height - band * 2} rx={cornerRadius - band} />
      </clipPath>
      <g clipPath={`url(#${clipId})`}>
        <rect x={band} y={band} width={width - band * 2} height={height - band * 2} fill={PAGE} />
        {children}
      </g>
      {camera}
    </g>
  )
}

// Bar stands for a line of words.
function Bar({ x, y, width, height = 4, fill = FAINT }: BarShape) {
  return <rect x={x} y={y} width={width} height={height} rx={height / 2} fill={fill} />
}
type BarShape = { x: number; y: number; width: number; height?: number; fill?: string }

// Panel is a card or a bubble on a screen.
function Panel({ x, y, width, height, radius = 9, fill = PAPER }: PanelShape) {
  return (
    <rect x={x} y={y} width={width} height={height} rx={radius} fill={fill} stroke={fill === PAPER ? LINE : 'none'} />
  )
}
type PanelShape = { x: number; y: number; width: number; height: number; radius?: number; fill?: string }

export function PhoneAppDrawing({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 300 220" aria-hidden="true" focusable="false">
      {/* The Android phone, behind: gentler corners and a round camera. */}
      <Phone
        width={122}
        height={262}
        cornerRadius={17}
        transform="translate(163 10) rotate(6)"
        camera={<circle cx="61" cy="14" r="3.5" fill={BEZEL} />}
      >
        <Bar x={15} y={12} width={14} fill={INK} />
        <Bar x={94} y={12} width={13} fill={INK} />
        {/* Who the conversation is with. */}
        <circle cx="22" cy="36" r="7" fill={GREEN} />
        <Bar x={34} y={31} width={38} height={5} fill={INK} />
        <Bar x={34} y={39} width={24} height={3} />
        {/* What they asked, and the answer with a picture in it. */}
        <Panel x={44} y={54} width={66} height={25} radius={11} fill={GREEN} />
        <Bar x={53} y={61} width={48} fill="rgba(255, 255, 255, 0.9)" />
        <Bar x={53} y={69} width={30} fill="rgba(255, 255, 255, 0.9)" />
        <Panel x={12} y={87} width={82} height={88} radius={11} />
        <Bar x={21} y={96} width={62} fill={INK} />
        <Bar x={21} y={104} width={46} />
        <rect x="18" y="114" width="70" height="54" rx="7" fill="#cfe4f3" />
        <circle cx="73" cy="126" r="5.5" fill="#f5c451" />
        <path d="M18 158l20-22 14 15 10-9 26 16v3a7 7 0 0 1-7 7H25a7 7 0 0 1-7-7z" fill={GREEN} />
        <Panel x={62} y={183} width={48} height={18} radius={9} fill={PALE_GREEN} />
        <Bar x={71} y={190} width={30} fill={GREEN} />
      </Phone>
      {/* The iPhone, in front: deep corners and the island. */}
      <Phone
        width={132}
        height={280}
        cornerRadius={25}
        transform="translate(17 25) rotate(-5)"
        camera={<rect x="48" y="11" width="36" height="11" rx="5.5" fill={BEZEL} />}
      >
        <Bar x={20} y={15} width={15} fill={INK} />
        <Bar x={98} y={15} width={14} fill={INK} />
        <Bar x={15} y={35} width={36} height={8} fill={INK} />
        <circle cx="111" cy="39" r="6" fill={PALE_GREEN} />
        {/* A card that asks something, with its two answers. */}
        <Panel x={11} y={53} width={110} height={70} />
        <circle cx="26" cy="69" r="8" fill={PALE_GREEN} />
        <path d="M22 69.5l3 3 5.5-6" fill="none" stroke={GREEN} strokeWidth="2.2" strokeLinecap="round" />
        <Bar x={40} y={63} width={60} height={5} fill={INK} />
        <Bar x={40} y={72} width={44} />
        <Bar x={19} y={85} width={88} />
        <rect x="18" y="98" width="48" height="17" rx="8.5" fill={GREEN} />
        <Bar x={29} y={104.5} width={26} fill={PAPER} />
        <rect x="71" y="98" width="42" height="17" rx="8.5" fill={PAPER} stroke={FAINT} />
        <Bar x={81} y={104.5} width={22} fill={INK} />
        {/* One with a day's figures in it. */}
        <Panel x={11} y={131} width={110} height={80} />
        <circle cx="26" cy="147" r="8" fill="#fbe6b4" />
        <circle cx="26" cy="147" r="3.8" fill="#e5a823" />
        <Bar x={40} y={141} width={48} height={5} fill={INK} />
        <Bar x={40} y={150} width={62} />
        <path
          d="M20 187 36 178l15 5 17-13 16 6 28-14"
          fill="none"
          stroke={GREEN}
          strokeWidth="2.5"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </Phone>
    </svg>
  )
}
