package postgres

import "context"

// TryToWrite only exists for tests. It uses the transaction where everything is read.
func (s *Source) TryToWrite(ctx context.Context) error {
	_, err := s.tx.Exec(ctx, "DELETE FROM people")
	return err
}
