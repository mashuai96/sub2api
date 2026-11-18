package repository

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/ent/setting"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *settingRepository) CompareAndSetVideoAdaptations(ctx context.Context, value, previous string) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if previous == "" {
		if err := tx.Setting.Create().SetKey(service.VideoAdaptationSetting).SetValue("").
			OnConflictColumns(setting.FieldKey).Ignore().Exec(ctx); err != nil {
			return err
		}
	}
	count, err := tx.Setting.Update().Where(setting.KeyEQ(service.VideoAdaptationSetting), setting.ValueEQ(previous)).
		SetValue(value).SetUpdatedAt(time.Now()).Save(ctx)
	if err != nil {
		return err
	}
	if count != 1 {
		return service.ErrVideoAdaptationConflict
	}
	return tx.Commit()
}
