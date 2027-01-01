-- The last number that each series has given away. A series is a year, as in
-- MS-2027-000001. The whole point of this table is that its rows get locked.
CREATE TABLE statement_numbers (
    series text   PRIMARY KEY,
    last   bigint NOT NULL CHECK (last > 0)
);
