package transfers

import (
	"reflect"
	"strings"
	"testing"

	"github.com/diazzzdev/bflow-serverless/internal/platform/paging"
)

func TestTransferPageQueryBuildsScopedPageArguments(t *testing.T) {
	page := paging.Request{Number: 2, Size: 5}
	global := transferPageQuery("user-id", "", "", page)
	if !reflect.DeepEqual(global.pageArgs, []any{"user-id", 5, 10}) || !reflect.DeepEqual(global.countArgs, []any{"user-id"}) {
		t.Fatalf("global query args = %#v / %#v", global.pageArgs, global.countArgs)
	}
	wallet := transferPageQuery("user-id", "wallet-id", "", page)
	if !reflect.DeepEqual(wallet.pageArgs, []any{"user-id", "wallet-id", 5, 10}) || !reflect.DeepEqual(wallet.countArgs, []any{"user-id", "wallet-id"}) {
		t.Fatalf("wallet query args = %#v / %#v", wallet.pageArgs, wallet.countArgs)
	}
}

func TestTransferByIDQueryRequiresAuthenticatedOwner(t *testing.T) {
	if !strings.Contains(transferByIDSQL, "t.id=$1::uuid") || !strings.Contains(transferByIDSQL, "t.user_id=$2::uuid") {
		t.Fatalf("transfer detail query must scope by both id and owner: %s", transferByIDSQL)
	}
}
