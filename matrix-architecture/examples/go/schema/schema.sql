CREATE TABLE items (
  id    text PRIMARY KEY,
  price integer NOT NULL CHECK (price >= 0),
  stock integer NOT NULL CHECK (stock >= 0)
);

CREATE TABLE orders (
  id       integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id  text NOT NULL,
  item_id  text NOT NULL REFERENCES items (id),
  quantity integer NOT NULL CHECK (quantity > 0),
  total    integer NOT NULL CHECK (total >= 0)
);

CREATE TABLE audit_logs (
  id         integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  capability text NOT NULL,
  actor_id   text NOT NULL,
  outcome    text NOT NULL
);
