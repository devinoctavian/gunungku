# Centralized MariaDB with Pessimistic Row-Level Locking for Daily Quota

All 4 stateless EC2 web nodes share a single centralized MariaDB (InnoDB) EC2 instance, and quota reservation uses a database transaction with `SELECT ... FOR UPDATE` on `daily_quotas` to guarantee zero overbooking during concurrent booking spikes ("war kuota").

## Considered Options

- **PostgreSQL + PgBouncer**: stronger tooling for complex analytics, but process-per-connection memory overhead on a 1 GB RAM EC2 requires an extra PgBouncer tier.
- **Redis distributed lock**: adds another stateful component to deploy and monitor on EC2 for a problem already solved atomically by InnoDB row locks.

## Consequences

- Each Go web node must cap `SetMaxOpenConns(15)` so 4 nodes stay at most 60 connections, safely under MariaDB's `max_connections = 120` with `innodb_buffer_pool_size = 256M`.
- Port `3306` is restricted via AWS Security Group exclusively to the EC2 web tier.
