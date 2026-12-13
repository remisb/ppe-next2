import type { CatalogueItem } from '@ppe/api-client'
import { Badge } from '@ppe/ui/components/badge'
import { cn } from '@ppe/ui/lib/utils'

import { t } from '@/i18n'

/**
 * The tag beside an item's name: its supplier's internal code (WARE-68), an
 * outline badge, a marker about the row. A screen reader hears "Supplier's
 * code" before it; pointing at it names the supplier. Nothing for an item
 * without a supplier.
 */
export function SupplierCode({ item, className }: { item: Pick<CatalogueItem, 'supplier_code' | 'supplier_name'>; className?: string }) {
  if (!item.supplier_code) return null
  return (
    <Badge variant="outline" className={cn('max-w-full font-normal', className)} title={item.supplier_name ? t.catalogue.supplierNamed(item.supplier_name) : undefined}>
      <span className="sr-only">{t.catalogue.supplierCode}: </span>
      {/* A code may be 32 characters: cut short rather than push the row sideways. */}
      <span className="truncate">{item.supplier_code}</span>
    </Badge>
  )
}
