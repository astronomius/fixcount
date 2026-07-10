package domain

import (
	"context"
	"testing"

	pb "github.com/mydungeon/self-accounting-microservices/proto/accounting/v1"
)

func TestSeedDefaultAccounts(t *testing.T) {
	repo := newMockRepository()
	seeder := NewAccountSeeder(repo)
	ctx := context.Background()

	orgCtx := &pb.OrgContext{OrgId: "tenant-seed-1"}

	// First call - should seed 13 accounts
	seeded, err := seeder.SeedDefaultAccounts(ctx, orgCtx)
	if err != nil {
		t.Fatalf("expected no error seeding default accounts, got %v", err)
	}

	if len(seeded) != 13 {
		t.Fatalf("expected exactly 13 accounts, got %d", len(seeded))
	}

	// Verify they all belong to tenant-seed-1
	for _, acc := range seeded {
		if acc.OrgId != "tenant-seed-1" {
			t.Errorf("expected account %s to belong to tenant-seed-1, got %s", acc.Code, acc.OrgId)
		}
	}

	// Second call - should return the same 13 accounts and not create duplicates
	seeded2, err := seeder.SeedDefaultAccounts(ctx, orgCtx)
	if err != nil {
		t.Fatalf("expected no error on second seeding call, got %v", err)
	}

	if len(seeded2) != 13 {
		t.Fatalf("expected exactly 13 accounts on second call, got %d", len(seeded2))
	}

	// Verify repository has only 13 accounts in total
	allAccs, err := repo.ListAccounts(ctx, "tenant-seed-1", pb.AccountType_ACCOUNT_TYPE_UNSPECIFIED)
	if err != nil {
		t.Fatalf("expected no error listing accounts, got %v", err)
	}
	if len(allAccs) != 13 {
		t.Fatalf("expected repository to have exactly 13 accounts, got %d", len(allAccs))
	}
}
