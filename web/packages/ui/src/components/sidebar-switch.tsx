import { PanelLeftClose, PanelLeftOpen } from 'lucide-react'
import { type ReactNode, createContext, useContext } from 'react'

import { Button } from './button.tsx'
import { Tooltip, TooltipContent, TooltipTrigger } from './tooltip.tsx'

/**
 * The switch the app shell gives its screens (WARE-75): PageHeader, and a record's header on its own
 * page, draw it at the start of their row, before the title. None (null) where the app gives none,
 * and a record beside its list never draws it.
 */
export const SidebarSwitchContext = createContext<ReactNode>(null)

/** The switch for this screen's header, if the app gives one. */
export function useSidebarSwitch(): ReactNode {
  return useContext(SidebarSwitchContext)
}

/**
 * Collapse sidebar / Expand sidebar: an icon button at the start of the page header, from xl only
 * (a tablet's rail and a phone's bar have none). It makes the sidebar the rail for more room beside
 * it, and back; the choice is @ppe/app-shell's useNavWidth. Named as the header's Back arrow is: its
 * words, shown as a tooltip.
 */
export function SidebarSwitch({ narrow, onToggle, text }: { narrow: boolean; onToggle: () => void; text: { collapse: string; expand: string } }) {
  const Icon = narrow ? PanelLeftOpen : PanelLeftClose
  const label = narrow ? text.expand : text.collapse
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <Button variant="ghost" size="icon" className="-ml-2.5 mr-1 shrink-0 text-muted-foreground max-xl:hidden print:hidden" aria-label={label} onClick={onToggle}>
            <Icon aria-hidden />
          </Button>
        }
      />
      <TooltipContent aria-hidden>{label}</TooltipContent>
    </Tooltip>
  )
}
