-- +goose Up
CREATE TABLE users (
    chat_id              INTEGER PRIMARY KEY,
    timezone             TEXT    NOT NULL,
    default_lead_minutes INTEGER NOT NULL,
    delivery_status      TEXT    NOT NULL DEFAULT 'ok',
    created_at           TEXT    NOT NULL,
    updated_at           TEXT    NOT NULL
);

CREATE TABLE medications (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    chat_id      INTEGER NOT NULL REFERENCES users(chat_id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    note         TEXT    NOT NULL DEFAULT '',
    day_pattern  TEXT    NOT NULL,
    weekday_mask INTEGER NOT NULL DEFAULT 0,
    start_date   TEXT,
    end_date     TEXT,
    custom_leads TEXT    NOT NULL DEFAULT '[]',
    status       TEXT    NOT NULL,
    created_at   TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL
);
CREATE INDEX idx_medications_chat_status ON medications(chat_id, status);

CREATE TABLE medication_times (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    medication_id INTEGER NOT NULL REFERENCES medications(id) ON DELETE CASCADE,
    position      INTEGER NOT NULL,
    clock         TEXT    NOT NULL,
    dose          TEXT    NOT NULL DEFAULT '',
    UNIQUE(medication_id, position)
);

CREATE TABLE intakes (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    chat_id          INTEGER NOT NULL REFERENCES users(chat_id) ON DELETE CASCADE,
    medication_id    INTEGER NOT NULL REFERENCES medications(id) ON DELETE CASCADE,
    local_date       TEXT    NOT NULL,
    clock            TEXT    NOT NULL,
    dose             TEXT    NOT NULL DEFAULT '',
    scheduled_at     TEXT    NOT NULL,
    status           TEXT    NOT NULL,
    notified_at      TEXT,
    resolved_at      TEXT,
    missed_at        TEXT,
    missed_cutoff_at TEXT,
    created_at       TEXT    NOT NULL,
    UNIQUE(medication_id, local_date, clock)
);
CREATE INDEX idx_intakes_chat_date ON intakes(chat_id, local_date);
CREATE INDEX idx_intakes_cutoff ON intakes(missed_cutoff_at) WHERE status IN ('pending', 'notified');
CREATE INDEX idx_intakes_med_future ON intakes(medication_id, scheduled_at);

CREATE TABLE reminder_messages (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    chat_id             INTEGER NOT NULL REFERENCES users(chat_id) ON DELETE CASCADE,
    telegram_message_id INTEGER NOT NULL DEFAULT 0,
    kind                TEXT    NOT NULL,
    intake_clock        TEXT    NOT NULL,
    scheduled_at        TEXT    NOT NULL,
    lead_minutes        INTEGER NOT NULL,
    delivered_at        TEXT,
    created_at          TEXT    NOT NULL
);
CREATE UNIQUE INDEX idx_reminder_messages_tg
    ON reminder_messages(chat_id, telegram_message_id) WHERE telegram_message_id <> 0;

CREATE TABLE reminders (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    chat_id         INTEGER NOT NULL REFERENCES users(chat_id) ON DELETE CASCADE,
    intake_id       INTEGER NOT NULL REFERENCES intakes(id) ON DELETE CASCADE,
    kind            TEXT    NOT NULL,
    lead_minutes    INTEGER NOT NULL DEFAULT 0,
    repeat_index    INTEGER NOT NULL DEFAULT 0,
    fire_at         TEXT    NOT NULL,
    status          TEXT    NOT NULL,
    sent_at         TEXT,
    message_id      INTEGER REFERENCES reminder_messages(id) ON DELETE SET NULL,
    snooze_group_id INTEGER NOT NULL DEFAULT 0,
    created_at      TEXT    NOT NULL
);
CREATE UNIQUE INDEX idx_reminders_dedupe
    ON reminders(intake_id, kind, lead_minutes, repeat_index) WHERE kind <> 'snooze';
CREATE INDEX idx_reminders_due ON reminders(status, fire_at);
CREATE INDEX idx_reminders_intake ON reminders(intake_id, status);

CREATE TABLE reminder_message_items (
    message_id        INTEGER NOT NULL REFERENCES reminder_messages(id) ON DELETE CASCADE,
    intake_id         INTEGER NOT NULL REFERENCES intakes(id) ON DELETE CASCADE,
    position          INTEGER NOT NULL,
    med_name          TEXT    NOT NULL,
    dose              TEXT    NOT NULL DEFAULT '',
    note              TEXT    NOT NULL DEFAULT '',
    is_last_in_course INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY(message_id, intake_id)
);
CREATE INDEX idx_reminder_message_items_intake ON reminder_message_items(intake_id);

CREATE TABLE dialog_states (
    chat_id    INTEGER PRIMARY KEY REFERENCES users(chat_id) ON DELETE CASCADE,
    state      TEXT    NOT NULL,
    payload    TEXT    NOT NULL DEFAULT '',
    updated_at TEXT    NOT NULL
);

CREATE TABLE scheduler_state (
    id           INTEGER PRIMARY KEY CHECK(id = 1),
    last_tick_at TEXT    NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS scheduler_state;
DROP TABLE IF EXISTS dialog_states;
DROP TABLE IF EXISTS reminder_message_items;
DROP TABLE IF EXISTS reminders;
DROP TABLE IF EXISTS reminder_messages;
DROP TABLE IF EXISTS intakes;
DROP TABLE IF EXISTS medication_times;
DROP TABLE IF EXISTS medications;
DROP TABLE IF EXISTS users;
