// PageToolbar is the row under a page's heading that holds how the page's
// list is looked at: the search box, the switch between its views, its
// filters, and at the end the button that adds to it.
//
// Every page draws this row the same way: one line that wraps on a narrow
// window, every control in it the same height (--toolbar-control), the same
// gap between them and the same room under it. What goes at the far end goes
// in `end`.
//
// The page heading's own slot (PageHeadingActions) is for a page's actions
// that are not about its list (Share, Settings); this row is for the list.
export function PageToolbar({
  children,
  end,
  className,
}: {
  children?: React.ReactNode
  end?: React.ReactNode
  className?: string
}) {
  return (
    <div className={['page-toolbar', className].filter(Boolean).join(' ')}>
      {children}
      {end !== undefined && <div className="page-toolbar-end">{end}</div>}
    </div>
  )
}
