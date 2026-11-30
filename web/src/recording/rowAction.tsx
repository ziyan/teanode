import type { ReactNode } from 'react'
import { IconButton } from '../components/iconButton'

export function RecordingRowAction({
  label,
  icon,
  disabled,
  isDestructive = false,
  onClick,
}: {
  label: string
  icon: ReactNode
  disabled?: boolean
  isDestructive?: boolean
  onClick: () => void
}) {
  return (
    <IconButton
      size="compact"
      tone={isDestructive ? 'danger' : undefined}
      label={label}
      icon={icon}
      disabled={disabled}
      onClick={onClick}
    />
  )
}
