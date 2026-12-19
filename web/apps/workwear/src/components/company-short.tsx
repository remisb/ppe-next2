import { type CompanyNamed, companyShort, companyTitle } from '@/lib/employment'

/**
 * A company by its internal code (WARE-87), as the People list, the employee's header, the
 * Overview and the Employment section show it: pointing at the code names the company, and a
 * screen reader hears the name after it. A company without a code is its name.
 */
export function CompanyShort({ company, className }: { company: CompanyNamed; className?: string }) {
  const name = companyTitle(company)
  if (!name) return <span className={className}>{company.name}</span>
  return (
    <span className={className} title={name}>
      {companyShort(company)}
      <span className="sr-only">, {name}</span>
    </span>
  )
}
