# Creates the three databases on RDS and brings Temporal's tables up to date.
# It is safe to run again, which every update does.
set -eu
schema=/etc/temporal/schema/postgresql/v12

for name in closebooks temporal temporal_visibility; do
  temporal-sql-tool --db "$name" create-database --defaultdb postgres
done
for part in temporal visibility; do
  db=temporal
  [ "$part" = visibility ] && db=temporal_visibility
  # The first command only does something the first time, and fails after that.
  temporal-sql-tool --db "$db" setup-schema -v 0.0 >/dev/null 2>&1 || true
  temporal-sql-tool --db "$db" update-schema -d "$schema/$part/versioned"
done
