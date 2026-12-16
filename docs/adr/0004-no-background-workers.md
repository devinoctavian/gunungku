# Synchronous State Transitions and Real-Time Overdue Queries Without Background Workers

Bookings become `CONFIRMED` immediately once `daily_quotas` is decremented in the transaction (with retribution verified by Rangers at Check-In), and `OVERDUE` status on the SAR Board is derived at query time (`status = 'CLIMBING' AND expected_return_at < NOW()`) rather than mutated by scheduled jobs.

## Considered Options

- **`PENDING_PAYMENT` hold TTL + cron reaper & overdue cron job**: requires distributed locking or leader election so 4 identical EC2 web nodes do not run duplicate schedulers, adding operational complexity with little value for this deployment.
- **Zero background workers**: keeps all 4 EC2 web nodes strictly stateless and identical, makes concurrent war-kuota tests deterministic, and guarantees the SAR Board always reflects real-time overdue state.

## Consequences

- Unpaid bookings do not auto-expire on a timer; Rangers verify payment at Basecamp Check-In and Hikers or Admins cancel unused bookings manually (returning quota atomically).
