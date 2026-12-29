/** 树结构工具 */

export interface TreeNode {
  id: string
  children?: TreeNode[]
}

/** 深度优先展开为扁平列表 */
export function flattenTree<T extends { children?: T[] }>(nodes: T[]): T[] {
  const out: T[] = []
  const walk = (list: T[]) => {
    for (const n of list) {
      out.push(n)
      if (n.children?.length) walk(n.children)
    }
  }
  walk(nodes)
  return out
}

/** 构建 id -> 父 id 映射 */
export function parentMap<T extends { id: string; children?: T[] }>(
  nodes: T[]
): Record<string, string | undefined> {
  const out: Record<string, string | undefined> = {}
  const walk = (list: T[], parent?: string) => {
    for (const n of list) {
      out[n.id] = parent
      if (n.children?.length) walk(n.children, n.id)
    }
  }
  walk(nodes)
  return out
}

/** 节点的全部子孙 id */
export function descendantIds<T extends { id: string; children?: T[] }>(
  node: T
): string[] {
  return flattenTree(node.children ?? []).map((n) => n.id)
}

/** 过滤树：保留满足条件的节点及其祖先 */
export function filterTree<T extends { children?: T[] }>(
  nodes: T[],
  predicate: (n: T) => boolean
): T[] {
  const out: T[] = []
  for (const n of nodes) {
    const children = filterTree(n.children ?? [], predicate)
    if (predicate(n) || children.length > 0) {
      out.push({ ...n, children })
    }
  }
  return out
}
