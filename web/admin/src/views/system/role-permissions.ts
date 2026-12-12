import type { MenuNode } from '@/api/menu'
import type { RolePreviewRecord } from '@/api/role'

export function flattenMenus(menus: MenuNode[] = []): MenuNode[] {
  return menus.flatMap(menu => [menu, ...flattenMenus(menu.children)])
}

// Selecting a child also selects its ancestors. Clearing a parent removes
// all descendants, but selecting a parent never grants every button.
export function updateSelection(menus: MenuNode[], node: MenuNode, checked: number[]) {
  const selected = new Set(checked)
  if (selected.has(node.id)) {
    const parents = new Map(menus.map(menu => [menu.id, menu.parent_id]))
    let parent = node.parent_id
    while (parent && parents.has(parent)) {
      selected.add(parent)
      parent = parents.get(parent)!
    }
  } else {
    for (const child of flattenMenus(node.children)) selected.delete(child.id)
  }
  return [...selected]
}

export function menuChanges(menus: MenuNode[], original: number[], selected: number[]) {
  const before = new Set(original)
  const after = new Set(selected)
  return {
    added: menus.filter(menu => !before.has(menu.id) && after.has(menu.id)),
    removed: menus.filter(menu => before.has(menu.id) && !after.has(menu.id)),
  }
}

interface APIRule {
  method: string
  path: string
  menuRoles: string[]
  directRoles: string[]
}

export function effectivePermissions(roles: RolePreviewRecord[], userStatus = 1) {
  const enabled = roles.filter(role => userStatus === 1 && role.status === 1)
  const superAdmin = enabled.some(role => role.code === 'admin')
  const nodes = new Map<number, MenuNode>()
  const buttons = new Map<string, MenuNode>()
  const rules = new Map<string, APIRule>()
  const restricted: string[] = []
  for (const role of enabled) {
    for (const menu of flattenMenus(role.menus)) {
      if (menu.status !== 1) continue
      if (menu.type < 2 && menu.visible === 1) nodes.set(menu.id, menu)
      if (!superAdmin && menu.type === 2 && menu.permission) buttons.set(menu.permission, menu)
    }
    if (superAdmin) continue
    if (!role.api_rules) restricted.push(role.name)
    for (const api of role.api_rules ?? []) {
      const key = api.method + ' ' + api.path
      const rule: APIRule = rules.get(key) ?? { method: api.method, path: api.path, menuRoles: [], directRoles: [] }
      if (api.menu_match) rule.menuRoles.push(role.name)
      else rule.directRoles.push(role.name)
      rules.set(key, rule)
    }
  }

  // Navigation requires a visible path from the root. The parent can come
  // from another enabled role. Buttons and API rules don't require this path.
  const byParent = new Map<number, MenuNode[]>()
  for (const menu of nodes.values()) {
    const children = byParent.get(menu.parent_id) ?? []
    children.push(menu)
    byParent.set(menu.parent_id, children)
  }
  function visibleTree(parent: number): MenuNode[] {
    return (byParent.get(parent) ?? [])
      .sort((a, b) => a.sort - b.sort || a.id - b.id)
      .map(menu => ({ ...menu, children: visibleTree(menu.id) }))
  }
  return {
    superAdmin, restricted, menus: visibleTree(0), buttons: [...buttons.values()], apis: [...rules.values()],
  }
}
