export interface Money {
  units?: string | number;
  nanos?: number;
  currencyCode?: string;
}

export enum AccountType {
  ACCOUNT_TYPE_UNSPECIFIED = "ACCOUNT_TYPE_UNSPECIFIED",
  ACCOUNT_TYPE_ASSET = "ACCOUNT_TYPE_ASSET",
  ACCOUNT_TYPE_LIABILITY = "ACCOUNT_TYPE_LIABILITY",
  ACCOUNT_TYPE_EQUITY = "ACCOUNT_TYPE_EQUITY",
  ACCOUNT_TYPE_REVENUE = "ACCOUNT_TYPE_REVENUE",
  ACCOUNT_TYPE_EXPENSE = "ACCOUNT_TYPE_EXPENSE",
}

export interface Account {
  id: string;
  orgId?: string;
  code: string;
  name: string;
  type: AccountType;
  parentId?: string;
}

export interface AccountNode extends Account {
  children: AccountNode[];
}

export enum InvoiceStatus {
  INVOICE_STATUS_UNSPECIFIED = "INVOICE_STATUS_UNSPECIFIED",
  INVOICE_STATUS_DRAFT = "INVOICE_STATUS_DRAFT",
  INVOICE_STATUS_ISSUED = "INVOICE_STATUS_ISSUED",
  INVOICE_STATUS_PAID = "INVOICE_STATUS_PAID",
  INVOICE_STATUS_VOID = "INVOICE_STATUS_VOID",
}

export interface InvoiceLine {
  id?: string;
  invoiceId?: string;
  description: string;
  quantity: number;
  unitPrice: Money;
  amount?: Money;
  accountId: string;
}

export interface Invoice {
  id?: string;
  orgId?: string;
  customerId: string;
  amount?: Money;
  status?: InvoiceStatus;
  issueDate?: string;
  dueDate?: string;
  lines: InvoiceLine[];
  createdAt?: string;
  updatedAt?: string;
}

export enum BillStatus {
  BILL_STATUS_UNSPECIFIED = "BILL_STATUS_UNSPECIFIED",
  BILL_STATUS_DRAFT = "BILL_STATUS_DRAFT",
  BILL_STATUS_OPEN = "BILL_STATUS_OPEN",
  BILL_STATUS_PAID = "BILL_STATUS_PAID",
  BILL_STATUS_VOID = "BILL_STATUS_VOID",
}

export interface BillLine {
  id?: string;
  billId?: string;
  description: string;
  quantity: number;
  unitPrice: Money;
  amount?: Money;
  accountId: string;
}

export interface Bill {
  id?: string;
  orgId?: string;
  vendorId: string;
  amount?: Money;
  status?: BillStatus;
  billDate?: string;
  dueDate?: string;
  lines: BillLine[];
  createdAt?: string;
  updatedAt?: string;
}

export interface FinancialNode {
  accountCode: string;
  accountName: string;
  balance: Money;
  children: FinancialNode[];
}

export interface BalanceSheetReport {
  assets: FinancialNode;
  liabilities: FinancialNode;
  equity: FinancialNode;
  netAssets: Money;
}

export interface IncomeStatementReport {
  revenue: FinancialNode;
  expense: FinancialNode;
  netIncome: Money;
}

export interface TrialBalanceItem {
  accountCode: string;
  accountName: string;
  accountType: AccountType;
  debitAmount: Money;
  creditAmount: Money;
}

export interface TrialBalanceReport {
  items: TrialBalanceItem[];
  totalDebit: Money;
  totalCredit: Money;
}
