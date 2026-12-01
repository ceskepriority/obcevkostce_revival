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

// PopRank: the obec's rank by population (1 = largest) among the obce of a group,
// and how many obce were ranked; both from the latest year of the data.
func PopRank(ctx context.Context, db *pgxpool.Pool, groupID string, id int) (rank, n int, err error) {
	err = db.QueryRow(ctx, `
		WITH p AS (
			SELECT c.municipality_id, c.value
			FROM current_observation c JOIN series s USING (series_key)
			WHERE s.series_id = 'czso.2406K' AND lower(c.period) = (
				SELECT max(lower(c2.period)) FROM current_observation c2 JOIN series s2 USING (series_key)
				WHERE s2.series_id = 'czso.2406K'))
		SELECT count(*) FILTER (WHERE p.value > (SELECT value FROM p WHERE municipality_id = $2))::int + 1,
		       count(*)::int
		FROM p JOIN municipality_group_member g USING (municipality_id)
		WHERE g.group_id = $1`, groupID, id).Scan(&rank, &n)
	return
}

// PopChangeRank: the obec's rank by the relative change of its population between the
// first and the last year of the data (1 = the largest growth) among the obce of a group,
// and how many obce were ranked; n = 0 when the obec itself has no change to rank.
func PopChangeRank(ctx context.Context, db *pgxpool.Pool, groupID string, id int) (rank, n int, err error) {
	err = db.QueryRow(ctx, `
		WITH p AS (
			SELECT c.municipality_id, lower(c.period) AS d, c.value
			FROM current_observation c JOIN series s USING (series_key)
			WHERE s.series_id = 'czso.2406K'),
		b AS (SELECT min(d) AS d0, max(d) AS d1 FROM p),
		ch AS (
			SELECT a.municipality_id, z.value / a.value - 1 AS r
			FROM p a JOIN p z USING (municipality_id), b
			WHERE a.d = b.d0 AND z.d = b.d1 AND a.value > 0),
		own AS (SELECT r FROM ch WHERE municipality_id = $2)
		SELECT count(*) FILTER (WHERE ch.r > (SELECT r FROM own))::int + 1,
		       CASE WHEN EXISTS (SELECT 1 FROM own) THEN count(*)::int ELSE 0 END
		FROM ch JOIN municipality_group_member g USING (municipality_id)
		WHERE g.group_id = $1`, groupID, id).Scan(&rank, &n)
	return
}
