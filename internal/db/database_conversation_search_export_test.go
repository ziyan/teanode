package db

// MessageRowsReadForTest counts rows fetched by this transaction, including index lookups.
func MessageRowsReadForTest(tx Transaction) (int64, error) {
	var rowCount int64
	err := tx.(*transaction).tx.Raw(`SELECT seq_tup_read + idx_tup_fetch
		FROM pg_stat_xact_user_tables WHERE relid = 'agent_message'::regclass`).Row().Scan(&rowCount)
	return rowCount, err
}
