package postgres

import "context"

// schemaSQL holds the complete DDL applied on startup for the initial core version.
const schemaSQL = `
CREATE TABLE IF NOT EXISTS users (
	id BIGSERIAL PRIMARY KEY,
	phone TEXT UNIQUE,
	email TEXT UNIQUE,
	role TEXT NOT NULL,
	password_hash TEXT,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS items (
	id BIGSERIAL PRIMARY KEY,
	record_no TEXT UNIQUE NOT NULL,
	type TEXT NOT NULL,
	title TEXT NOT NULL,
	description TEXT NOT NULL,
	category TEXT NOT NULL,
	location TEXT NOT NULL,
	event_time TIMESTAMPTZ NOT NULL,
	contact TEXT NOT NULL,
	status TEXT NOT NULL,
	publisher_id BIGINT NOT NULL REFERENCES users(id),
	image_url TEXT,
	version INT NOT NULL DEFAULT 0,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_items_type ON items(type);
CREATE INDEX IF NOT EXISTS idx_items_category ON items(category);
CREATE INDEX IF NOT EXISTS idx_items_status ON items(status);
CREATE INDEX IF NOT EXISTS idx_items_event_time ON items(event_time);
CREATE INDEX IF NOT EXISTS idx_items_location ON items(location);

CREATE TABLE IF NOT EXISTS claim_applications (
	id BIGSERIAL PRIMARY KEY,
	item_id BIGINT NOT NULL REFERENCES items(id),
	applicant_id BIGINT NOT NULL REFERENCES users(id),
	contact TEXT NOT NULL,
	description TEXT NOT NULL,
	status TEXT NOT NULL,
	review_comment TEXT,
	reviewed_by BIGINT,
	reviewed_at TIMESTAMPTZ,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_claims_item ON claim_applications(item_id);
CREATE INDEX IF NOT EXISTS idx_claims_applicant ON claim_applications(applicant_id);

CREATE TABLE IF NOT EXISTS status_change_logs (
	id BIGSERIAL PRIMARY KEY,
	item_id BIGINT NOT NULL REFERENCES items(id),
	from_status TEXT NOT NULL,
	to_status TEXT NOT NULL,
	operator_id BIGINT NOT NULL,
	operator_role TEXT NOT NULL,
	reason TEXT,
	result TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_logs_item ON status_change_logs(item_id);
CREATE INDEX IF NOT EXISTS idx_logs_operator ON status_change_logs(operator_id);

CREATE TABLE IF NOT EXISTS notifications (
	id BIGSERIAL PRIMARY KEY,
	user_id BIGINT NOT NULL REFERENCES users(id),
	item_id BIGINT REFERENCES items(id),
	type TEXT NOT NULL,
	title TEXT NOT NULL,
	body TEXT NOT NULL,
	read BOOLEAN NOT NULL DEFAULT false,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_notifications_user ON notifications(user_id, read);

CREATE TABLE IF NOT EXISTS outbox_messages (
	id BIGSERIAL PRIMARY KEY,
	event_type TEXT NOT NULL,
	payload TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'PENDING',
	attempts INT NOT NULL DEFAULT 0,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	sent_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_outbox_status ON outbox_messages(status, created_at);

CREATE TABLE IF NOT EXISTS attachments (
	id BIGSERIAL PRIMARY KEY,
	item_id BIGINT NOT NULL REFERENCES items(id),
	object_key TEXT NOT NULL,
	url TEXT NOT NULL,
	mime_type TEXT NOT NULL,
	size BIGINT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_attachments_item ON attachments(item_id);

CREATE TABLE IF NOT EXISTS claim_materials (
	id BIGSERIAL PRIMARY KEY,
	claim_id BIGINT NOT NULL REFERENCES claim_applications(id),
	content TEXT NOT NULL,
	object_key TEXT,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_claim_materials_claim ON claim_materials(claim_id);
`

// Migrate applies the schema in an idempotent manner.
func (p *Pool) Migrate(ctx context.Context) error {
	_, err := p.Exec(ctx, schemaSQL)
	return err
}
