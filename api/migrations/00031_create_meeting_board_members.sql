-- +goose Up
CREATE TABLE IF NOT EXISTS meeting_board_members (
    meeting_id uuid NOT NULL REFERENCES meetings (id),
    name text NOT NULL,
    seat text NOT NULL DEFAULT '',
    role text NOT NULL
        CONSTRAINT meeting_board_members_role_check CHECK (role IN ('chair', 'vice_chair', 'member', 'alternate', 'ex_officio')),
    voting boolean NOT NULL,
    present boolean,
    source text NOT NULL
        CONSTRAINT meeting_board_members_source_check CHECK (source <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (meeting_id, name)
);

-- +goose Down
-- squawk-ignore ban-drop-table
DROP TABLE IF EXISTS meeting_board_members;
