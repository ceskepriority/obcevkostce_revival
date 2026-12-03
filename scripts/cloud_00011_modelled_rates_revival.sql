-- Copy of migrations/00011_modelled_rates.sql for the cloud database, where every
-- table lives in the schema "revival". Not a goose migration: run it once by hand,
--   psql "$CLOUD_DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/cloud_00011_modelled_rates_revival.sql
-- It needs revival.release, revival.series and revival.municipality to exist
-- (migrations 1–10). It runs in one transaction: on any error nothing is created.
-- Grants are given only to the roles that exist there.
--
-- Modelled rates: an estimate of each obec's underlying rate of demographic
-- events (births, deaths, moves), which small obce cannot show directly
-- because a few events swing their observed rate. See ingest/model/.

BEGIN;
SET LOCAL search_path = revival, pg_temp;

CREATE TABLE revival.model_run (
    model_run_id   INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    model          TEXT        NOT NULL,     -- e.g. 'gamma_poisson'
    params         JSONB       NOT NULL,     -- prior, window, dispersion, interval level, series
    loading_code   TEXT        NOT NULL,     -- path of the code that computed the run
    code_version   TEXT        NOT NULL CHECK (code_version ~ '^[0-9a-f]{7,64}$'),
    max_release_id INTEGER     NOT NULL REFERENCES revival.release (release_id), -- inputs: current_observation as of this release
    run_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    notes          TEXT
);

-- Fitted once per series and window from all obce; kept so that every
-- estimate can be explained ("k person-years of comparable obce").
CREATE TABLE revival.model_hyperparameter (
    model_run_id INTEGER   NOT NULL REFERENCES revival.model_run (model_run_id) ON DELETE CASCADE,
    series_key   INTEGER   NOT NULL REFERENCES revival.series (series_key),
    period       DATERANGE NOT NULL,   -- the pooled window
    phi          NUMERIC   NOT NULL,   -- extra-Poisson dispersion of the counts (1 = Poisson)
    cv2          NUMERIC   NOT NULL,   -- relative variance of true rates around the prior
    n_obce       INTEGER   NOT NULL,
    PRIMARY KEY (model_run_id, series_key, period)
);

CREATE TABLE revival.modelled_rate (
    model_run_id    INTEGER   NOT NULL REFERENCES revival.model_run (model_run_id) ON DELETE CASCADE,
    series_key      INTEGER   NOT NULL REFERENCES revival.series (series_key), -- the event series
    municipality_id INTEGER   NOT NULL REFERENCES revival.municipality (municipality_id),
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
CREATE INDEX modelled_rate_lookup ON revival.modelled_rate (model_run_id, municipality_id);

-- The latest run of each model.
CREATE VIEW revival.current_modelled_rate AS
SELECT r.model, m.*
FROM (SELECT model, max(model_run_id) AS model_run_id FROM revival.model_run GROUP BY model) r
JOIN revival.modelled_rate m USING (model_run_id);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ovk_writer') THEN
        GRANT SELECT, INSERT, DELETE ON revival.model_run, revival.model_hyperparameter,
            revival.modelled_rate TO ovk_writer;
        GRANT SELECT ON revival.current_modelled_rate TO ovk_writer;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ovk_web') THEN
        GRANT SELECT ON revival.model_run, revival.model_hyperparameter, revival.modelled_rate,
            revival.current_modelled_rate TO ovk_web;
    END IF;
END;
$$;

COMMIT;

-- To undo (run by hand):
-- BEGIN;
-- DROP VIEW revival.current_modelled_rate;
-- DROP TABLE revival.modelled_rate;
-- DROP TABLE revival.model_hyperparameter;
-- DROP TABLE revival.model_run;
-- COMMIT;
