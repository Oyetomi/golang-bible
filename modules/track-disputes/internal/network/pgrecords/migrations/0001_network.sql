-- Records of evidence passed on to the card network, owned by internal/network.
CREATE TABLE network_passed_on (
    case_ref text        NOT NULL,
    round    smallint    NOT NULL CHECK (round IN (1, 2)),
    at       timestamptz NOT NULL,
    receipt  text        NOT NULL DEFAULT '',
    PRIMARY KEY (case_ref, round)
);
