package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

type forecastTxBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

type forecastTransactionError struct{ cause error }

func (e forecastTransactionError) Error() string { return "forecast: database transaction failed" }
func (e forecastTransactionError) Unwrap() error { return e.cause }

func beginForecastTx(ctx context.Context, db generated.DBTX) (pgx.Tx, error) {
	beginner, ok := db.(forecastTxBeginner)
	if !ok {
		return nil, forecastTransactionError{cause: errors.New("database handle cannot begin a transaction")}
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, forecastTransactionError{cause: err}
	}
	return tx, nil
}
