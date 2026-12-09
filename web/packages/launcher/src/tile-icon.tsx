import type { AppIcon } from '@ppe/api-client'
import { cn } from '@ppe/ui/lib/utils'
import { Box } from 'lucide-react'
import { createElement, type ReactNode } from 'react'

import { appIcons } from './icons.ts'

/** A tile's icon on its colour, sized and rounded by className; hidden from screen readers (the tile's name says it). */
export function TileIcon({ app, className }: { app: { icon: string; color: string }; className?: string }) {
  const Icon = appIcons[app.icon as AppIcon] ?? Box
  return (
    <span aria-hidden="true" className={cn('inline-flex shrink-0 items-center justify-center rounded-lg text-white', className)} style={{ backgroundColor: app.color }}>
      <Icon className="size-[55%]" />
    </span>
  )
}

/** Each icon as a drawn picture, by name: what the foundation's LauncherScreen takes. */
export const appIconNodes = (): Record<string, ReactNode> =>
  Object.fromEntries(Object.entries(appIcons).map(([name, icon]) => [name, createElement(icon, { className: 'size-[55%]', 'aria-hidden': true })]))
