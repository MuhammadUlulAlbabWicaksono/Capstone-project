# Security Notes

This repository is intended for academic prototyping and local development.

## Scope

- No production infrastructure or real banking data is included.
- Dummy credentials exist for local Docker Compose usage.
- All sensitive values must be provided via environment variables for non-local environments.

## Safe Usage Guidelines

1. Do not commit `.env` files or real credentials.
2. Rotate all demo credentials before exposing any environment outside localhost.
3. Keep host binding on `127.0.0.1` for local development (`HOST_BIND=127.0.0.1`).
4. Avoid exposing database, cache, and broker ports publicly unless explicitly required.
5. Use separate credentials per environment (dev/staging/prod).

## Reporting

If you discover a security issue in this repository, report it privately to the maintainers first.
