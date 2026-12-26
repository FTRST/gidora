CREATE TABLE filters (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner       text NOT NULL REFERENCES users ON DELETE CASCADE,
    name        varchar(255) NOT NULL,
    description text NOT NULL DEFAULT '',
    jql         text NOT NULL DEFAULT '',
    favourite   boolean NOT NULL DEFAULT false
);
CREATE UNIQUE INDEX filters_owner_name ON filters (owner, lower(name));
