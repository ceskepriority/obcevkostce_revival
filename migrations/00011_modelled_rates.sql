-- Modelled rates: an estimate of each obec's underlying rate of demographic
-- events (births, deaths, moves), which small obce cannot show directly
-- because a few events swing their observed rate. See ingest/model/.
--
-- Estimates are derived data, never mixed into observation: each one belongs
-- to a model run, which records the code version, the parameters and the data
-- it was computed from. `python -m ingest model run` writes a complete run;
-- the web app reads the latest one through current_modelled_rate.

-- +goose Up
CREATE TABLE model_run (
    model_run_id   INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    model          TEXT        NOT NULL,     -- e.g. 'gamma_poisson'
    params         JSONB       NOT NULL,     -- prior, window, dispersion, interval level, series
    loading_code   TEXT        NOT NULL,     -- path of the code that computed the run
    code_version   TEXT        NOT NULL CHECK (code_version ~ '^[0-9a-f]{7,64}$'),
    max_release_id INTEGER     NOT NULL REFERENCES release (release_id), -- inputs: current_observation as of this release
    run_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    notes          TEXT
);

-- Fitted once per series and window from all obce; kept so that every
-- estimate can be explained ("k person-years of comparable obce").
CREATE TABLE model_hyperparameter (
    model_run_id INTEGER   NOT NULL REFERENCES model_run (model_run_id) ON DELETE CASCADE,
    series_key   INTEGER   NOT NULL REFERENCES series (series_key),
    period       DATERANGE NOT NULL,   -- the pooled window
    phi          NUMERIC   NOT NULL,   -- extra-Poisson dispersion of the counts (1 = Poisson)
    cv2          NUMERIC   NOT NULL,   -- relative variance of true rates around the prior
    n_obce       INTEGER   NOT NULL,
    PRIMARY KEY (model_run_id, series_key, period)
);

CREATE TABLE modelled_rate (
    model_run_id    INTEGER   NOT NULL REFERENCES model_run (model_run_id) ON DELETE CASCADE,
    series_key      INTEGER   NOT NULL REFERENCES series (series_key), -- the event series
    municipality_id INTEGER   NOT NULL REFERENCES municipality (municipality_id),
    period          DATERANGE NOT NULL,   -- the pooled window, e.g. [2023-01-01, 2026-01-01)
    events          REAL      NOT NULL,   -- events in the window
    exposure        REAL      NOT NULL,   -- person-years in the window
    prior_rate      REAL      NOT NULL,   -- rate of comparable obce, per person-year
    prior_weight    REAL      NOT NULL,   -- k: person-years the prior counts for
    rate            REAL      NOT NULL,   -- estimate (posterior mean), per person-year
    rate_lo         REAL      NOT NULL,   -- interval (level in model_run.params)
    rate_hi         REAL      NOT NULL,
    post_shape      REAL      NOT NULL,   -- posterior Gamma(shape, rate): for sums and differences
    post_rate       REAL      NOT NULL,
    PRIMARY KEY (model_run_id, series_key, municipality_id, period)
);
CREATE INDEX modelled_rate_lookup ON modelled_rate (model_run_id, municipality_id);

-- The latest run of each model.
CREATE VIEW current_modelled_rate AS
SELECT r.model, m.*
FROM (SELECT model, max(model_run_id) AS model_run_id FROM model_run GROUP BY model) r
JOIN modelled_rate m USING (model_run_id);

GRANT SELECT, INSERT, DELETE ON model_run, model_hyperparameter, modelled_rate TO ovk_writer;
GRANT SELECT ON current_modelled_rate TO ovk_writer;

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ovk_web') THEN
        GRANT SELECT ON model_run, model_hyperparameter, modelled_rate, current_modelled_rate TO ovk_web;
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP VIEW current_modelled_rate;
DROP TABLE modelled_rate;
DROP TABLE model_hyperparameter;
DROP TABLE model_run;
