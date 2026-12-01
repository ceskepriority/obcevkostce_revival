package obce

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"obcevkostce/web/dash"
)

// Model is the latest run of the rate model (ingest/model); nil if there is none.
type Model struct {
	RunID int
	Info  dash.ModelInfo
}

// noModel: the model tables do not exist yet (migration 00011 not applied).
func noModel(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "42P01" || pg.Code == "42501")
}

// LatestModel returns the current model run, or nil when there is none.
func LatestModel(ctx context.Context, db *pgxpool.Pool) (*Model, error) {
	var m Model
	var level float64
	err := db.QueryRow(ctx, `
		SELECT model_run_id, (params->>'window')::int, (params->>'interval_level')::float8
		FROM model_run WHERE model = 'gamma_poisson' ORDER BY model_run_id DESC LIMIT 1`).
		Scan(&m.RunID, &m.Info.Window, &level)
	if noModel(err) || errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.Info.Level = level
	m.Info.Prior = "obce stejné velikosti, upravené podle toho, jak se od nich liší celé SO ORP"
	return &m, nil
}

// ModelRows: the modelled rates of the given obce in run `run`, by obec.
func ModelRows(ctx context.Context, db *pgxpool.Pool, run int, ids []int) (map[int][]dash.ModelRow, error) {
	rows, err := db.Query(ctx, `
		SELECT m.municipality_id, s.indicator_id, s.breakdown, extract(year FROM upper(m.period))::int - 1,
		       m.events, m.exposure, m.prior_rate, m.prior_weight, m.rate, m.rate_lo, m.rate_hi,
		       m.post_shape, m.post_rate
		FROM modelled_rate m JOIN series s USING (series_key)
		WHERE m.model_run_id = $1 AND m.municipality_id = ANY($2)`, run, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int][]dash.ModelRow{}
	for rows.Next() {
		var id int
		var r dash.ModelRow
		var br map[string]any
		var f [9]float32
		if err := rows.Scan(&id, &r.Indicator, &br, &r.Year,
			&f[0], &f[1], &f[2], &f[3], &f[4], &f[5], &f[6], &f[7], &f[8]); err != nil {
			return nil, err
		}
		r.Events, r.Exposure, r.Prior, r.K = float64(f[0]), float64(f[1]), float64(f[2]), float64(f[3])
		r.Rate, r.Lo, r.Hi, r.Shape, r.PostRate = float64(f[4]), float64(f[5]), float64(f[6]), float64(f[7]), float64(f[8])
		r.Breakdown = make(map[string]string, len(br))
		for k, v := range br {
			r.Breakdown[k] = fmt.Sprint(v)
		}
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

// PeerRates: one modelled series of the members of a group in the window ending
// in `year` (e.g. every obec of the same size band), for ranks.
func PeerRates(ctx context.Context, db *pgxpool.Pool, run int, groupID, indicator string, year int) (map[int]float64, error) {
	rows, err := db.Query(ctx, `
		SELECT m.municipality_id, m.rate
		FROM modelled_rate m
		JOIN series s USING (series_key)
		JOIN municipality_group_member g ON g.municipality_id = m.municipality_id AND g.group_id = $2
		WHERE m.model_run_id = $1 AND s.indicator_id = $3 AND s.breakdown = '{}'
		  AND upper(m.period) = make_date($4 + 1, 1, 1)`, run, groupID, indicator, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]float64{}
	for rows.Next() {
		var id int
		var v float32
		if err := rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		out[id] = float64(v)
	}
	return out, rows.Err()
}
