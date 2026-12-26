-- Which messages each listener has handled. A message that comes a second time finds
-- its id here.
CREATE TABLE inbox (
    listener   text        NOT NULL, -- each of them handles every message once
    message_id text        NOT NULL,
    began_at   timestamptz NOT NULL DEFAULT now(),
    done_at    timestamptz,          -- NULL: somebody began, and nobody knows the end
    PRIMARY KEY (listener, message_id)
);
