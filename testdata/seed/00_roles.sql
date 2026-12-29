-- Local isolated parity database role only; never apply outside Compose testdata.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'bflow_go_rw') THEN
        CREATE ROLE bflow_go_rw LOGIN PASSWORD 'local-only';
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'bflow_go_ro') THEN
        CREATE ROLE bflow_go_ro LOGIN PASSWORD 'local-only';
    END IF;
END
$$;
