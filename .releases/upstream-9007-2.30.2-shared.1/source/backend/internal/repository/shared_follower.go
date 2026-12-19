package repository

import (
    "context"
    "crypto/sha256"
    "database/sql"
    "errors"
    "fmt"
    "sort"
)

// The shared follower uses an audited legacy journal, not a fresh upstream install.
// Any missing, modified or newly applied MS migration requires another review.
func checkSharedFollower(ctx context.Context, db *sql.DB) error {
    if db==nil {return errors.New("nil shared database")}
    tx,err:=db.BeginTx(ctx,&sql.TxOptions{ReadOnly:true})
    if err!=nil{return err};defer tx.Rollback()
    var ok bool
    if err=tx.QueryRowContext(ctx, "SELECT current_schema()='upstream9007' AND pg_try_advisory_xact_lock_shared($1)", migrationsAdvisoryLockID).Scan(&ok);err!=nil||!ok{return errors.New("missing follower extension or a migration is in progress")}
    rows,err:=tx.QueryContext(ctx,"SELECT filename, checksum FROM public.schema_migrations")
    if err!=nil{return err}
    var list []string
    for rows.Next(){var n,h string;if err=rows.Scan(&n,&h);err!=nil{rows.Close();return err};list=append(list,n+":"+h+"\n")}
    rows.Close();if err=rows.Err();err!=nil{return err}
    sort.Strings(list);sum:=sha256.New();for _,row:=range list{sum.Write([]byte(row))}
    if len(list)!=539 || fmt.Sprintf("%x",sum.Sum(nil))!="adff65ad425440abdaf1461c914e930eaf63b2cfbd9992a2fb45c78a5d679193"{return errors.New("unreviewed shared migration history")}
    for _,q:=range []string{
        "SELECT id FROM public.accounts LIMIT 0", "SELECT id FROM public.api_keys LIMIT 0",
        "SELECT id FROM public.users LIMIT 0", "SELECT id FROM public.video_task_history LIMIT 0",
        "SELECT show_in_header FROM public.announcements LIMIT 0", "SELECT paused_by_owner FROM public.teams LIMIT 0",
        "SELECT quota_period,allowed_group_ids FROM public.team_members LIMIT 0",
        "SELECT delivery_status FROM public.team_invitations LIMIT 0",
        "SELECT funding_state,reserved_amount,origin_turn FROM public.personal_transfer_leases LIMIT 0",
        "SELECT team_current_month()", "SELECT revision FROM upstream9007.global_price_catalog LIMIT 0",
        "SELECT id FROM upstream9007.team_access_requests LIMIT 0", "SELECT task_uuid FROM upstream9007.video_precharges LIMIT 0",
        "SELECT trade_no FROM upstream9007.catfk_orders LIMIT 0", "SELECT id FROM upstream9007.personal_transfer_reviews LIMIT 0",
        "SELECT user_id FROM upstream9007.team_deposit_windows LIMIT 0", "SELECT id FROM upstream9007.team_activity LIMIT 0",
        "SELECT user_id FROM upstream9007.team_invitation_acceptances LIMIT 0", "SELECT revision FROM upstream9007.global_price_catalog_audit LIMIT 0",
    }{if _,err=tx.ExecContext(ctx,q);err!=nil{return fmt.Errorf("shared schema: %w",err)}}
    return tx.Commit()
}
