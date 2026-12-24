package wallets

import (
	"context"
	"fmt"
)

const recordWalletAuditSQL = `INSERT INTO audit_records (id,user_id,actor_type,source,http_method,path,resource_type,http_status,result,created_at) VALUES (gen_random_uuid(),$1::uuid,'USER','WEB',$2,$3,'WALLETS',$4,$5,now())`

func (repository *postgresWriteRepository) RecordAudit(ctx context.Context, userID, method, path string, status int) error {
	result := "SUCCESS"
	if status >= 400 {
		result = "FAILURE"
	}
	if _, err := repository.database.Exec(ctx, recordWalletAuditSQL, userID, method, path, status, result); err != nil {
		return fmt.Errorf("write wallet audit record: %w", err)
	}
	return nil
}
