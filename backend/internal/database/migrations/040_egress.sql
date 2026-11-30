-- Apps acessando fora (ADR da Fase 2): a trava, os sites proibidos pela TI
-- e o uso de sites que cada app fez.

-- Empresa que já tem apps começa com a trava desligada (só anota);
-- empresa nova (esquema vazio) começa com ela ligada.
ALTER TABLE security_settings
    ADD COLUMN IF NOT EXISTS egress_block BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS egress_test_new_sites TEXT NOT NULL DEFAULT 'wait'
        CHECK (egress_test_new_sites IN ('wait', 'pass'));
UPDATE security_settings SET egress_block = FALSE WHERE EXISTS (SELECT 1 FROM apps);

CREATE TABLE IF NOT EXISTS forbidden_sites (
    host     TEXT PRIMARY KEY,
    note     TEXT NOT NULL DEFAULT '',
    added_by BIGINT REFERENCES people(id) ON DELETE SET NULL,
    added_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Uma linha por app, site, porta, origem, dia e decisão.
CREATE TABLE IF NOT EXISTS app_site_use (
    app_id      BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    host        TEXT NOT NULL,
    port        INTEGER NOT NULL,
    origin      TEXT NOT NULL CHECK (origin IN ('servidor', 'teste', 'pc')),
    day         DATE NOT NULL,
    decision    TEXT NOT NULL,
    connections INTEGER NOT NULL DEFAULT 0,
    bytes_out   BIGINT NOT NULL DEFAULT 0,
    bytes_in    BIGINT NOT NULL DEFAULT 0,
    first_at    TIMESTAMPTZ NOT NULL,
    last_at     TIMESTAMPTZ NOT NULL,
    run_id      BIGINT,
    PRIMARY KEY (app_id, host, port, origin, day, decision)
);
CREATE INDEX IF NOT EXISTS app_site_use_day ON app_site_use (day);

-- Sites já vistos num pedido aprovado viram liberados.
INSERT INTO app_security (app_id, external_domains)
SELECT g.app_id, ARRAY(SELECT jsonb_array_elements_text(COALESCE(g.approved_risk->'domains', '[]')))
FROM app_governance g
WHERE g.ever_approved AND jsonb_typeof(COALESCE(g.approved_risk->'domains', '[]')) = 'array'
ON CONFLICT (app_id) DO UPDATE SET external_domains =
    ARRAY(SELECT DISTINCT unnest(app_security.external_domains || EXCLUDED.external_domains));

-- Por que um PC não anotou sites (proxy automático, proxy local que não
-- abriu); a última nota aparece no quadro de sites do app.
ALTER TABLE apps
    ADD COLUMN IF NOT EXISTS pc_sites_note TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS pc_sites_note_at TIMESTAMPTZ;
