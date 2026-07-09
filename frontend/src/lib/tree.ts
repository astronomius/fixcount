import { Account, AccountNode } from "./types";

export function buildAccountTree(flatAccounts: Account[]): AccountNode[] {
  const nodeMap: { [id: string]: AccountNode } = {};
  const roots: AccountNode[] = [];

  // 1. Initialize nodes map
  flatAccounts.forEach(acc => {
    nodeMap[acc.id] = { ...acc, children: [] };
  });

  // 2. Build parent-child links
  flatAccounts.forEach(acc => {
    const node = nodeMap[acc.id];
    if (acc.parentId && nodeMap[acc.parentId]) {
      nodeMap[acc.parentId].children.push(node);
    } else {
      roots.push(node);
    }
  });

  // 3. Sort children alphabetically by account code
  const sortNodes = (nodes: AccountNode[]) => {
    nodes.sort((a, b) => a.code.localeCompare(b.code));
    nodes.forEach(n => sortNodes(n.children));
  };
  sortNodes(roots);

  return roots;
}
