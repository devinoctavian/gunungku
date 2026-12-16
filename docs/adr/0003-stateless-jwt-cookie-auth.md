# Stateless Signed JWT Cookies Instead of Shared Session Storage

All three roles (`HIKER`, `RANGER`, `ADMIN`) authenticate with signed JWTs stored in `HttpOnly` cookies using a shared `JWT_SECRET` across EC2 `Web-1` through `Web-4`, eliminating server-side session storage and ALB sticky sessions.

## Considered Options

- **Server-side sessions in Redis or MariaDB**: enables instant server-side revocation, but adds Redis infrastructure or extra DB writes/reads on every authenticated page request.
- **Stateless signed JWT in `HttpOnly` cookie**: zero session infrastructure and instant proof of zero-logout failover when an EC2 node is terminated behind AWS ALB.

## Consequences

- Logout clears the cookie client-side and tokens rely on short expiration rather than a server-side denylist.
- Rotating `JWT_SECRET` invalidates all active sessions across the fleet simultaneously.
