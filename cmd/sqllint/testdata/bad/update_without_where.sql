-- UPDATE tanpa WHERE baik di level atas maupun di dalam WithClause harus ditolak.
/* komentar multi-baris
   sebelum statement */
UPDATE orders.orders AS o
SET status = 'cancelled';

WITH Mutated AS (
    UPDATE orders.orders AS o
    SET revision = o.revision + 1
    RETURNING o.id
)
SELECT m.id
FROM Mutated AS m;
