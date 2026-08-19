package database

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestNewCreatesPoolWithoutConnecting(t *testing.T) {
	checker, err := New(context.Background(), "postgres://saefora:development-only@127.0.0.1:1/saefora?sslmode=disable", 1)
	if err != nil {
		t.Fatalf("create checker without PostgreSQL: %v", err)
	}
	defer checker.Close()
}

func TestNewDoesNotConnectWhenURLSetsPoolMinimumConnections(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for unexpected PostgreSQL connection: %v", err)
	}
	defer listener.Close()

	connected := make(chan struct{}, 1)
	go func() {
		connection, err := listener.Accept()
		if err == nil {
			connection.Close()
			connected <- struct{}{}
		}
	}()

	checker, err := New(
		context.Background(),
		fmt.Sprintf("postgres://saefora:development-only@%s/saefora?sslmode=disable&pool_min_conns=1", listener.Addr()),
		1,
	)
	if err != nil {
		t.Fatalf("create checker without PostgreSQL: %v", err)
	}
	defer checker.Close()

	select {
	case <-connected:
		t.Fatal("checker construction connected to PostgreSQL")
	case <-time.After(500 * time.Millisecond):
	}
}

func TestCheckerReadyRequiresExactCurrentGooseVersion(t *testing.T) {
	tests := map[string]struct {
		row             pgx.Row
		expectedVersion int64
		wantErr         bool
	}{
		"matches current applied version": {
			row:             row{version: 1},
			expectedVersion: 1,
		},
		"database failure": {
			row:             row{err: errors.New("database unavailable")},
			expectedVersion: 1,
			wantErr:         true,
		},
		"database is behind": {
			row:             row{version: 1},
			expectedVersion: 2,
			wantErr:         true,
		},
		"database is ahead": {
			row:             row{version: 2},
			expectedVersion: 1,
			wantErr:         true,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			checker := newChecker(pool{row: test.row}, test.expectedVersion)

			err := checker.Ready(context.Background())
			if (err != nil) != test.wantErr {
				t.Fatalf("Ready() error = %v, want error=%t", err, test.wantErr)
			}
		})
	}
}

type pool struct {
	row pgx.Row
}

func (p pool) QueryRow(context.Context, string, ...any) pgx.Row {
	return p.row
}

type row struct {
	version int64
	err     error
}

func (r row) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*dest[0].(*int64) = r.version
	return nil
}
