package service

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
)

// A database operator maps the external schema in this fixed, read-only view.
// Connection details are service configuration and never come from a request.
func (a *App) databaseSnapshot(parent context.Context, uri string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	endpoint, err := url.Parse(uri)
	if err != nil {
		return nil, errors.New("invalid source configuration")
	}
	local := a.Mode == "test" && (endpoint.Hostname() == "127.0.0.1" || endpoint.Hostname() == "localhost" || endpoint.Hostname() == "::1")
	if !local && endpoint.Query().Get("sslmode") != "verify-full" {
		return nil, errors.New("source database requires verified TLS")
	}
	unavailable := errors.New("source database unavailable")
	config, err := pgx.ParseConfig(uri)
	if err != nil {
		return nil, unavailable
	}
	config.RuntimeParams["default_transaction_read_only"] = "on"
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return nil, unavailable
	}
	defer conn.Close(ctx)
	rows, err := conn.Query(ctx, `select row_to_json(r) from public.kumari_register r order by r.code limit 1001`)
	if err != nil {
		return nil, unavailable
	}
	defer rows.Close()
	var buf bytes.Buffer
	buf.WriteByte('[')
	for rows.Next() {
		var row []byte
		if rows.Scan(&row) != nil {
			return nil, unavailable
		}
		if buf.Len() > 1 {
			buf.WriteByte(',')
		}
		if buf.Len()+len(row)+1 > 8<<20 {
			return nil, errors.New("source database export too large")
		}
		buf.Write(row)
	}
	if rows.Err() != nil {
		return nil, unavailable
	}
	buf.WriteByte(']')
	return buf.Bytes(), nil
}
