package service

import infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"

// MS94SharedStateCoexistence is a release-local, immutable deployment boundary.
// MS.94 remains a running writer on the shared database/Redis. Remove this guard
// only in a separately validated coordinated upgrade, not through an admin
// setting, environment override, or test-only runtime bypass.
const MS94SharedStateCoexistence = true

var ErrMS94Coexistence = infraerrors.Conflict("MS94_COEXISTENCE_UPGRADE_REQUIRED",
	"This operation is temporarily unavailable while MS.94 remains a running shared-state writer; a coordinated upgrade is required")

func checkMS94SharedSettingWrites(updates map[string]string) error {
	if MS94SharedStateCoexistence && updates[SettingKeyAPIKeyGroupFailoverEnabled] == "true" {
		return ErrMS94Coexistence
	}
	return nil
}
