package db

// withoutJit leaves the caller's next read with its original setting.
func (self *transaction) withoutJit(read func() error) error {
	var previous string
	if err := self.tx.Raw(`SELECT current_setting('jit')`).Scan(&previous).Error; err != nil {
		return err
	}
	if previous == "off" {
		return read()
	}
	var configured string
	if err := self.tx.Raw(`SELECT set_config('jit', 'off', true)`).Scan(&configured).Error; err != nil {
		return err
	}
	if err := read(); err != nil {
		// A failed read rolls the outer transaction back, restoring SET LOCAL.
		return err
	}
	return self.tx.Raw(`SELECT set_config('jit', ?, true)`, previous).Scan(&configured).Error
}
