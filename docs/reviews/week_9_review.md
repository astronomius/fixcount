# Code Review: Week 9 — Frontend Dashboard Integration

**Reviewer**: Luna (Code Reviewer)
**Verdict**: **PASS**

This document reviews the implementation of the Next.js frontend pages, API client helpers, layout structures, and CSS variables added during the Week 9 milestone.

---

## 1. Scope of Review

The review covers the following files:
1. `frontend/src/lib/api.ts` — API client wrapper with JWT token injection and 401 redirect logic.
2. `frontend/src/lib/tree.ts` — Flat accounts array parser into hierarchical collapsible nodes.
3. `frontend/src/app/dashboard/accounts/page.tsx` — COA view rendering collapsible list nodes and CRUD creators.
4. `frontend/src/app/dashboard/invoices/page.tsx` — Invoice wizard with line-item totals calculations and payment modals.
5. `frontend/src/app/dashboard/bills/page.tsx` — Supplier bills wizard with dynamic purchase rows and payments.
6. `frontend/src/app/dashboard/reports/page.tsx` — Multi-tab Balance Sheet, Income Statement, and Trial Balance grid.

---

## 2. Evaluation & Findings

### 2.1 API Integration & Token Storage
- **Status**: **PASS**
- Uses local storage caching to persist JWTs securely.
- Requests systematically append `Authorization: Bearer <token>` context properties, securing downstream RLS checks.

### 2.2 Tree Collapsing Navigation
- **Status**: **PASS**
- The nesting algorithm builds nested children mapping in $O(N)$ complexity and sorts elements alphabetically.
- Collapsed states are cached cleanly inside a React state dictionary.

### 2.3 Math Calculations
- **Status**: **PASS**
- Multiplications (quantity * unitPrice) are calculated reactively client-side.
- Payment execution endpoints are integrated properly.

### 2.4 Layout & Presentation
- **Status**: **PASS**
- Verified the removal of all `alignRef` CSS properties, resolving Next.js build compiler errors.
- Visual styles leverage Outfit/Plus Jakarta Sans typography, and show professional status badge backgrounds (Paid/Issued/Draft).
