# Architectural Blueprint: Week 9 — Frontend Dashboard Integration

This blueprint defines the frontend directory structure, API client interface, tree-nesting algorithms, dark mode color variables, and state management interfaces for the **Week 9 Milestone** of the **Next-Gen Accounting Platform**.

---

## 1. Directory Structure

All frontend integration resides under the root `/frontend` workspace. The key directory mappings are:

```text
frontend/
├── lib/
│   └── api.ts                      # API Client & token interceptors
├── components/
│   ├── Layout.tsx                  # Premium dashboard sidebar and header layout
│   ├── AccountTree.tsx             # Collapsible hierarchical folder tree
│   └── Modal.tsx                   # Accessible modal container for wizards
└── pages/
    ├── login.tsx                   # Auth page: Login
    ├── register.tsx                # Auth page: Registration & Seed trigger
    └── dashboard/
        ├── index.tsx               # Dashboard main landing
        ├── accounts.tsx            # Chart of Accounts management page
        ├── invoices.tsx            # Invoice list & line-item creation forms
        ├── bills.tsx               # Expenses / Bills list & line-item creation forms
        └── reports.tsx             # live financial reports tab (Trial Balance, BS, Income Statement)
```

---

## 2. API Client Contract (`lib/api.ts`)

The API helper will utilize `fetch` to request resource endpoints on the gateway: `http://localhost:8080`.

```typescript
const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080';

export async function apiRequest<T>(
  method: 'GET' | 'POST' | 'PUT' | 'DELETE',
  path: string,
  body?: any
): Promise<T> {
  const token = typeof window !== 'undefined' ? localStorage.getItem('token') : null;
  
  const headers: HeadersInit = {
    'Content-Type': 'application/json',
  };

  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  const response = await fetch(`${API_BASE_URL}${path}`, {
    method,
    headers,
    body: body ? JSON.stringify(body) : undefined,
  });

  if (!response.ok) {
    if (response.status === 401 && typeof window !== 'undefined') {
      localStorage.removeItem('token');
      window.location.href = '/login';
    }
    const errText = await response.text();
    throw new Error(errText || `HTTP error! status: ${response.status}`);
  }

  return response.json() as Promise<T>;
}
```

---

## 3. Account Tree Nesting Algorithm

Accounts returned from `GET /api/v1/accounts` represent a flat database array. We must convert this into a nested node format prior to rendering:

```typescript
export interface Account {
  id: string;
  orgId: string;
  code: string;
  name: string;
  type: string; // e.g. ACCOUNT_TYPE_ASSET
  parentId?: string;
}

export interface AccountNode extends Account {
  children: AccountNode[];
}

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
```

---

## 4. Design Tokens & CSS Variables

To achieve the premium dark mode look, we define the following CSS variables inside `frontend/styles/globals.css`:

```css
:root {
  --font-sans: 'Outfit', 'Inter', -apple-system, sans-serif;
  
  /* Palette Colors */
  --bg-primary: #0b0f19;          /* Extremely dark navy */
  --bg-secondary: #161d30;        /* Sleek card slate background */
  --border-subtle: #24314f;       /* Navy border separator */
  --text-main: #f8fafc;           /* Near-white content text */
  --text-muted: #94a3b8;          /* Slate grey subtitle text */
  
  /* Category Indicators */
  --color-asset: #10b981;         /* Emerald */
  --color-liability: #3b82f6;     /* Royal blue */
  --color-equity: #8b5cf6;        /* Violet */
  --color-revenue: #34d399;       /* Light teal */
  --color-expense: #ef4444;       /* Crimson */
  --color-accent: #6366f1;        /* Indigo */
}
```

---

## 5. View Structures & State Contracts

### 5.1 Invoice Creation Form State
```typescript
interface LineItemInput {
  description: string;
  accountId: string;  // Target account code
  quantity: number;
  unitPrice: {
    units: number;
    nanos: number;
  };
}

interface InvoiceFormState {
  customerId: string;
  issueDate: string;
  dueDate: string;
  lines: LineItemInput[];
}
```
*Verification Seam*: Client calculates `line.amount = line.quantity * line.unitPrice.units` and rolls up `total = sum(line.amount)` reactively on row changes.

### 5.2 Financial Statements Render Contracts
Reports must represent nested category branches. For Balance Sheet representation:
```typescript
interface FinancialNode {
  accountCode: string;
  accountName: string;
  balance: {
    units: number;
    nanos: number;
  };
  children: FinancialNode[];
}
```
We recursively render `FinancialNode` rows, applying indentation left pads based on structural depth:
`style={{ paddingLeft: `${depth * 1.5}rem` }}`
Natural signs logic is handled by the backend, meaning values can be printed directly.
> [!NOTE]
> Net Assets ($Assets - Liabilities$) must equal Equity. If they do not match, we render a warning banner indicating transaction imbalance.
