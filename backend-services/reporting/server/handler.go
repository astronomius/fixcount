package server

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	"github.com/mydungeon/self-accounting-microservices/backend-services/reporting/domain"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ReportingServer implements the ReportingService gRPC service.
type ReportingServer struct {
	pb.UnimplementedReportingServiceServer
	db           *sql.DB
	rollupEngine domain.TreeRollupEngine
	accountCl    pb.AccountServiceClient
}

// NewReportingServer initializes a ReportingServer.
func NewReportingServer(db *sql.DB, engine domain.TreeRollupEngine, accountCl pb.AccountServiceClient) *ReportingServer {
	return &ReportingServer{
		db:           db,
		rollupEngine: engine,
		accountCl:    accountCl,
	}
}

func (s *ReportingServer) syncAccounts(ctx context.Context, orgCtx *pb.OrgContext) error {
	resp, err := s.accountCl.ListAccounts(authinterceptor.ForwardMetadata(ctx), &pb.ListAccountsRequest{Context: orgCtx})
	if err != nil {
		return fmt.Errorf("failed to list accounts: %w", err)
	}
	log.Printf("syncAccounts: orgCtx.OrgId=%s, fetched %d accounts", orgCtx.OrgId, len(resp.GetAccounts()))

	_, err = s.db.ExecContext(ctx, "DELETE FROM accounts WHERE org_id = ?", orgCtx.OrgId)
	if err != nil {
		return err
	}

	if len(resp.GetAccounts()) == 0 {
		return nil
	}

	stmt, err := s.db.PrepareContext(ctx, "INSERT OR REPLACE INTO accounts (id, org_id, code, name, type, parent_id) VALUES (?, ?, ?, ?, ?, ?)")
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, acc := range resp.GetAccounts() {
		var parentID interface{}
		if acc.ParentId != "" {
			parentID = acc.ParentId
		} else {
			parentID = nil
		}
		log.Printf("syncAccounts LOOP: inserting account ID=%s, code=%s, orgID=%s", acc.Id, acc.Code, acc.OrgId)
		_, err = stmt.ExecContext(ctx, acc.Id, acc.OrgId, acc.Code, acc.Name, int(acc.Type), parentID)
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *ReportingServer) GetTrialBalance(ctx context.Context, req *pb.GetTrialBalanceRequest) (*pb.GetTrialBalanceResponse, error) {
	if req.GetContext() == nil {
		return nil, status.Error(codes.InvalidArgument, "context is required")
	}
	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "unauthorized tenant access")
	}
	orgID := req.GetContext().GetOrgId()

	if err := s.syncAccounts(ctx, req.GetContext()); err != nil {
		log.Printf("GetTrialBalance failed to sync accounts: %v", err)
		return nil, status.Error(codes.Internal, "failed to sync accounts")
	}


	var args []interface{}
	subQuery := `
		SELECT el.account_id, el.debit_units, el.credit_units, el.currency, el.debit_scale
		FROM entry_lines el
		JOIN journal_entries je ON el.journal_entry_id = je.id
		WHERE el.org_id = ?
	`
	args = append(args, orgID)

	if period := req.GetPeriod(); period != nil {
		if period.GetStartDate() != nil {
			subQuery += " AND je.posted_at >= ?"
			args = append(args, period.GetStartDate().AsTime())
		}
		if period.GetEndDate() != nil {
			subQuery += " AND je.posted_at <= ?"
			args = append(args, period.GetEndDate().AsTime())
		}
	}

	query := fmt.Sprintf(`
		SELECT 
			a.id,
			a.code,
			a.name,
			a.type,
			a.parent_id,
			COALESCE(SUM(l.debit_units), 0) as total_debit,
			COALESCE(SUM(l.credit_units), 0) as total_credit,
			COALESCE(ANY_VALUE(l.currency), '') as currency,
			COALESCE(ANY_VALUE(l.debit_scale), 2) as scale
		FROM accounts a
		LEFT JOIN (%s) l ON a.id = l.account_id
		WHERE a.org_id = ?
		GROUP BY a.id, a.code, a.name, a.type, a.parent_id
		ORDER BY a.code;
	`, subQuery)
	args = append(args, orgID)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		log.Printf("GetTrialBalance query error: %v", err)
		return nil, status.Error(codes.Internal, "failed to query database")
	}
	defer rows.Close()

	var balances []domain.AccountBalance
	for rows.Next() {
		var accountID, code, name string
		var accType int
		var parentID sql.NullString
		var totalDebit, totalCredit int64
		var currency string
		var scale int32

		if err := rows.Scan(&accountID, &code, &name, &accType, &parentID, &totalDebit, &totalCredit, &currency, &scale); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to scan row: %v", err)
		}

		balances = append(balances, domain.AccountBalance{
			AccountID:    accountID,
			Code:         code,
			Name:         name,
			Type:         pb.AccountType(accType),
			ParentID:     parentID.String,
			DirectDebit:  totalDebit,
			DirectCredit: totalCredit,
			Currency:     currency,
			Scale:        scale,
		})
	}

	report, err := s.rollupEngine.BuildTrialBalance(balances)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	return &pb.GetTrialBalanceResponse{Report: report}, nil
}

func (s *ReportingServer) GetBalanceSheet(ctx context.Context, req *pb.GetBalanceSheetRequest) (*pb.GetBalanceSheetResponse, error) {
	if req.GetContext() == nil {
		return nil, status.Error(codes.InvalidArgument, "context is required")
	}
	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "unauthorized tenant access")
	}
	orgID := req.GetContext().GetOrgId()

	if err := s.syncAccounts(ctx, req.GetContext()); err != nil {
		log.Printf("GetBalanceSheet failed to sync accounts: %v", err)
		return nil, status.Error(codes.Internal, "failed to sync accounts")
	}


	var args []interface{}
	subQuery := `
		SELECT el.account_id, el.debit_units, el.credit_units, el.currency, el.debit_scale
		FROM entry_lines el
		JOIN journal_entries je ON el.journal_entry_id = je.id
		WHERE el.org_id = ?
	`
	args = append(args, orgID)

	if balanceDate := req.GetBalanceDate(); balanceDate != nil {
		subQuery += " AND je.posted_at <= ?"
		args = append(args, balanceDate.AsTime())
	}

	query := fmt.Sprintf(`
		SELECT 
			a.id,
			a.code,
			a.name,
			a.type,
			a.parent_id,
			COALESCE(SUM(l.debit_units), 0) as total_debit,
			COALESCE(SUM(l.credit_units), 0) as total_credit,
			COALESCE(ANY_VALUE(l.currency), '') as currency,
			COALESCE(ANY_VALUE(l.debit_scale), 2) as scale
		FROM accounts a
		LEFT JOIN (%s) l ON a.id = l.account_id
		WHERE a.org_id = ?
		GROUP BY a.id, a.code, a.name, a.type, a.parent_id
		ORDER BY a.code;
	`, subQuery)
	args = append(args, orgID)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		log.Printf("GetBalanceSheet query error: %v", err)
		return nil, status.Error(codes.Internal, "failed to query database")
	}
	defer rows.Close()

	var balances []domain.AccountBalance
	for rows.Next() {
		var accountID, code, name string
		var accType int
		var parentID sql.NullString
		var totalDebit, totalCredit int64
		var currency string
		var scale int32

		if err := rows.Scan(&accountID, &code, &name, &accType, &parentID, &totalDebit, &totalCredit, &currency, &scale); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to scan row: %v", err)
		}

		balances = append(balances, domain.AccountBalance{
			AccountID:    accountID,
			Code:         code,
			Name:         name,
			Type:         pb.AccountType(accType),
			ParentID:     parentID.String,
			DirectDebit:  totalDebit,
			DirectCredit: totalCredit,
			Currency:     currency,
			Scale:        scale,
		})
	}

	var asOf time.Time
	if req.GetBalanceDate() != nil {
		asOf = req.GetBalanceDate().AsTime()
	} else {
		asOf = time.Now()
	}



	report, err := s.rollupEngine.BuildBalanceSheet(balances, asOf)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	return &pb.GetBalanceSheetResponse{Report: report}, nil
}

func (s *ReportingServer) GetIncomeStatement(ctx context.Context, req *pb.GetIncomeStatementRequest) (*pb.GetIncomeStatementResponse, error) {
	if req.GetContext() == nil {
		return nil, status.Error(codes.InvalidArgument, "context is required")
	}
	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "unauthorized tenant access")
	}
	orgID := req.GetContext().GetOrgId()

	if err := s.syncAccounts(ctx, req.GetContext()); err != nil {
		log.Printf("GetIncomeStatement failed to sync accounts: %v", err)
		return nil, status.Error(codes.Internal, "failed to sync accounts")
	}

	var args []interface{}
	subQuery := `
		SELECT el.account_id, el.debit_units, el.credit_units, el.currency, el.debit_scale
		FROM entry_lines el
		JOIN journal_entries je ON el.journal_entry_id = je.id
		WHERE el.org_id = ?
	`
	args = append(args, orgID)

	if period := req.GetPeriod(); period != nil {
		if period.GetStartDate() != nil {
			subQuery += " AND je.posted_at >= ?"
			args = append(args, period.GetStartDate().AsTime())
		}
		if period.GetEndDate() != nil {
			subQuery += " AND je.posted_at <= ?"
			args = append(args, period.GetEndDate().AsTime())
		}
	}

	query := fmt.Sprintf(`
		SELECT 
			a.id,
			a.code,
			a.name,
			a.type,
			a.parent_id,
			COALESCE(SUM(l.debit_units), 0) as total_debit,
			COALESCE(SUM(l.credit_units), 0) as total_credit,
			COALESCE(ANY_VALUE(l.currency), '') as currency,
			COALESCE(ANY_VALUE(l.debit_scale), 2) as scale
		FROM accounts a
		LEFT JOIN (%s) l ON a.id = l.account_id
		WHERE a.org_id = ?
		GROUP BY a.id, a.code, a.name, a.type, a.parent_id
		ORDER BY a.code;
	`, subQuery)
	args = append(args, orgID)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		log.Printf("GetIncomeStatement query error: %v", err)
		return nil, status.Error(codes.Internal, "failed to query database")
	}
	defer rows.Close()

	var balances []domain.AccountBalance
	for rows.Next() {
		var accountID, code, name string
		var accType int
		var parentID sql.NullString
		var totalDebit, totalCredit int64
		var currency string
		var scale int32

		if err := rows.Scan(&accountID, &code, &name, &accType, &parentID, &totalDebit, &totalCredit, &currency, &scale); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to scan row: %v", err)
		}

		balances = append(balances, domain.AccountBalance{
			AccountID:    accountID,
			Code:         code,
			Name:         name,
			Type:         pb.AccountType(accType),
			ParentID:     parentID.String,
			DirectDebit:  totalDebit,
			DirectCredit: totalCredit,
			Currency:     currency,
			Scale:        scale,
		})
	}

	report, err := s.rollupEngine.BuildIncomeStatement(balances)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	return &pb.GetIncomeStatementResponse{Report: report}, nil
}
