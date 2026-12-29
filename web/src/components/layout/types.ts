type BaseNavItem = {
  title: string
  badge?: string
  icon?: React.ElementType
}

type NavLink = BaseNavItem & {
  url: string
  /** 外链：新窗口打开 */
  external?: boolean
  items?: never
}

type NavCollapsible = BaseNavItem & {
  items: (BaseNavItem & { url: string; external?: boolean })[]
  url?: never
}

type NavItem = NavCollapsible | NavLink

type NavGroup = {
  title: string
  items: NavItem[]
}

export type { NavGroup, NavItem, NavCollapsible, NavLink }
