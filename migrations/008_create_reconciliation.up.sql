-- Migration 008: Create reconciliation runs and findings

CREATE TABLE reconciliation_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    status TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);

CREATE TABLE reconciliation_findings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id UUID NOT NULL,
    account_id UUID,
    asset_id UUID,
    finding_type TEXT NOT NULL,
    details JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT reconciliation_findings_run_fk
        FOREIGN KEY (run_id)
        REFERENCES reconciliation_runs(id),
    CONSTRAINT reconciliation_findings_account_fk
        FOREIGN KEY (account_id)
        REFERENCES accounts(id),
    CONSTRAINT reconciliation_findings_asset_fk
        FOREIGN KEY (asset_id)
        REFERENCES assets(id)
);
