package main

import (
	"context"
	"testing"
)

//nolint:funlen,gocognit,gocyclo // This test asserts the complete role/table privilege matrix from one catalog snapshot.
func TestWriteRoleHasOnlyRequiredTablePrivileges(t *testing.T) {
	config, ready := writeParityConfigFromEnv(t)
	if !ready || config.writeAdminDB == "" {
		t.Skip("isolated admin database URL is required to inspect write-role grants")
	}
	ctx := context.Background()
	admin := openWriteParityPool(t, ctx, config.writeAdminDB)
	rows, err := admin.Query(ctx, `SELECT table_name, privilege_type
		FROM information_schema.role_table_grants
		WHERE grantee='bflow_go_rw' AND table_schema='public'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]map[string]bool{}
	for rows.Next() {
		var table, privilege string
		if err := rows.Scan(&table, &privilege); err != nil {
			t.Fatal(err)
		}
		if got[table] == nil {
			got[table] = map[string]bool{}
		}
		got[table][privilege] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"categories":                 {"SELECT", "INSERT"},
		"stored_files":               {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"wallet_invitations":         {"SELECT", "INSERT", "UPDATE"},
		"receipt_uploads":            {"SELECT", "INSERT", "UPDATE"},
		"budgets":                    {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"wallets":                    {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"wallet_users":               {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"expenses":                   {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"incomes":                    {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"transfer":                   {"SELECT", "INSERT"},
		"recurring_transactions":     {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"notifications":              {"SELECT", "INSERT", "UPDATE"},
		"notification_device_tokens": {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"audit_records":              {"INSERT"},
		"idempotency_keys":           {"SELECT", "INSERT", "DELETE"},
		"shedlock":                   {"SELECT", "INSERT", "UPDATE"},
		"users":                      {"SELECT", "INSERT", "UPDATE"},
		"user_roles":                 {"SELECT", "INSERT"},
		"subscriptions":              {"SELECT", "INSERT", "UPDATE"},
		"processed_payment_events":   {"SELECT", "INSERT"},
		"subscription_reminder_jobs": {"SELECT", "INSERT", "UPDATE"},
		"gmail_auto_sync_jobs":       {"SELECT", "INSERT", "UPDATE"},
		"gmail_imports":              {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"gmail_integrations":         {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"gmail_oauth_states":         {"SELECT", "INSERT", "UPDATE", "DELETE"},
		"plans":                      {"SELECT"},
		"plan_features":              {"SELECT"},
		"features":                   {"SELECT"},
	}
	if len(got) != len(want) {
		t.Fatalf("write role has table grants for %d tables, want %d: %#v", len(got), len(want), got)
	}
	for table, privileges := range want {
		if len(got[table]) != len(privileges) {
			t.Fatalf("%s privileges=%v, want %v", table, got[table], privileges)
		}
		for _, privilege := range privileges {
			if !got[table][privilege] {
				t.Errorf("missing %s on %s", privilege, table)
			}
		}
	}
	var schemaUsage, schemaCreate, isSuperuser, canCreateRole, canCreateDB, canReplicate, bypassRLS bool
	if err := admin.QueryRow(ctx, `SELECT has_schema_privilege('bflow_go_rw','public','USAGE'),
		has_schema_privilege('bflow_go_rw','public','CREATE'),
		rolsuper,rolcreaterole,rolcreatedb,rolreplication,rolbypassrls
		FROM pg_roles WHERE rolname='bflow_go_rw'`).Scan(
		&schemaUsage, &schemaCreate, &isSuperuser, &canCreateRole, &canCreateDB, &canReplicate, &bypassRLS); err != nil {
		t.Fatal(err)
	}
	if !schemaUsage || schemaCreate || isSuperuser || canCreateRole || canCreateDB || canReplicate || bypassRLS {
		t.Fatalf("write role schema/role flags = usage:%v create:%v super:%v create-role:%v create-db:%v replication:%v bypass-rls:%v",
			schemaUsage, schemaCreate, isSuperuser, canCreateRole, canCreateDB, canReplicate, bypassRLS)
	}
	var sequenceGrants int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM pg_class c
		JOIN pg_namespace n ON n.oid=c.relnamespace
		CROSS JOIN (VALUES ('USAGE'),('SELECT'),('UPDATE')) p(privilege)
		WHERE n.nspname='public' AND c.relkind='S'
		AND has_sequence_privilege('bflow_go_rw',c.oid,p.privilege)`).Scan(&sequenceGrants); err != nil {
		t.Fatal(err)
	}
	if sequenceGrants != 0 {
		t.Fatalf("write role has %d sequence privileges, want none", sequenceGrants)
	}
}
