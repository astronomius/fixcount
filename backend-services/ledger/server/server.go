package server

import (
	"context"
	"log"
	"os"

	"github.com/google/uuid"
	"github.com/mydungeon/self-accounting-microservices/backend-services/ledger/db"
	"github.com/mydungeon/self-accounting-microservices/backend-services/ledger/domain"
	"github.com/mydungeon/self-accounting-microservices/backend-services/libs/authinterceptor"
	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type LedgerServer struct {
	pb.UnimplementedLedgerServiceServer
	repo      db.LedgerRepository
	validator domain.LedgerValidator
	broker    StreamBroker
}

func NewLedgerServer(repo db.LedgerRepository, validator domain.LedgerValidator, broker StreamBroker) *LedgerServer {
	return &LedgerServer{
		repo:      repo,
		validator: validator,
		broker:    broker,
	}
}

func (s *LedgerServer) CreateJournalEntry(ctx context.Context, req *pb.CreateJournalEntryRequest) (*pb.CreateJournalEntryResponse, error) {
	if req.GetContext() == nil || req.GetEntry() == nil {
		return nil, status.Error(codes.InvalidArgument, "context and entry are required")
	}

	authenticatedOrgID, ok := authinterceptor.OrgIDFromContext(ctx)
	if !ok || authenticatedOrgID == "" {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated request")
	}
	if req.GetContext().GetOrgId() != authenticatedOrgID {
		return nil, status.Error(codes.PermissionDenied, "unauthorized tenant access")
	}

	entry := req.GetEntry()
	if entry.Id == "" {
		entry.Id = uuid.New().String()
	}
	entry.OrgId = req.GetContext().GetOrgId() // Enforce tenant organization ID on the entity

	err := s.validator.ValidateJournalEntry(ctx, req.GetContext(), entry)
	if err != nil {
		if err == domain.ErrOrgContextMismatch {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	err = s.repo.SaveJournalEntry(ctx, entry)
	if err != nil {
		log.Printf("CreateJournalEntry repository error: %v", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}

	log.Printf("Ledger: CreateJournalEntry ID=%s, Org=%s, memo=%s. Publishing to broker.", entry.Id, entry.OrgId, entry.Memo)
	// Publish to real-time broker
	s.broker.Publish(entry)

	return &pb.CreateJournalEntryResponse{Entry: entry}, nil
}

func (s *LedgerServer) WatchJournalEntries(req *pb.WatchJournalEntriesRequest, stream pb.LedgerService_WatchJournalEntriesServer) error {
	// Validate service token
	md, ok := metadata.FromIncomingContext(stream.Context())
	if !ok {
		return status.Error(codes.Unauthenticated, "missing request metadata")
	}
	tokens := md.Get("x-service-token")
	expectedToken := os.Getenv("SERVICE_TOKEN")
	if expectedToken == "" || len(tokens) == 0 || tokens[0] != expectedToken {
		return status.Error(codes.Unauthenticated, "invalid or missing service token")
	}

	if req.GetContext() == nil {
		return status.Error(codes.InvalidArgument, "context is required")
	}

	orgID := req.GetContext().GetOrgId()
	dbOrgID := orgID
	if dbOrgID == "" {
		dbOrgID = "system-bypass"
	}
	startingAfterID := req.GetStartingAfterId()

	log.Printf("Ledger: WatchJournalEntries registered subscriber for Org=%q, startingAfter=%q", orgID, startingAfterID)
	// 1. Subscribe to the real-time broker first to ensure we don't miss any concurrent commits.
	sub, cancel := s.broker.Subscribe(stream.Context(), orgID)
	defer cancel()

	sentIDs := make(map[string]bool)

	// 2. Catch up historical entries
	histChan, errChan, err := s.repo.StreamJournalEntries(stream.Context(), dbOrgID, startingAfterID)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to initiate historical stream: %v", err)
	}

	for histEntry := range histChan {
		if err := stream.Send(&pb.WatchJournalEntriesResponse{Entry: histEntry}); err != nil {
			return err
		}
		sentIDs[histEntry.Id] = true
	}

	// Check if there was any error during historical streaming
	select {
	case err := <-errChan:
		if err != nil {
			return status.Errorf(codes.Internal, "error streaming historical entries: %v", err)
		}
	default:
	}

	// 3. Stream real-time entries from the broker channel
	for {
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case <-sub.Overflow:
			return status.Error(codes.ResourceExhausted, "replication stream overflowed")
		case entry, ok := <-sub.Ch:
			if !ok {
				return nil
			}
			if sentIDs[entry.Id] {
				continue // Skip duplicates already sent during catch-up
			}
			if err := stream.Send(&pb.WatchJournalEntriesResponse{Entry: entry}); err != nil {
				return err
			}
			sentIDs[entry.Id] = true
		}
	}
}
